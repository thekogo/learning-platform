// Package integration exercises the parts a fake cannot check: the SQL, the
// constraints, and the behaviour that only shows up when a real transaction
// rolls back.
//
// It needs a Postgres. internal/testdb starts a throwaway container when the
// docker CLI is usable, or uses TEST_DATABASE_URL. When neither is available
// every test here skips and says so on stderr, because an integration suite
// that skips silently reads exactly like one that passes.
package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/service"
	"github.com/thekogo/learning-platform/backend/internal/store"
	"github.com/thekogo/learning-platform/backend/internal/testdb"
)

var (
	pool  *pgxpool.Pool
	dbErr error
)

func TestMain(m *testing.M) {
	var cleanup func()
	pool, cleanup, dbErr = testdb.Open(context.Background())
	if dbErr != nil {
		fmt.Fprintf(os.Stderr, "\nSKIPPING the integration suite: %v\n\n", dbErr)
	}
	code := m.Run()
	if cleanup != nil {
		cleanup()
	}
	os.Exit(code)
}

// fixture is one test's world: an empty database, a store, and a service.
type fixture struct {
	ctx   context.Context
	store *store.Store
	svc   *service.Service
}

const duplicateGuardWindow = 10 * time.Minute

func newFixture(t *testing.T) fixture {
	t.Helper()
	if dbErr != nil {
		t.Skipf("no test database: %v", dbErr)
	}
	testdb.Reset(t, pool)

	st := store.New(pool)
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	return fixture{ctx: context.Background(), store: st, svc: service.New(st, duplicateGuardWindow, quiet)}
}

// learner creates a Learner the way the identity layer would.
func (f fixture) learner(t *testing.T, subject string) domain.Learner {
	t.Helper()
	l, err := f.store.EnsureLearner(f.ctx, subject, subject+"@example.com")
	if err != nil {
		t.Fatalf("creating learner %s: %v", subject, err)
	}
	return l
}

func (f fixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(f.ctx, query, args...).Scan(&n); err != nil {
		t.Fatalf("counting: %v", err)
	}
	return n
}

// ---------------------------------------------------------------- content

func reference() domain.ReferenceInput {
	return domain.ReferenceInput{URL: "https://doc.rust-lang.org/book/", Title: "The Book"}
}

func multipleChoice(prompt string) domain.QuestionInput {
	return domain.QuestionInput{
		QuestionType: domain.QuestionMultipleChoice,
		Prompt:       prompt,
		Explanation:  "Assignment moves a non-Copy value.",
		Choices: []domain.ChoiceInput{
			{Body: "String", IsCorrect: true},
			{Body: "i32"},
			{Body: "&str"},
		},
	}
}

func shortAnswer(prompt string, accepted ...string) domain.QuestionInput {
	return domain.QuestionInput{
		QuestionType:    domain.QuestionShortAnswer,
		Prompt:          prompt,
		AcceptedAnswers: accepted,
		Explanation:     "Every value has exactly one owner.",
	}
}

func quiz() domain.QuizInput {
	return domain.QuizInput{Questions: []domain.QuestionInput{
		multipleChoice("Which value is moved?"),
		shortAnswer("Name the rule.", "Ownership"),
		multipleChoice("Which is Copy?"),
	}}
}

func milestone(title string) domain.MilestoneInput {
	return domain.MilestoneInput{
		Title:      title,
		Body:       "Study material for " + title,
		References: []domain.ReferenceInput{reference()},
	}
}

// roadmapInput builds a valid Roadmap whose first Milestone carries a Quiz.
func roadmapInput(title string) domain.RoadmapInput {
	// Deliberately not titled "Ownership": that is an accepted answer to one of
	// the Quiz questions, and the answer-key leak test looks for the key's
	// values as well as its field names.
	first := milestone("Move semantics")
	q := quiz()
	first.Quiz = &q
	return domain.RoadmapInput{
		Title: title, Goal: "Explain borrowing without hand-waving",
		Milestones: []domain.MilestoneInput{first, milestone("Borrowing"), milestone("Lifetimes")},
	}
}
