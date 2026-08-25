package integration

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// keysOf marshals a value and returns its top-level JSON keys.
func keysOf(t *testing.T, v any) map[string]json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("not a JSON object: %v\n%s", err, raw)
	}
	return out
}

// assertShape checks that a response body has exactly the fields the contract
// names. The frontend is built against these, so a missing field is a broken
// screen and an extra one is a shape nobody agreed to.
func assertShape(t *testing.T, what string, got map[string]json.RawMessage, want ...string) {
	t.Helper()
	expected := make(map[string]bool, len(want))
	for _, k := range want {
		expected[k] = true
		if _, ok := got[k]; !ok {
			t.Errorf("%s is missing %q", what, k)
		}
	}
	for k := range got {
		if !expected[k] {
			t.Errorf("%s carries %q, which the contract does not list", what, k)
		}
	}
}

// TestResponseBodiesMatchTheContract walks the canonical shapes from
// docs/api-contract.md against what the service actually serialises.
func TestResponseBodiesMatchTheContract(t *testing.T) {
	s := newSitting(t)

	// Give the Learner a history, so the optional parts are populated rather
	// than quietly absent.
	marked, err := s.svc.SubmitAttempt(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, answersFor(s.quiz, true))
	if err != nil {
		t.Fatal(err)
	}
	done := domain.StatusDone
	confidence := 4
	progress, err := s.svc.SetMilestoneProgress(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, &done, &confidence, true)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("RoadmapSummary", func(t *testing.T) {
		list, err := s.svc.ListRoadmaps(s.ctx, s.learnerID)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 1 {
			t.Fatalf("expected 1 Roadmap, got %d", len(list))
		}
		assertShape(t, "RoadmapSummary", keysOf(t, list[0]),
			"id", "title", "goal", "owned", "forked_from_roadmap_id", "created_at", "updated_at",
			"milestone_count", "completed_count", "in_progress_count", "average_confidence",
			"attempt_count", "last_activity_at")

		if list[0].CompletedCount != 1 || list[0].AttemptCount != 1 {
			t.Errorf("counts = %+v", list[0])
		}
		if list[0].AverageConfidence == nil || *list[0].AverageConfidence != 4 {
			t.Errorf("average_confidence = %v, want 4", list[0].AverageConfidence)
		}
	})

	t.Run("RoadmapDetail", func(t *testing.T) {
		detail, err := s.svc.GetRoadmap(s.ctx, s.learnerID, s.roadmapID)
		if err != nil {
			t.Fatal(err)
		}
		assertShape(t, "RoadmapDetail", keysOf(t, detail),
			"id", "title", "goal", "owned", "forked_from_roadmap_id", "created_at", "updated_at",
			"enrollment", "milestones")

		if detail.Enrollment == nil {
			t.Fatal("the Learner has an Enrollment and it should be reported")
		}
		assertShape(t, "Enrollment", keysOf(t, detail.Enrollment),
			"id", "roadmap_id", "started_at", "last_reset_at")

		if len(detail.Milestones) != 3 {
			t.Fatalf("expected 3 Milestones, got %d", len(detail.Milestones))
		}
		assertShape(t, "MilestoneListItem", keysOf(t, detail.Milestones[0]),
			"id", "ordinal", "title", "has_quiz", "reference_count", "progress", "quiz")
		assertShape(t, "MilestoneProgress", keysOf(t, detail.Milestones[0].Progress),
			"status", "confidence", "completed_at")

		if detail.Milestones[0].Quiz == nil {
			t.Fatal("the first Milestone owns a Quiz and should carry its summary")
		}
		assertShape(t, "MilestoneQuizSummary", keysOf(t, detail.Milestones[0].Quiz),
			"attempt_count", "latest_score", "best_score", "question_count", "last_attempt_at")

		// Scores are counts of correct answers, never percentages.
		q := detail.Milestones[0].Quiz
		if q.LatestScore == nil || *q.LatestScore != 3 || q.QuestionCount == nil || *q.QuestionCount != 3 {
			t.Errorf("latest_score/question_count = %v/%v, want 3/3", q.LatestScore, q.QuestionCount)
		}
		if detail.Milestones[1].Quiz != nil {
			t.Error("a Milestone with no Quiz should report none")
		}
	})

	t.Run("MilestoneDetail", func(t *testing.T) {
		detail, err := s.svc.GetMilestone(s.ctx, s.learnerID, s.roadmapID, s.milestoneID)
		if err != nil {
			t.Fatal(err)
		}
		assertShape(t, "MilestoneDetail", keysOf(t, detail),
			"id", "roadmap_id", "roadmap_title", "ordinal", "title", "body",
			"references", "has_quiz", "progress",
			"previous_milestone_id", "next_milestone_id", "revision", "is_owner")

		if detail.RoadmapTitle != "Rust ownership" {
			t.Errorf("roadmap_title = %q", detail.RoadmapTitle)
		}
		if len(detail.References) != 1 {
			t.Fatalf("expected 1 Reference, got %d", len(detail.References))
		}
		assertShape(t, "Reference", keysOf(t, detail.References[0]), "id", "ordinal", "url", "title")

		// First Milestone: no previous, a next.
		if detail.PreviousMilestoneID != nil {
			t.Errorf("previous_milestone_id = %v, want null on the first Milestone", *detail.PreviousMilestoneID)
		}
		if detail.NextMilestoneID == nil {
			t.Error("next_milestone_id should be set on the first of three Milestones")
		}
	})

	t.Run("MilestoneProgress from PUT", func(t *testing.T) {
		assertShape(t, "MilestoneProgress", keysOf(t, progress), "status", "confidence", "completed_at")
	})

	t.Run("Quiz", func(t *testing.T) {
		assertShape(t, "Quiz", keysOf(t, s.quiz), "quiz_id", "milestone_id", "milestone_title", "questions")
		assertShape(t, "QuizQuestion", keysOf(t, s.quiz.Questions[0]),
			"id", "ordinal", "question_type", "prompt", "choices")
		assertShape(t, "QuizChoice", keysOf(t, s.quiz.Questions[0].Choices[0]), "id", "ordinal", "body")
		// A short-answer question has no choices at all.
		assertShape(t, "short answer QuizQuestion", keysOf(t, s.quiz.Questions[1]),
			"id", "ordinal", "question_type", "prompt")
	})

	t.Run("MarkedAttempt", func(t *testing.T) {
		assertShape(t, "MarkedAttempt", keysOf(t, marked),
			"attempt_id", "correct_count", "question_count", "submitted_at", "answers")
		assertShape(t, "MarkedAnswer", keysOf(t, marked.Answers[0]),
			"question_id", "ordinal", "is_correct", "given", "correct_answer", "explanation")
		// correct_answer is text: the chosen option's body, not its id.
		if marked.Answers[0].CorrectAnswer != "String" {
			t.Errorf("correct_answer = %q, want the option's body", marked.Answers[0].CorrectAnswer)
		}
	})

	t.Run("AttemptSummary", func(t *testing.T) {
		attempts, err := s.svc.ListAttempts(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(attempts) != 1 {
			t.Fatalf("expected 1 Attempt, got %d", len(attempts))
		}
		assertShape(t, "AttemptSummary", keysOf(t, attempts[0]),
			"attempt_id", "correct_count", "question_count", "submitted_at")
	})

	t.Run("Learner", func(t *testing.T) {
		learner, err := s.svc.Learner(s.ctx, s.learnerID)
		if err != nil {
			t.Fatal(err)
		}
		assertShape(t, "Learner", keysOf(t, learner), "id", "email", "created_at")
	})

	t.Run("ConnectionStatus", func(t *testing.T) {
		status, err := s.svc.AgentConnection(s.ctx, s.learnerID)
		if err != nil {
			t.Fatal(err)
		}
		assertShape(t, "ConnectionStatus", keysOf(t, status), "connected", "last_seen_at", "client_name")
		if status.Connected {
			t.Error("no Agent has connected yet")
		}
	})
}

// TestGetAttemptReadsBackTheSameShape: without this endpoint a Learner can only
// ever review the Attempt they just submitted.
func TestGetAttemptReadsBackTheSameShape(t *testing.T) {
	s := newSitting(t)

	submitted, err := s.svc.SubmitAttempt(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, answersFor(s.quiz, false))
	if err != nil {
		t.Fatal(err)
	}

	read, err := s.svc.GetAttempt(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, submitted.AttemptID)
	if err != nil {
		t.Fatalf("reading the Attempt back: %v", err)
	}

	if read.AttemptID != submitted.AttemptID ||
		read.CorrectCount != submitted.CorrectCount ||
		read.QuestionCount != submitted.QuestionCount {
		t.Fatalf("read back %+v, want %+v", read, submitted)
	}
	if len(read.Answers) != len(submitted.Answers) {
		t.Fatalf("read back %d answers, want %d", len(read.Answers), len(submitted.Answers))
	}
	for i, a := range read.Answers {
		want := submitted.Answers[i]
		if !sameQuestionID(a.QuestionID, want.QuestionID) || a.Ordinal != want.Ordinal ||
			a.IsCorrect != want.IsCorrect || a.Given != want.Given ||
			a.CorrectAnswer != want.CorrectAnswer || a.Explanation != want.Explanation {
			t.Errorf("answer %d read back as %+v, want %+v", i, a, want)
		}
	}
	assertShape(t, "MarkedAttempt", keysOf(t, read),
		"attempt_id", "correct_count", "question_count", "submitted_at", "answers")
}

// sameQuestionID compares the nullable key by value. Comparing the pointers
// would pass only by accident: a read-back Attempt builds its own strings.
func sameQuestionID(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// TestGetAttemptSurvivesAQuizRewrite is why the key is snapshotted onto the
// Attempt rather than looked up: after a rewrite there is nothing to look up.
func TestGetAttemptSurvivesAQuizRewrite(t *testing.T) {
	s := newSitting(t)

	submitted, err := s.svc.SubmitAttempt(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, answersFor(s.quiz, false))
	if err != nil {
		t.Fatal(err)
	}
	replacement := domain.QuizInput{Questions: []domain.QuestionInput{
		multipleChoice("A completely different question"),
		multipleChoice("And another"),
		shortAnswer("And a third", "borrowing"),
	}}
	if _, err := s.svc.UpdateQuiz(s.ctx, s.learnerID, "", s.roadmapID, s.milestoneID, replacement); err != nil {
		t.Fatal(err)
	}

	read, err := s.svc.GetAttempt(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, submitted.AttemptID)
	if err != nil {
		t.Fatalf("reading the Attempt back after a rewrite: %v", err)
	}
	if len(read.Answers) != 3 {
		t.Fatalf("expected 3 answers, got %d", len(read.Answers))
	}
	if read.Answers[0].CorrectAnswer != "String" {
		t.Errorf("correct_answer = %q; the key must come from the Attempt's own snapshot", read.Answers[0].CorrectAnswer)
	}
	if !strings.Contains(read.Answers[0].Explanation, "moves a non-Copy value") {
		t.Errorf("explanation = %q; it must be the one the Learner was shown", read.Answers[0].Explanation)
	}
	// question_id points at a row that no longer exists, so it goes null rather
	// than dangling — and null rather than "", so that a reader can tell a
	// rewritten Quiz from an id it merely failed to read.
	if read.Answers[0].QuestionID != nil {
		t.Errorf("question_id = %q; the question is gone, so there is nothing to point at",
			*read.Answers[0].QuestionID)
	}
}

// TestOneLearnerCannotReadAnothersAttemptById closes the obvious hole in a
// by-id read.
func TestOneLearnerCannotReadAnothersAttemptById(t *testing.T) {
	s := newSitting(t)
	stranger := s.learner(t, "stranger")

	submitted, err := s.svc.SubmitAttempt(s.ctx, s.learnerID, s.roadmapID, s.milestoneID, answersFor(s.quiz, true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.GetAttempt(s.ctx, stranger.ID, s.roadmapID, s.milestoneID, submitted.AttemptID); err == nil {
		t.Fatal("a stranger read another Learner's Attempt")
	}
}
