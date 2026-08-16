package integration

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
)

func TestCreateRoadmapWritesTheWholeThing(t *testing.T) {
	f := newFixture(t)
	learner := f.learner(t, "owner")

	out, err := f.svc.CreateRoadmap(f.ctx, learner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatalf("creating: %v", err)
	}
	if out.MilestoneCount != 3 || len(out.MilestoneIDs) != 3 {
		t.Fatalf("expected 3 Milestones, got %+v", out)
	}

	if n := f.count(t, `select count(*) from milestones where roadmap_id = $1::uuid`, out.RoadmapID); n != 3 {
		t.Errorf("milestones = %d, want 3", n)
	}
	if n := f.count(t, `select count(*) from milestone_references`); n != 3 {
		t.Errorf("references = %d, want one per Milestone", n)
	}
	if n := f.count(t, `select count(*) from quizzes`); n != 1 {
		t.Errorf("quizzes = %d, want 1", n)
	}
	if n := f.count(t, `select count(*) from quiz_questions`); n != 3 {
		t.Errorf("quiz questions = %d, want 3", n)
	}
	if n := f.count(t, `select count(*) from quiz_choices where is_correct`); n != 2 {
		t.Errorf("correct choices = %d, want one per multiple-choice question", n)
	}
	// Ordinals are contiguous and start at 1.
	if n := f.count(t, `select count(*) from milestones where ordinal between 1 and 3`); n != 3 {
		t.Error("Milestone ordinals should be 1..3")
	}
}

// TestRejectionsAreAlwaysLogged: the rejection log is the evidence for which
// validation rule was set wrong, so a rejection that is not written is a
// rejection that never happened.
func TestRejectionsAreAlwaysLogged(t *testing.T) {
	f := newFixture(t)
	learner := f.learner(t, "owner")

	tooFew := roadmapInput("Too few")
	tooFew.Milestones = tooFew.Milestones[:2]

	tooMany := roadmapInput("Too many")
	for len(tooMany.Milestones) < 31 {
		tooMany.Milestones = append(tooMany.Milestones, milestone("Extra"))
	}

	noReference := roadmapInput("No reference")
	noReference.Milestones[1].References = nil

	hugeBody := roadmapInput("Huge body")
	hugeBody.Milestones[0].Body = strings.Repeat("x", domain.MaxMilestoneBodyBytes+1)

	shortQuiz := roadmapInput("Short quiz")
	q := quiz()
	q.Questions = q.Questions[:2]
	shortQuiz.Milestones[0].Quiz = &q

	fewChoices := roadmapInput("Few choices")
	fq := quiz()
	fq.Questions[0].Choices = fq.Questions[0].Choices[:2]
	fewChoices.Milestones[0].Quiz = &fq

	twoCorrect := roadmapInput("Two correct")
	tq := quiz()
	tq.Questions[0].Choices[1].IsCorrect = true
	twoCorrect.Milestones[0].Quiz = &tq

	noCorrect := roadmapInput("No correct")
	nq := quiz()
	nq.Questions[0].Choices[0].IsCorrect = false
	noCorrect.Milestones[0].Quiz = &nq

	noAccepted := roadmapInput("No accepted answers")
	aq := quiz()
	aq.Questions[1].AcceptedAnswers = nil
	noAccepted.Milestones[0].Quiz = &aq

	tests := []struct {
		name     string
		in       domain.RoadmapInput
		wantRule string
	}{
		{"two milestones", tooFew, domain.RuleMilestoneCount},
		{"thirty-one milestones", tooMany, domain.RuleMilestoneCount},
		{"a milestone with no reference", noReference, domain.RuleMilestoneReferenceRequired},
		{"a body over 20 KB", hugeBody, domain.RuleMilestoneBodySize},
		{"a quiz with two questions", shortQuiz, domain.RuleQuizQuestionCount},
		{"a question with two choices", fewChoices, domain.RuleChoiceCount},
		{"a question with two correct choices", twoCorrect, domain.RuleCorrectChoiceCount},
		{"a question with no correct choice", noCorrect, domain.RuleCorrectChoiceCount},
		{"a short answer with no accepted answers", noAccepted, domain.RuleAcceptedAnswerCount},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := f.count(t, `select count(*) from validation_rejections`)
			roadmapsBefore := f.count(t, `select count(*) from roadmaps`)

			_, err := f.svc.CreateRoadmap(f.ctx, learner.ID, "", tc.in)
			if err == nil {
				t.Fatal("expected the submission to be rejected")
			}
			var e *apierr.Error
			if !errors.As(err, &e) || e.Code != apierr.CodeValidation {
				t.Fatalf("expected a validation_failed error, got %v", err)
			}

			if got := f.count(t, `select count(*) from validation_rejections`); got != before+1 {
				t.Fatalf("validation_rejections went from %d to %d; every rejection is logged from day one", before, got)
			}
			var rule, tool string
			var learnerID *string
			err = pool.QueryRow(f.ctx,
				`select rule, tool_name, learner_id::text from validation_rejections order by created_at desc, id desc limit 1`).
				Scan(&rule, &tool, &learnerID)
			if err != nil {
				t.Fatal(err)
			}
			if rule != tc.wantRule {
				t.Errorf("logged rule %q, want %q", rule, tc.wantRule)
			}
			if tool != "create_roadmap" {
				t.Errorf("logged tool %q", tool)
			}
			if learnerID == nil || *learnerID != learner.ID {
				t.Errorf("the rejection should name the Learner, got %v", learnerID)
			}
			if got := f.count(t, `select count(*) from roadmaps`); got != roadmapsBefore {
				t.Errorf("a rejected submission wrote a Roadmap anyway: %d -> %d", roadmapsBefore, got)
			}
		})
	}
}

