// Package service holds the platform's operations: one implementation of each
// rule, called by both the web API and the MCP endpoint.
//
// Per ADR-0004 there is one write path. If a rule lived in a Gin handler, the
// MCP tool next to it would drift within a month, so nothing above this layer
// decides anything.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/idempotency"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

// A Service performs the platform's operations.
type Service struct {
	store           *store.Store
	writes          *idempotency.Runner[*store.Store]
	duplicateWindow time.Duration
	log             *slog.Logger
}

// New wires a Service to its store. duplicateWindow is how recent a
// same-titled row must be for the content-based duplicate guard to treat a
// write as a retry.
func New(st *store.Store, duplicateWindow time.Duration, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		store:           st,
		writes:          idempotency.NewRunner[*store.Store](st),
		duplicateWindow: duplicateWindow,
		log:             log,
	}
}

// reject logs a validation failure and turns it into an API error.
//
// The log write deliberately happens outside any transaction the caller may
// hold: the write is about to be rolled back, and the record of why must not
// go with it.
func (s *Service) reject(ctx context.Context, learnerID, tool string, r *domain.Rejection) error {
	if err := s.store.RecordRejection(ctx, learnerID, tool, r.Rule, r.Detail); err != nil {
		s.log.ErrorContext(ctx, "could not record validation rejection",
			"tool", tool, "rule", r.Rule, "error", err)
	}
	return apierr.Validation(r.Rule, r.Message, r.Detail)
}

// notFound maps a missing row onto an API error with a message that says what
// was missing, without revealing whether it exists for someone else.
func notFound(err error, message string) error {
	if errors.Is(err, store.ErrNotFound) {
		return apierr.NotFound(message)
	}
	return err
}

// writeThrough runs an idempotent write and decodes its response.
//
// A replayed write returns the stored JSON decoded into the same type, so an
// Agent cannot tell a retry from the original except by the tool saying so.
func writeThrough[T any](
	ctx context.Context,
	s *Service,
	learnerID, clientRequestID, tool string,
	fn func(ctx context.Context, tx *store.Store) (T, error),
) (T, bool, error) {
	var zero T
	res, err := s.writes.Do(ctx, learnerID, clientRequestID, tool,
		func(ctx context.Context, tx *store.Store) (any, error) { return fn(ctx, tx) })
	if err != nil {
		var mismatch *idempotency.ErrToolMismatch
		if errors.As(err, &mismatch) {
			return zero, false, apierr.Conflict(mismatch.Error())
		}
		return zero, false, err
	}
	var out T
	if err := json.Unmarshal(res.Response, &out); err != nil {
		return zero, false, apierr.Internal(err)
	}
	return out, res.Replayed, nil
}
