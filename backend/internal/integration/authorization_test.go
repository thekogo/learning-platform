package integration

import (
	"errors"
	"net/http"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/service"
)

// TestOneLearnerCannotTouchAnother walks every endpoint family with a
// stranger's credentials.
//
// Authorization lives entirely in Go — there is no RLS to fall back on
// (ADR-0004) — so this is the only thing standing between one Learner's
// Roadmap and another's. Absent and forbidden are deliberately the same
// answer, so ids cannot be probed.
func TestOneLearnerCannotTouchAnother(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	stranger := f.learner(t, "stranger")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	roadmapID := created.RoadmapID
	milestoneID := created.MilestoneIDs[0]

	// The owner sits the Quiz, so there is an Enrollment and an Attempt for the
	// stranger to try to reach.
	quizView, err := f.svc.GetQuiz(f.ctx, owner.ID, roadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SubmitAttempt(f.ctx, owner.ID, roadmapID, milestoneID, answersFor(quizView, true)); err != nil {
		t.Fatal(err)
	}
	done := domain.StatusDone
	confidence := 4
	if _, err := f.svc.SetMilestoneProgress(f.ctx, owner.ID, roadmapID, milestoneID, &done, &confidence, true); err != nil {
		t.Fatal(err)
	}

	newTitle := "Stolen"
	empty := ""

	tests := []struct {
		family string
		call   func() error
	}{
		{"read a Roadmap", func() error {
			_, err := f.svc.GetRoadmap(f.ctx, stranger.ID, roadmapID)
			return err
		}},
		{"delete a Roadmap", func() error {
			return f.svc.DeleteRoadmap(f.ctx, stranger.ID, roadmapID)
		}},
		{"rename a Roadmap", func() error {
			_, err := f.svc.UpdateRoadmap(f.ctx, stranger.ID, "", roadmapID, &newTitle, nil)
			return err
		}},
		{"read a Milestone", func() error {
			_, err := f.svc.GetMilestone(f.ctx, stranger.ID, roadmapID, milestoneID)
			return err
		}},
		{"add a Milestone", func() error {
			_, err := f.svc.AddMilestone(f.ctx, stranger.ID, "", roadmapID, nil, milestone("Theirs"))
			return err
		}},
		{"rewrite a Milestone", func() error {
			_, err := f.svc.UpdateMilestone(f.ctx, stranger.ID, "", roadmapID, milestoneID, &newTitle, &empty, nil, false, nil)
			return err
		}},
		{"delete a Milestone", func() error {
			_, err := f.svc.DeleteMilestone(f.ctx, stranger.ID, "", roadmapID, milestoneID)
			return err
		}},
		{"reorder Milestones", func() error {
			_, err := f.svc.ReorderMilestones(f.ctx, stranger.ID, "", roadmapID, created.MilestoneIDs)
			return err
		}},
		{"replace a Quiz", func() error {
			_, err := f.svc.UpdateQuiz(f.ctx, stranger.ID, "", roadmapID, milestoneID, quiz())
			return err
		}},
		{"read a Quiz", func() error {
			_, err := f.svc.GetQuiz(f.ctx, stranger.ID, roadmapID, milestoneID)
			return err
		}},
		{"submit an Attempt", func() error {
			_, err := f.svc.SubmitAttempt(f.ctx, stranger.ID, roadmapID, milestoneID, nil)
			return err
		}},
		{"read Attempts", func() error {
			_, err := f.svc.GetAttemptDetail(f.ctx, stranger.ID, roadmapID, milestoneID, 0)
			return err
		}},
		{"read progress", func() error {
			_, err := f.svc.GetProgress(f.ctx, stranger.ID, roadmapID)
			return err
		}},
		{"write progress", func() error {
			_, err := f.svc.SetMilestoneProgress(f.ctx, stranger.ID, roadmapID, milestoneID, &done, nil, false)
			return err
		}},
		{"reset an Enrollment", func() error {
			_, err := f.svc.ResetEnrollment(f.ctx, stranger.ID, roadmapID)
			return err
		}},
	}

	for _, tc := range tests {
		t.Run(tc.family, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatal("a stranger was allowed through")
			}
			var e *apierr.Error
			if !errors.As(err, &e) || e.Status != http.StatusNotFound {
				t.Fatalf("expected 404 (absent and forbidden must be indistinguishable), got %v", err)
			}
		})
	}

	// Nothing the stranger tried may have changed anything.
	if n := f.count(t, `select count(*) from roadmaps where deleted_at is not null`); n != 0 {
		t.Error("the stranger deleted the Roadmap")
	}
	if n := f.count(t, `select count(*) from roadmaps where title = 'Stolen'`); n != 0 {
		t.Error("the stranger renamed the Roadmap")
	}
	if n := f.count(t, `select count(*) from milestones`); n != 3 {
		t.Errorf("the Roadmap has %d Milestones, want the original 3", n)
	}
	if n := f.count(t, `select count(*) from quiz_attempts`); n != 1 {
		t.Errorf("quiz_attempts = %d, want the owner's single Attempt", n)
	}
	if n := f.count(t, `select count(*) from enrollments`); n != 1 {
		t.Errorf("enrollments = %d; a stranger's read must not create one", n)
	}

	// And the owner still sees everything.
	if _, err := f.svc.GetRoadmap(f.ctx, owner.ID, roadmapID); err != nil {
		t.Fatalf("the owner lost access: %v", err)
	}
}

