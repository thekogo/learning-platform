package integration

import (
	"errors"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
)

func newQuestion(prompt string) domain.QuestionInput {
	return domain.QuestionInput{
		QuestionType: domain.QuestionMultipleChoice,
		Prompt:       prompt,
		Choices: []domain.ChoiceInput{
			{Body: "Right", IsCorrect: true},
			{Body: "Wrong 1"},
			{Body: "Wrong 2"},
		},
	}
}

func TestUpdateQuizQuestionAdd(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0] // seeded with a 3-question Quiz

	q := newQuestion("A fourth question")
	written, err := f.svc.UpdateQuizQuestion(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, nil, &q, false, nil)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if written.QuestionCount != 4 {
		t.Errorf("question_count = %d, want 4", written.QuestionCount)
	}
	if written.Revision != 2 {
		t.Errorf("quiz revision = %d, want 2", written.Revision)
	}
}

func TestUpdateQuizQuestionReplace(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	existing, err := f.svc.GetQuizForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	targetID := existing.Questions[0].ID

	q := newQuestion("Replaced prompt")
	written, err := f.svc.UpdateQuizQuestion(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, &targetID, &q, false, nil)
	if err != nil {
		t.Fatalf("replace: %v", err)
	}
	if written.QuestionCount != len(existing.Questions) {
		t.Errorf("question_count changed on a replace: got %d, want %d", written.QuestionCount, len(existing.Questions))
	}

	after, err := f.svc.GetQuizForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Questions[0].ID != targetID {
		t.Error("replace should keep the same question id and position")
	}
	if after.Questions[0].Prompt != "Replaced prompt" {
		t.Errorf("prompt = %q, want %q", after.Questions[0].Prompt, "Replaced prompt")
	}
}

func TestUpdateQuizQuestionDelete(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	q := newQuestion("A fourth question, added so a delete stays above the floor")
	if _, err := f.svc.UpdateQuizQuestion(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, nil, &q, false, nil); err != nil {
		t.Fatal(err)
	}
	existing, err := f.svc.GetQuizForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	toDelete := existing.Questions[len(existing.Questions)-1].ID

	written, err := f.svc.UpdateQuizQuestion(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, &toDelete, nil, true, nil)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if written.QuestionCount != 3 {
		t.Errorf("question_count = %d, want 3", written.QuestionCount)
	}
}

func TestUpdateQuizQuestionDeleteRejectsBelowMinimum(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0] // exactly 3 questions — the floor

	existing, err := f.svc.GetQuizForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	toDelete := existing.Questions[0].ID

	_, err = f.svc.UpdateQuizQuestion(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, &toDelete, nil, true, nil)
	if err == nil || rejectRule(t, err) != domain.RuleQuizQuestionCount {
		t.Fatalf("want %s, got %v", domain.RuleQuizQuestionCount, err)
	}
	if n := f.count(t, `select count(*) from quiz_questions where id = $1::uuid`, toDelete); n != 1 {
		t.Error("a rejected delete must not have removed the question")
	}
}

func TestUpdateQuizQuestionRejectsStaleQuizRevision(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	q1 := newQuestion("First add")
	if _, err := f.svc.UpdateQuizQuestion(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, nil, &q1, false, nil); err != nil {
		t.Fatal(err)
	}

	stale := 1
	q2 := newQuestion("Second add, stale revision")
	_, err = f.svc.UpdateQuizQuestion(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, nil, &q2, false, &stale)
	if err == nil {
		t.Fatal("a stale expected_quiz_revision should be rejected")
	}
	var e *apierr.Error
	if !errors.As(err, &e) || e.Code != apierr.CodeConflict {
		t.Fatalf("expected a conflict error, got %v", err)
	}
}

func TestUpdateQuizQuestionRevisionIndependentOfMilestoneRevision(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	title := "New title"
	if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, &title, nil, nil, false, nil); err != nil {
		t.Fatal(err)
	}
	afterMilestoneEdit, err := f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if *afterMilestoneEdit.Revision != 2 {
		t.Fatalf("milestone revision after one edit = %d, want 2", *afterMilestoneEdit.Revision)
	}
	if *afterMilestoneEdit.Quiz.Revision != 1 {
		t.Errorf("quiz revision should be untouched by a milestone edit, got %d, want 1", *afterMilestoneEdit.Quiz.Revision)
	}

	q := newQuestion("Independent revision check")
	if _, err := f.svc.UpdateQuizQuestion(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, nil, &q, false, nil); err != nil {
		t.Fatal(err)
	}
	after, err := f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if *after.Quiz.Revision != 2 {
		t.Errorf("quiz revision after one quiz-question edit = %d, want 2", *after.Quiz.Revision)
	}
	if *after.Revision != 2 {
		t.Errorf("milestone revision should be untouched by a quiz-question edit, got %d, want still 2", *after.Revision)
	}
}
