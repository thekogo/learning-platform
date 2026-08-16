// Package testdb gives integration tests a real Postgres with the real
// migrations applied.
//
// The SQL in internal/store is the half of the system a fake cannot check: a
// deferred unique constraint, an `on delete set null` that keeps Attempt
// history alive, and a partial index are all things only Postgres can confirm.
//
// It uses TEST_DATABASE_URL when set, and otherwise starts a throwaway
// container with the `docker` CLI. When neither is available the caller skips,
// loudly — a silently skipped integration suite is worse than none.
package testdb

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const image = "postgres:16-alpine"

// Unavailable explains why no database could be provisioned. It is worth
// printing: a skipped integration suite must never look like a passing one.
type Unavailable struct{ Reason error }

func (u *Unavailable) Error() string {
	return fmt.Sprintf("no test database: %v\n"+
		"Set TEST_DATABASE_URL, or make the `docker` CLI usable so a throwaway %s can be started.", u.Reason, image)
}

// Open provisions a migrated database and returns a pool and a cleanup. Call
// it once per test binary, from TestMain, so one container serves the suite.
func Open(ctx context.Context) (*pgxpool.Pool, func(), error) {
	url, cleanup, err := provision()
	if err != nil {
		return nil, nil, &Unavailable{Reason: err}
	}
	if cleanup == nil {
		cleanup = func() {}
	}

	waitCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	pool, err := waitForPostgres(waitCtx, url)
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("connecting to the test database: %w", err)
	}
	if err := Migrate(waitCtx, pool); err != nil {
		pool.Close()
		cleanup()
		return nil, nil, fmt.Errorf("applying migrations: %w", err)
	}
	return pool, func() { pool.Close(); cleanup() }, nil
}

func provision() (url string, cleanup func(), err error) {
	if v := os.Getenv("TEST_DATABASE_URL"); v != "" {
		return v, nil, nil
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return "", nil, fmt.Errorf("no docker CLI on PATH")
	}
	if out, err := run(10*time.Second, "docker", "info", "--format", "{{.ServerVersion}}"); err != nil {
		return "", nil, fmt.Errorf("docker daemon unreachable: %s", strings.TrimSpace(out))
	}

	name := fmt.Sprintf("learning-platform-test-%d", time.Now().UnixNano())
	out, err := run(120*time.Second, "docker", "run", "-d", "--rm",
		"--name", name,
		"-e", "POSTGRES_PASSWORD=postgres",
		"-e", "POSTGRES_DB=learning",
		"-P", image,
		// A test database has no business fsyncing.
		"-c", "fsync=off", "-c", "full_page_writes=off")
	if err != nil {
		return "", nil, fmt.Errorf("starting %s: %s", image, strings.TrimSpace(out))
	}
	container := strings.TrimSpace(out)
	cleanup = func() {
		_, _ = run(30*time.Second, "docker", "rm", "-f", container)
	}

	portOut, err := run(10*time.Second, "docker", "port", container, "5432/tcp")
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("reading the mapped port: %s", strings.TrimSpace(portOut))
	}
	port, err := hostPort(portOut)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	return fmt.Sprintf("postgres://postgres:postgres@127.0.0.1:%s/learning?sslmode=disable", port), cleanup, nil
}

// hostPort picks the IPv4 mapping out of `docker port` output, which lists one
// line per address family.
func hostPort(out string) (string, error) {
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "[") {
			continue
		}
		if i := strings.LastIndex(line, ":"); i >= 0 {
			return line[i+1:], nil
		}
	}
	return "", fmt.Errorf("could not read a port from %q", out)
}

func run(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(out), err
}

func waitForPostgres(ctx context.Context, url string) (*pgxpool.Pool, error) {
	var lastErr error
	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("timed out waiting for Postgres: %w", lastErr)
		default:
		}
		pool, err := pgxpool.New(ctx, url)
		if err == nil {
			pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			err = pool.Ping(pingCtx)
			cancel()
			if err == nil {
				return pool, nil
			}
			pool.Close()
		}
		lastErr = err
		time.Sleep(250 * time.Millisecond)
	}
}

// Migrate applies every *.up.sql in migrations/, in filename order. This is
// the project's real schema, not a copy: a test that drifts from the
// migrations is testing nothing.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	dir := migrationsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("reading %s: %w", dir, err)
	}
	var files []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".up.sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return fmt.Errorf("no migrations found in %s", dir)
	}

	for _, name := range files {
		sql, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// migrationsDir locates migrations/ relative to this source file, so tests do
// not depend on the working directory.
func migrationsDir() string {
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "migrations")
}

// Reset empties every table between tests. Truncating rather than recreating
// keeps the container to one per package.
func Reset(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	const q = `
truncate table
  validation_rejections, agent_write_requests, quiz_attempt_answers, quiz_attempts,
  milestone_progress, enrollments, quiz_choices, quiz_questions, quizzes,
  milestone_history, milestone_references, milestones, roadmaps, web_sessions, learners
restart identity cascade`
	if _, err := pool.Exec(context.Background(), q); err != nil {
		t.Fatalf("resetting the test database: %v", err)
	}
}