// TestIdempotentReplay is the whole reason agent_write_requests exists.
func TestIdempotentReplay(t *testing.T) {
	f := newFixture(t)
	learner := f.learner(t, "owner")
	in := roadmapInput("Rust ownership")

	first, err := f.svc.CreateRoadmap(f.ctx, learner.ID, "req-1", in)
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	if first.Replayed {
		t.Error("the first call is not a replay")
	}

	second, err := f.svc.CreateRoadmap(f.ctx, learner.ID, "req-1", in)
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if !second.Replayed {
		t.Error("the retry should have been served from agent_write_requests")
	}
	if second.RoadmapID != first.RoadmapID {
		t.Errorf("retry returned Roadmap %s, want the stored %s", second.RoadmapID, first.RoadmapID)
	}
	if n := f.count(t, `select count(*) from roadmaps`); n != 1 {
		t.Fatalf("the retry created a second Roadmap: %d exist", n)
	}
	if n := f.count(t, `select count(*) from milestones`); n != 3 {
		t.Fatalf("the retry rewrote the Milestones: %d exist, want 3", n)
	}
	if n := f.count(t, `select count(*) from agent_write_requests`); n != 1 {
		t.Fatalf("agent_write_requests = %d, want 1", n)
	}
}

func TestDifferentRequestIdsCreateTwoRoadmaps(t *testing.T) {
	f := newFixture(t)
	learner := f.learner(t, "owner")

	first, err := f.svc.CreateRoadmap(f.ctx, learner.ID, "req-1", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	// A different title, so the content-based guard does not swallow it.
	second, err := f.svc.CreateRoadmap(f.ctx, learner.ID, "req-2", roadmapInput("Rust lifetimes"))
	if err != nil {
		t.Fatal(err)
	}
	if first.RoadmapID == second.RoadmapID {
		t.Fatal("two distinct writes returned the same Roadmap")
	}
	if n := f.count(t, `select count(*) from roadmaps`); n != 2 {
		t.Fatalf("expected 2 Roadmaps, got %d", n)
	}
}

// TestContentBasedDuplicateGuard is the second net, for an Agent that retried
// without a client_request_id at all.
func TestContentBasedDuplicateGuard(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	other := f.learner(t, "other")

	first, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	if first.Deduplicated {
		t.Error("the first write is not a duplicate")
	}

	// Same owner, same title, moments later: a retry.
	retry, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	if !retry.Deduplicated {
		t.Error("a same-titled write moments later should be recognised as a retry")
	}
	if retry.RoadmapID != first.RoadmapID {
		t.Errorf("the guard returned %s, want the existing %s", retry.RoadmapID, first.RoadmapID)
	}

	// The title is compared case-insensitively, matching roadmaps_owner_title_idx.
	mixedCase := roadmapInput("RUST ownership")
	cased, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", mixedCase)
	if err != nil {
		t.Fatal(err)
	}
	if !cased.Deduplicated {
		t.Error("the guard should be case-insensitive, as its index is")
	}

	// Another Learner using the same title is not a retry; it is their own plan.
	theirs, err := f.svc.CreateRoadmap(f.ctx, other.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	if theirs.Deduplicated {
		t.Error("the guard must be scoped to one owner")
	}
	if theirs.RoadmapID == first.RoadmapID {
		t.Fatal("two Learners were given the same Roadmap")
	}
	if n := f.count(t, `select count(*) from roadmaps`); n != 2 {
		t.Fatalf("expected 2 Roadmaps in total, got %d", n)
	}
}

func TestDuplicateGuardDoesNotFireOutsideTheWindow(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	first, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	// Age the Roadmap past the guard's window: an Agent revisiting a goal
	// tomorrow is authoring, not retrying.
	if _, err := pool.Exec(f.ctx,
		`update roadmaps set created_at = now() - interval '1 day' where id = $1::uuid`, first.RoadmapID); err != nil {
		t.Fatal(err)
	}

	again, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	if again.Deduplicated {
		t.Error("an old same-titled Roadmap is not a retry")
	}
	if n := f.count(t, `select count(*) from roadmaps`); n != 2 {
		t.Fatalf("expected 2 Roadmaps, got %d", n)
	}
}

// TestARoadmapCreatedAtTheFloorCanStillBePruned is the case the old single
// 3–30 bound got wrong: a Roadmap born with exactly 3 Milestones could never
// have one deleted, so an Agent had to add before it could remove.
func TestARoadmapCreatedAtTheFloorCanStillBePruned(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	if created.MilestoneCount != 3 {
		t.Fatalf("expected the Roadmap to start at the floor, got %d", created.MilestoneCount)
	}

	// Three down to one, one delete at a time.
	for i, wantLeft := range []int{2, 1} {
		out, err := f.svc.DeleteMilestone(f.ctx, owner.ID, "", created.RoadmapID, created.MilestoneIDs[i])
		if err != nil {
			t.Fatalf("deleting Milestone %d of a Roadmap created at the floor: %v", i+1, err)
		}
		if out.MilestoneCount != wantLeft {
			t.Errorf("milestone_count = %d, want %d", out.MilestoneCount, wantLeft)
		}
		if n := f.count(t, `select count(*) from milestones`); n != wantLeft {
			t.Fatalf("%d Milestones remain, want %d", n, wantLeft)
		}
	}

	// The last one may not go: an empty Roadmap should have been deleted instead.
	if _, err := f.svc.DeleteMilestone(f.ctx, owner.ID, "", created.RoadmapID, created.MilestoneIDs[2]); err == nil {
		t.Error("emptying a Roadmap should be refused")
	}
	if n := f.count(t, `select count(*) from milestones`); n != 1 {
		t.Fatalf("the last Milestone was deleted anyway: %d remain", n)
	}
	if n := f.count(t, `select count(*) from validation_rejections where rule = $1`, domain.RuleMilestoneCount); n != 1 {
		t.Errorf("the refusal should be logged exactly once, got %d rows", n)
	}
	var phase string
	if err := pool.QueryRow(f.ctx,
		`select detail ->> 'phase' from validation_rejections where rule = $1`, domain.RuleMilestoneCount).Scan(&phase); err != nil {
		t.Fatal(err)
	}
	if phase != "editing" {
		t.Errorf("the rejection logged phase %q, want editing", phase)
	}
}

// TestARoadmapCannotBeCreatedBelowTheFloor: the 3-Milestone minimum still
// holds where it was always meant to.
func TestARoadmapCannotBeCreatedBelowTheFloor(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	for _, n := range []int{1, 2} {
		in := roadmapInput("Too thin")
		in.Milestones = in.Milestones[:n]
		if _, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", in); err == nil {
			t.Errorf("a Roadmap with %d Milestones should not be creatable", n)
		}
	}
	if n := f.count(t, `select count(*) from roadmaps`); n != 0 {
		t.Fatalf("a refused creation wrote a Roadmap: %d exist", n)
	}
	var phase string
	if err := pool.QueryRow(f.ctx,
		`select detail ->> 'phase' from validation_rejections limit 1`).Scan(&phase); err != nil {
		t.Fatal(err)
	}
	if phase != "creation" {
		t.Errorf("the rejection logged phase %q, want creation", phase)
	}
}

// TestTheCeilingHoldsOnEveryMutation: 30 never moves, at creation or after.
func TestTheCeilingHoldsOnEveryMutation(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	tooMany := roadmapInput("Too many")
	for len(tooMany.Milestones) < 31 {
		tooMany.Milestones = append(tooMany.Milestones, milestone("Extra"))
	}
	if _, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", tooMany); err == nil {
		t.Error("a Roadmap with 31 Milestones should not be creatable")
	}

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 3; i < 30; i++ {
		m := milestone(fmt.Sprintf("Extra %d", i))
		if _, err := f.svc.AddMilestone(f.ctx, owner.ID, "", created.RoadmapID, nil, m); err != nil {
			t.Fatalf("adding milestone %d: %v", i, err)
		}
	}
	if n := f.count(t, `select count(*) from milestones`); n != 30 {
		t.Fatalf("expected 30 Milestones, got %d", n)
	}
	if _, err := f.svc.AddMilestone(f.ctx, owner.ID, "", created.RoadmapID, nil, milestone("One too many")); err == nil {
		t.Error("the 31st Milestone should be refused")
	}
	if n := f.count(t, `select count(*) from milestones`); n != 30 {
		t.Fatalf("the refused Milestone was written anyway: %d exist", n)
	}
}

