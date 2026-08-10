package integration

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/service"
)

type sittingFixture struct {
	fixture
	learnerID   string
	roadmapID   string
	milestoneID string
	quiz        service.QuizView
}

func newSitting(t *testing.T) sittingFixture {
	t.Helper()
	f := newFixture(t)
	learner := f.learner(t, "owner")
	created, err := f.svc.CreateRoadmap(f.ctx, learner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	view, err := f.svc.GetQuiz(f.ctx, learner.ID, created.RoadmapID, created.MilestoneIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	return sittingFixture{
		fixture: f, learnerID: learner.ID,
		roadmapID: created.RoadmapID, milestoneID: created.MilestoneIDs[0], quiz: view,
	}
}

// TestQuizDeliveredToTheLearnerCarriesNoKey is the same guarantee as the unit
// test, checked once more against what actually came out of Postgres.
func TestQuizDeliveredToTheLearnerCarriesNoKey(t *testing.T) {
	s := newSitting(t)

	raw, err := json.Marshal(s.quiz)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, needle := range []string{
		"is_correct", "accepted_answers", "explanation",
		"Ownership", "Every value has exactly one owner.", "Assignment moves a non-Copy value.",
	} {
		if strings.Contains(body, needle) {
			t.Errorf("the delivered Quiz contains %q:\n%s", needle, body)
		}
	}
	if len(s.quiz.Questions) != 3 {
		t.Fatalf("expected 3 questions, got %d", len(s.quiz.Questions))
	}
}

func TestMarkingIsServerSide(t *testing.T) {
	s := newSitting(t)

	marked, err := s.svc.SubmitAttempt(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, answersFor(s.quiz, true))
	if err != nil {
		t.Fatalf("submitting: %v", err)
	}
	if marked.CorrectCount != 3 || marked.QuestionCount != 3 {
		t.Fatalf("got %d/%d, want 3/3 — including the short answer submitted with stray whitespace and the wrong case",
			marked.CorrectCount, marked.QuestionCount)
	}
	for _, a := range marked.Answers {
		// A freshly marked answer knows its question — the Quiz was read to mark
		// it. Only a stored Attempt whose Quiz was rewritten has none.
		if a.QuestionID == nil {
			t.Errorf("answer %d came back with no question_id", a.Ordinal)
			continue
		}
		if a.CorrectAnswer == "" {
			t.Errorf("question %s came back with no correct_answer", *a.QuestionID)
		}
		if a.Explanation == "" {
			t.Errorf("question %s came back with no explanation", *a.QuestionID)
		}
	}

	wrong, err := s.svc.SubmitAttempt(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, answersFor(s.quiz, false))
	if err != nil {
		t.Fatalf("submitting: %v", err)
	}
	if wrong.CorrectCount != 0 {
		t.Errorf("got %d correct, want 0", wrong.CorrectCount)
	}
}

// TestAttemptsAreAppendOnly: an Attempt is kept forever with its answers and
// mark, and is never overwritten by a later one.
func TestAttemptsAreAppendOnly(t *testing.T) {
	s := newSitting(t)

	first, err := s.svc.SubmitAttempt(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, answersFor(s.quiz, false))
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	second, err := s.svc.SubmitAttempt(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, answersFor(s.quiz, true))
	if err != nil {
		t.Fatal(err)
	}

	if first.AttemptID == second.AttemptID {
		t.Fatal("the retake overwrote the first Attempt")
	}
	if n := s.count(t, `select count(*) from quiz_attempts`); n != 2 {
		t.Fatalf("quiz_attempts = %d, want 2", n)
	}
	if n := s.count(t, `select count(*) from quiz_attempt_answers`); n != 6 {
		t.Fatalf("quiz_attempt_answers = %d, want 3 per Attempt", n)
	}

	// The first Attempt still reads as it was marked.
	var correct int
	if err := pool.QueryRow(s.ctx,
		`select correct_count from quiz_attempts where id = $1::uuid`, first.AttemptID).Scan(&correct); err != nil {
		t.Fatal(err)
	}
	if correct != 0 {
		t.Errorf("the first Attempt now reads %d correct; it was 0 when it was sat", correct)
	}

	// get_progress separates the latest mark from the best one.
	report, err := s.svc.GetProgress(s.ctx, s.learnerID, s.roadmapID)
	if err != nil {
		t.Fatal(err)
	}
	line := progressFor(t, report, s.milestoneID)
	if line.AttemptCount != 2 {
		t.Errorf("attempt_count = %d, want 2", line.AttemptCount)
	}
	if line.LatestScore == nil || *line.LatestScore != 3 {
		t.Errorf("latest_score = %v, want 3", line.LatestScore)
	}
	if line.BestScore == nil || *line.BestScore != 3 {
		t.Errorf("best_score = %v, want 3", line.BestScore)
	}
	if line.LastAttemptAt == nil {
		t.Error("last_attempt_at should be set")
	}
}

// TestResetClearsProgressAndKeepsAttempts: Attempts survive a reset; progress
// does not.
func TestResetClearsProgressAndKeepsAttempts(t *testing.T) {
	s := newSitting(t)

	if _, err := s.svc.SubmitAttempt(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, answersFor(s.quiz, true)); err != nil {
		t.Fatal(err)
	}
	done := domain.StatusDone
	confidence := 5
	if _, err := s.svc.SetMilestoneProgress(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, &done, &confidence, true); err != nil {
		t.Fatal(err)
	}
	if n := s.count(t, `select count(*) from milestone_progress`); n != 1 {
		t.Fatalf("expected progress to be recorded, got %d rows", n)
	}

	reset, err := s.svc.ResetEnrollment(s.ctx, s.learnerID, s.roadmapID)
	if err != nil {
		t.Fatalf("resetting: %v", err)
	}
	if reset.LastResetAt == nil || reset.LastResetAt.IsZero() {
		t.Error("last_reset_at should be stamped")
	}
	if reset.ID == "" || reset.RoadmapID != s.roadmapID || reset.StartedAt.IsZero() {
		t.Errorf("the reset should answer with the Enrollment, got %+v", reset)
	}

	if n := s.count(t, `select count(*) from milestone_progress`); n != 0 {
		t.Errorf("progress survived the reset: %d rows", n)
	}
	if n := s.count(t, `select count(*) from quiz_attempts`); n != 1 {
		t.Errorf("the Attempt was erased by the reset: %d rows", n)
	}
	if n := s.count(t, `select count(*) from quiz_attempt_answers`); n != 3 {
		t.Errorf("the Attempt's answers were erased: %d rows", n)
	}
	if n := s.count(t, `select count(*) from enrollments`); n != 1 {
		t.Errorf("the Enrollment should survive: %d rows", n)
	}

	report, err := s.svc.GetProgress(s.ctx, s.learnerID, s.roadmapID)
	if err != nil {
		t.Fatal(err)
	}
	line := progressFor(t, report, s.milestoneID)
	if line.Status != domain.StatusNotStarted || line.Confidence != nil || line.CompletedAt != nil {
		t.Errorf("progress should be back to nothing, got %+v", line)
	}
	if line.AttemptCount != 1 {
		t.Errorf("the Attempt history should still be visible, attempt_count = %d", line.AttemptCount)
	}
}

// TestAttemptsSurviveTheQuizBeingRewritten is why quiz_attempt_answers keeps
// the prompt and the answer as text: low marks are exactly what prompt a
// rewrite, and the history has to still make sense afterwards.
func TestAttemptsSurviveTheQuizBeingRewritten(t *testing.T) {
	s := newSitting(t)

	before, err := s.svc.SubmitAttempt(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, answersFor(s.quiz, false))
	if err != nil {
		t.Fatal(err)
	}

	replacement := domain.QuizInput{Questions: []domain.QuestionInput{
		multipleChoice("A completely different question"),
		multipleChoice("And another"),
		shortAnswer("And a third", "borrowing"),
	}}
	if _, err := s.svc.UpdateQuiz(s.ctx, s.learnerID, "", s.roadmapID, s.milestoneID, replacement); err != nil {
		t.Fatalf("rewriting the Quiz: %v", err)
	}

	if n := s.count(t, `select count(*) from quiz_attempts`); n != 1 {
		t.Fatalf("the Attempt was erased with the Quiz: %d rows", n)
	}
	// quiz_id is set null rather than cascading, so the Attempt outlives the Quiz.
	var quizID *string
	var milestoneID *string
	if err := pool.QueryRow(s.ctx,
		`select quiz_id::text, milestone_id::text from quiz_attempts where id = $1::uuid`, before.AttemptID).
		Scan(&quizID, &milestoneID); err != nil {
		t.Fatal(err)
	}
	if quizID != nil {
		t.Errorf("quiz_id = %v; it should be null once the Quiz is gone", *quizID)
	}
	if milestoneID == nil || *milestoneID != s.milestoneID {
		t.Errorf("milestone_id = %v; the Attempt should still name its Milestone", milestoneID)
	}

	detail, err := s.svc.GetAttemptDetail(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, 0)
	if err != nil {
		t.Fatalf("reading the Attempt: %v", err)
	}
	if len(detail.Attempts) != 1 {
		t.Fatalf("expected 1 Attempt, got %d", len(detail.Attempts))
	}
	got := detail.Attempts[0]
	if len(got.Answers) != 3 {
		t.Fatalf("expected 3 answers, got %d", len(got.Answers))
	}
	// The prompts are the ones the Learner actually read, not the new ones.
	for _, a := range got.Answers {
		if a.QuestionPrompt == "" {
			t.Error("an answer with no prompt cannot be read back")
		}
		if strings.Contains(a.QuestionPrompt, "completely different") {
			t.Errorf("the Attempt shows the rewritten prompt %q; it must keep its own snapshot", a.QuestionPrompt)
		}
	}
	if got.Answers[0].QuestionPrompt != "Which value is moved?" {
		t.Errorf("first prompt = %q, want the one that was sat", got.Answers[0].QuestionPrompt)
	}
	if got.Answers[0].AnswerBody != "i32" {
		t.Errorf("the answer the Learner gave was not kept: %q", got.Answers[0].AnswerBody)
	}
}

func TestConfidenceIsOnlyWrittenWhenItIsGiven(t *testing.T) {
	s := newSitting(t)

	inProgress := domain.StatusInProgress
	confidence := 3
	if _, err := s.svc.SetMilestoneProgress(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, &inProgress, &confidence, true); err != nil {
		t.Fatal(err)
	}

	done := domain.StatusDone
	out, err := s.svc.SetMilestoneProgress(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, &done, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.Confidence == nil || *out.Confidence != 3 {
		t.Errorf("Confidence = %v; marking a Milestone done must not erase the Learner's own rating", out.Confidence)
	}
	if out.CompletedAt == nil {
		t.Error("completed_at should be stamped when the status becomes done")
	}

	// Sending confidence: null clears it, which is different from omitting it.
	cleared, err := s.svc.SetMilestoneProgress(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Confidence != nil {
		t.Errorf("Confidence = %v, want nil", cleared.Confidence)
	}
	if cleared.Status != domain.StatusDone {
		t.Errorf("status = %q; clearing Confidence must not change it", cleared.Status)
	}
}

func TestOutOfRangeConfidenceIsRejectedAndLogged(t *testing.T) {
	s := newSitting(t)

	six := 6
	inProgress := domain.StatusInProgress
	if _, err := s.svc.SetMilestoneProgress(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, &inProgress, &six, true); err == nil {
		t.Fatal("Confidence 6 should be refused")
	}
	if n := s.count(t, `select count(*) from validation_rejections where rule = $1`, domain.RuleConfidenceRange); n != 1 {
		t.Errorf("the refusal should be logged, got %d rows", n)
	}
	if n := s.count(t, `select count(*) from milestone_progress`); n != 0 {
		t.Errorf("a refused rating must write nothing, got %d rows", n)
	}
}

func TestReadsDoNotCreateAnEnrollment(t *testing.T) {
	s := newSitting(t)

	if _, err := s.svc.GetProgress(s.ctx, s.learnerID, s.roadmapID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.GetAttemptDetail(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, 0); err != nil {
		t.Fatal(err)
	}
	if n := s.count(t, `select count(*) from enrollments`); n != 0 {
		t.Errorf("a GET created %d Enrollment(s)", n)
	}
}

func progressFor(t *testing.T, report service.ProgressReport, milestoneID string) service.MilestoneProgressLine {
	t.Helper()
	for _, line := range report.Milestones {
		if line.MilestoneID == milestoneID {
			return line
		}
	}
	t.Fatalf("no progress line for Milestone %s", milestoneID)
	return service.MilestoneProgressLine{}
}