func TestSoftDeleteHidesTheRoadmapFromItsOwner(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}

	if err := f.svc.DeleteRoadmap(f.ctx, owner.ID, created.RoadmapID); err != nil {
		t.Fatalf("deleting: %v", err)
	}
	// Owners hide Roadmaps, never erase them: an Enrollment outlives deletion.
	if n := f.count(t, `select count(*) from roadmaps where deleted_at is not null`); n != 1 {
		t.Fatal("the Roadmap should be soft-deleted, not removed")
	}
	if n := f.count(t, `select count(*) from milestones`); n != 3 {
		t.Fatalf("a soft delete must not cascade: %d Milestones left", n)
	}

	list, err := f.svc.ListRoadmaps(f.ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("a deleted Roadmap should not be listed, got %d", len(list))
	}
	if _, err := f.svc.GetRoadmap(f.ctx, owner.ID, created.RoadmapID); err == nil {
		t.Error("a deleted Roadmap should not be readable by its owner")
	}
	// An Agent must not be able to keep editing it either.
	if _, err := f.svc.AddMilestone(f.ctx, owner.ID, "", created.RoadmapID, nil, milestone("Later")); err == nil {
		t.Error("a deleted Roadmap should not be editable")
	}
	if err := f.svc.DeleteRoadmap(f.ctx, owner.ID, created.RoadmapID); err == nil {
		t.Error("deleting twice should report the Roadmap as gone")
	}
}

// answersFor builds a submission for a delivered Quiz. correct decides whether
// the multiple-choice answers pick the first option, which the fixtures make
// the right one.
func answersFor(view service.QuizView, correct bool) []domain.SubmittedAnswer {
	out := make([]domain.SubmittedAnswer, 0, len(view.Questions))
	for _, q := range view.Questions {
		switch q.QuestionType {
		case domain.QuestionMultipleChoice:
			idx := 0
			if !correct {
				idx = 1
			}
			id := q.Choices[idx].ID
			out = append(out, domain.SubmittedAnswer{QuestionID: q.ID, ChoiceID: &id})
		case domain.QuestionShortAnswer:
			text := "  ownership  "
			if !correct {
				text = "borrowing"
			}
			out = append(out, domain.SubmittedAnswer{QuestionID: q.ID, Text: &text})
		}
	}
	return out
}