func TestReorderMilestonesRewritesTheSuggestedOrder(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}

	reversed := []string{created.MilestoneIDs[2], created.MilestoneIDs[1], created.MilestoneIDs[0]}
	if _, err := f.svc.ReorderMilestones(f.ctx, owner.ID, "", created.RoadmapID, reversed); err != nil {
		t.Fatalf("reordering: %v", err)
	}

	detail, err := f.svc.GetRoadmap(f.ctx, owner.ID, created.RoadmapID)
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range detail.Milestones {
		if m.ID != reversed[i] {
			t.Fatalf("position %d is %s, want %s", i+1, m.ID, reversed[i])
		}
		if m.Ordinal != i+1 {
			t.Errorf("ordinal %d at position %d", m.Ordinal, i+1)
		}
	}

	// A partial list must be refused, and logged.
	if _, err := f.svc.ReorderMilestones(f.ctx, owner.ID, "", created.RoadmapID, reversed[:2]); err == nil {
		t.Error("a partial reorder should be refused")
	}
	if n := f.count(t, `select count(*) from validation_rejections where rule = $1`, domain.RuleMilestoneOrdinalSet); n != 1 {
		t.Errorf("the refusal should be logged, got %d rows", n)
	}
}

func TestDeleteMilestoneClosesTheGap(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.AddMilestone(f.ctx, owner.ID, "", created.RoadmapID, nil, milestone("Smart pointers")); err != nil {
		t.Fatal(err)
	}

	if _, err := f.svc.DeleteMilestone(f.ctx, owner.ID, "", created.RoadmapID, created.MilestoneIDs[1]); err != nil {
		t.Fatalf("deleting: %v", err)
	}
	detail, err := f.svc.GetRoadmap(f.ctx, owner.ID, created.RoadmapID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Milestones) != 3 {
		t.Fatalf("expected 3 Milestones, got %d", len(detail.Milestones))
	}
	for i, m := range detail.Milestones {
		if m.Ordinal != i+1 {
			t.Errorf("ordinal %d at position %d; deleting should close the gap", m.Ordinal, i+1)
		}
	}
}

