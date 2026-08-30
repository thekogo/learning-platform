// Package store is the only package that speaks SQL.
//
// Per ADR-0004 that SQL is plain, hand-written, and free of anything specific
// to Supabase: no RLS, no generated REST, no client library. Moving to another
// Postgres is meant to be a dump and a restore, so nothing here may depend on
// the hosting provider.
//
// UUID columns are read with an explicit `::text` cast and written with an
// explicit `::uuid` cast, so the Go side deals only in strings and the
// conversion is visible in the query rather than in a driver's type table.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// queryer is the subset of pgx shared by *pgxpool.Pool and pgx.Tx, so every
// query below can run either inside or outside a transaction.
type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// A Store runs the platform's queries. A Store obtained inside InTx runs them
// on that transaction instead of the pool.
type Store struct {
	pool *pgxpool.Pool
	db   queryer
}

// New wraps a connection pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, db: pool}
}

// Connect opens a pool against url and verifies it is reachable.
//
// DefaultQueryExecMode is forced to CacheDescribe rather than pgx's default
// CacheStatement: Supabase's connection string routes through PgBouncer in
// transaction-pooling mode, where a named prepared statement lives on
// whichever Postgres backend PREPAREd it, but PgBouncer is free to hand a
// pooled connection a *different* backend on its next transaction. A cached
// statement name that pgx tries to reuse across two calls can therefore point
// at a backend that never prepared it, surfacing as opaque errors like
// "prepared statement ... does not exist" or "cached plan must not change
// result type" — indistinguishable, at the call site, from the query being
// wrong. CacheDescribe never names or reuses a server-side statement (safe
// under transaction pooling) but still Describes each new query text once, so
// pgx still learns each parameter's real column type — unlike
// QueryExecModeExec, which skips that round trip and has to guess a
// parameter's wire type purely from its Go static type, silently mis-encoding
// anything typed `[]byte` bound to a jsonb column instead of `json.RawMessage`
// (store/milestone_history.go and RecordRejection both learned this the hard
// way — see their comments). See Supabase's pgx + PgBouncer guidance.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parsing DATABASE_URL: %w", err)
	}
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeCacheDescribe
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connecting to Postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging Postgres: %w", err)
	}
	return pool, nil
}

// InTx runs fn inside a transaction, committing if it returns nil.
//
// Every Agent write goes through here: the write and the row in
// agent_write_requests that records its response have to land together, or a
// retry would either duplicate the write or replay a response that was never
// applied.
func (s *Store) InTx(ctx context.Context, fn func(*Store) error) error {
	if s.pool == nil {
		return errors.New("store has no pool")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(&Store{pool: s.pool, db: tx}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}
	return nil
}

// ErrNotFound is returned when a row the caller named does not exist, or
// belongs to another Learner. The two cases are deliberately the same error.
var ErrNotFound = errors.New("not found")

func noRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// isUniqueViolation reports whether err is a Postgres unique-constraint
// violation, optionally on a named constraint.
func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	return constraint == "" || pgErr.ConstraintName == constraint
}