func TestUpdateMilestoneStillNeedsAReference(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}

	empty := []domain.ReferenceInput{}
	_, err = f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, created.MilestoneIDs[0], nil, nil, empty, true, nil)
	if err == nil {
		t.Fatal("stripping the last Reference should be refused")
	}
	if n := f.count(t, `select count(*) from validation_rejections where rule = $1`, domain.RuleMilestoneReferenceRequired); n != 1 {
		t.Errorf("the refusal should be logged, got %d rows", n)
	}
	if n := f.count(t, `select count(*) from milestone_references where milestone_id = $1::uuid`, created.MilestoneIDs[0]); n != 1 {
		t.Errorf("the existing Reference should survive a refused update, got %d", n)
	}

	// Omitting references leaves them alone.
	title := "Ownership, revisited"
	if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, created.MilestoneIDs[0], &title, nil, nil, false, nil); err != nil {
		t.Fatalf("updating the title: %v", err)
	}
	if n := f.count(t, `select count(*) from milestone_references where milestone_id = $1::uuid`, created.MilestoneIDs[0]); n != 1 {
		t.Errorf("References should survive a title change, got %d", n)
	}
}

func TestAttachAndUpdateQuiz(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	withQuiz, without := created.MilestoneIDs[0], created.MilestoneIDs[1]

	if _, err := f.svc.AttachQuiz(f.ctx, owner.ID, "", created.RoadmapID, withQuiz, quiz()); err == nil {
		t.Error("attaching a second Quiz to a Milestone should be refused; a Milestone owns at most one")
	}
	if _, err := f.svc.UpdateQuiz(f.ctx, owner.ID, "", created.RoadmapID, without, quiz()); err == nil {
		t.Error("updating a Quiz that does not exist should be refused")
	}

	if _, err := f.svc.AttachQuiz(f.ctx, owner.ID, "", created.RoadmapID, without, quiz()); err != nil {
		t.Fatalf("attaching: %v", err)
	}
	if n := f.count(t, `select count(*) from quizzes`); n != 2 {
		t.Fatalf("quizzes = %d, want 2", n)
	}

	replacement := quiz()
	replacement.Questions = append(replacement.Questions, multipleChoice("And a fourth?"))
	out, err := f.svc.UpdateQuiz(f.ctx, owner.ID, "", created.RoadmapID, without, replacement)
	if err != nil {
		t.Fatalf("updating: %v", err)
	}
	if out.QuestionCount != 4 {
		t.Errorf("question_count = %d, want 4", out.QuestionCount)
	}
	if n := f.count(t, `select count(*) from quiz_questions q join quizzes z on z.id = q.quiz_id where z.milestone_id = $1::uuid`, without); n != 4 {
		t.Errorf("the replacement should have replaced the questions wholesale, got %d", n)
	}
}
