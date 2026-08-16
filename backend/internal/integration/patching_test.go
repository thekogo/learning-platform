package integration

import (
	"errors"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
)

func rejectRule(t *testing.T, err error) string {
	t.Helper()
	var e *apierr.Error
	if !errors.As(err, &e) {
		t.Fatalf("expected an apierr.Error, got %v", err)
	}
	if v, ok := e.Detail["rule"]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// ---------------------------------------------------------------- append

func TestAppendToMilestoneEndStartAfterHeading(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	title := "## Setup\nintro\n## Wrap-up\noutro"
	if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, nil, &title, nil, false, nil); err != nil {
		t.Fatalf("seeding a headed body: %v", err)
	}

	if _, err := f.svc.AppendToMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, "END", domain.AppendEnd, "", nil); err != nil {
		t.Fatalf("append end: %v", err)
	}
	after, err := f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := after.Body, "## Setup\nintro\n## Wrap-up\noutro\n\nEND"; got != want {
		t.Errorf("after append end, body = %q, want %q", got, want)
	}

	if _, err := f.svc.AppendToMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, "START", domain.AppendStart, "", nil); err != nil {
		t.Fatalf("append start: %v", err)
	}
	after, err = f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := after.Body, "START\n\n## Setup\nintro\n## Wrap-up\noutro\n\nEND"; got != want {
		t.Errorf("after append start, body = %q, want %q", got, want)
	}

	// after_heading on "## Setup" inserts right before the next heading
	// ("## Wrap-up"), not at the very end — the section it addresses stops
	// there, even though EOF comes later.
	if _, err := f.svc.AppendToMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, "MID", domain.AppendAfterHeading, "## Setup", nil); err != nil {
		t.Fatalf("append after_heading: %v", err)
	}
	after, err = f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := after.Body, "START\n\n## Setup\nintro\n\nMID\n\n## Wrap-up\noutro\n\nEND"; got != want {
		t.Errorf("after append after_heading, body = %q, want %q", got, want)
	}
	if *after.Revision != 5 { // create(1) + 3 appends + the seeding update
		t.Errorf("revision = %d, want 5", *after.Revision)
	}
}

func TestAppendToMilestoneRejectsAmbiguousOrMissingHeading(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	_, err = f.svc.AppendToMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, "X", domain.AppendAfterHeading, "## Nope", nil)
	if err == nil || rejectRule(t, err) != domain.RuleHeadingNotFound {
		t.Fatalf("want %s, got %v", domain.RuleHeadingNotFound, err)
	}

	title := "## Same\na\n## Same\nb"
	if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, nil, &title, nil, false, nil); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.AppendToMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, "X", domain.AppendAfterHeading, "## Same", nil)
	if err == nil || rejectRule(t, err) != domain.RuleHeadingAmbiguous {
		t.Fatalf("want %s, got %v", domain.RuleHeadingAmbiguous, err)
	}
}

func TestAppendToMilestoneRejectsOversizedResult(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	huge := make([]byte, domain.MaxMilestoneBodyBytes+1)
	for i := range huge {
		huge[i] = 'x'
	}
	_, err = f.svc.AppendToMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, string(huge), domain.AppendEnd, "", nil)
	if err == nil || rejectRule(t, err) != domain.RuleMilestoneBodySize {
		t.Fatalf("want %s, got %v", domain.RuleMilestoneBodySize, err)
	}
}

// ---------------------------------------------------------------- patch

func TestPatchMilestoneSectionReplaceAppendDelete(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]
	body := "## Intro\nfirst\n## Details\nsecond"
	if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, nil, &body, nil, false, nil); err != nil {
		t.Fatal(err)
	}

	if _, err := f.svc.PatchMilestoneSection(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, "## Details", "REPLACED", domain.PatchReplace, nil); err != nil {
		t.Fatalf("replace: %v", err)
	}
	m, err := f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if want := "## Intro\nfirst\n## Details\n\nREPLACED"; m.Body != want {
		t.Errorf("after replace, body = %q, want %q", m.Body, want)
	}

	if _, err := f.svc.PatchMilestoneSection(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, "## Details", "MORE", domain.PatchAppend, nil); err != nil {
		t.Fatalf("append: %v", err)
	}
	m, err = f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if want := "## Intro\nfirst\n## Details\n\nREPLACED\n\nMORE"; m.Body != want {
		t.Errorf("after section-append, body = %q, want %q", m.Body, want)
	}

	if _, err := f.svc.PatchMilestoneSection(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, "## Intro", "", domain.PatchDelete, nil); err != nil {
		t.Fatalf("delete: %v", err)
	}
	m, err = f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if want := "## Details\n\nREPLACED\n\nMORE"; m.Body != want {
		t.Errorf("after delete, body = %q, want %q", m.Body, want)
	}
}

func TestPatchMilestoneSectionRejectsAmbiguousHeading(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]
	body := "## Same\na\n## Same\nb"
	if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, nil, &body, nil, false, nil); err != nil {
		t.Fatal(err)
	}

	_, err = f.svc.PatchMilestoneSection(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, "## Same", "X", domain.PatchReplace, nil)
	if err == nil || rejectRule(t, err) != domain.RuleHeadingAmbiguous {
		t.Fatalf("want %s, got %v", domain.RuleHeadingAmbiguous, err)
	}
}

// ---------------------------------------------------------------- merge

func TestMergeMilestonesAppendAndPrependOrdering(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", domain.RoadmapInput{
		Title: "Merge test", Goal: "goal",
		Milestones: []domain.MilestoneInput{
			{Title: "Target", Body: "T", References: []domain.ReferenceInput{reference()}},
			{Title: "SourceA", Body: "A", References: []domain.ReferenceInput{reference()}},
			{Title: "SourceB", Body: "B", References: []domain.ReferenceInput{{URL: "https://example.com/b", Title: "B ref"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	target, srcA, srcB := created.MilestoneIDs[0], created.MilestoneIDs[1], created.MilestoneIDs[2]

	written, err := f.svc.MergeMilestones(f.ctx, owner.ID, "", created.RoadmapID, target, []string{srcA, srcB}, "append", "keep_target", false)
	if err != nil {
		t.Fatalf("append merge: %v", err)
	}
	m, err := f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, target)
	if err != nil {
		t.Fatal(err)
	}
	if want := "T\n\nA\n\nB"; m.Body != want {
		t.Errorf("append merge body = %q, want %q", m.Body, want)
	}
	if written.ReferenceCount != 2 {
		t.Errorf("references after merge = %d, want 2 (deduped, both had the same shared reference() URL for target/A)", written.ReferenceCount)
	}
}

func TestMergeMilestonesPrependOrdering(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", domain.RoadmapInput{
		Title: "Merge test", Goal: "goal",
		Milestones: []domain.MilestoneInput{
			{Title: "Target", Body: "T", References: []domain.ReferenceInput{reference()}},
			{Title: "SourceA", Body: "A", References: []domain.ReferenceInput{reference()}},
			{Title: "SourceB", Body: "B", References: []domain.ReferenceInput{reference()}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	target, srcA, srcB := created.MilestoneIDs[0], created.MilestoneIDs[1], created.MilestoneIDs[2]

	if _, err := f.svc.MergeMilestones(f.ctx, owner.ID, "", created.RoadmapID, target, []string{srcA, srcB}, "prepend", "keep_target", false); err != nil {
		t.Fatalf("prepend merge: %v", err)
	}
	m, err := f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, target)
	if err != nil {
		t.Fatal(err)
	}
	if want := "A\n\nB\n\nT"; m.Body != want {
		t.Errorf("prepend merge body = %q, want %q", m.Body, want)
	}
}

func TestMergeMilestonesQuizStrategies(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	q := quiz()
	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", domain.RoadmapInput{
		Title: "Merge quiz test", Goal: "goal",
		Milestones: []domain.MilestoneInput{
			{Title: "Target", Body: "T", References: []domain.ReferenceInput{reference()}},
			{Title: "Source", Body: "S", References: []domain.ReferenceInput{reference()}, Quiz: &q},
			{Title: "Filler", Body: "F", References: []domain.ReferenceInput{reference()}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	target, src := created.MilestoneIDs[0], created.MilestoneIDs[1]

	// keep_target: target has no Quiz, source does — target still has none.
	written, err := f.svc.MergeMilestones(f.ctx, owner.ID, "", created.RoadmapID, target, []string{src}, "append", "keep_target", false)
	if err != nil {
		t.Fatalf("keep_target merge: %v", err)
	}
	if written.HasQuiz {
		t.Error("keep_target should not have given the target a Quiz")
	}

	// Re-seed a fresh pair for combine.
	created2, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", domain.RoadmapInput{
		Title: "Merge quiz test 2", Goal: "goal",
		Milestones: []domain.MilestoneInput{
			{Title: "Target", Body: "T", References: []domain.ReferenceInput{reference()}},
			{Title: "Source", Body: "S", References: []domain.ReferenceInput{reference()}, Quiz: &q},
			{Title: "Filler", Body: "F", References: []domain.ReferenceInput{reference()}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	target2, src2 := created2.MilestoneIDs[0], created2.MilestoneIDs[1]
	written2, err := f.svc.MergeMilestones(f.ctx, owner.ID, "", created2.RoadmapID, target2, []string{src2}, "append", "combine", false)
	if err != nil {
		t.Fatalf("combine merge: %v", err)
	}
	if !written2.HasQuiz {
		t.Fatal("combine should have given the target a Quiz")
	}
	combined, err := f.svc.GetQuizForAgent(f.ctx, owner.ID, created2.RoadmapID, target2)
	if err != nil {
		t.Fatal(err)
	}
	if len(combined.Questions) != len(q.Questions) {
		t.Errorf("combined question count = %d, want %d (target had none)", len(combined.Questions), len(q.Questions))
	}

	// keep_none removes the Quiz entirely, even though the target now has one
	// from the combine merge above.
	extraSource, err := f.svc.AddMilestone(f.ctx, owner.ID, "", created2.RoadmapID, nil, domain.MilestoneInput{
		Title: "Source3", Body: "S3", References: []domain.ReferenceInput{reference()},
	})
	if err != nil {
		t.Fatal(err)
	}
	final, err := f.svc.MergeMilestones(f.ctx, owner.ID, "", created2.RoadmapID, target2, []string{extraSource.MilestoneID}, "append", "keep_none", false)
	if err != nil {
		t.Fatalf("keep_none merge: %v", err)
	}
	if final.HasQuiz {
		t.Error("keep_none should have removed the target's Quiz entirely, even though it had one from the earlier combine")
	}
	if n := f.count(t, `select count(*) from quizzes where milestone_id = $1::uuid`, target2); n != 0 {
		t.Errorf("quizzes row should be gone entirely, not just emptied, got %d rows", n)
	}
}

func TestMergeMilestonesRejectsEmptySourceList(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.MergeMilestones(f.ctx, owner.ID, "", created.RoadmapID, created.MilestoneIDs[0], []string{}, "append", "keep_target", false)
	if err == nil || rejectRule(t, err) != domain.RuleMergeSourceMismatch {
		t.Fatalf("want %s, got %v", domain.RuleMergeSourceMismatch, err)
	}
}

func TestMergeMilestonesRejectsSourceFromOtherRoadmap(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	a, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Roadmap A"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Roadmap B"))
	if err != nil {
		t.Fatal(err)
	}

	_, err = f.svc.MergeMilestones(f.ctx, owner.ID, "", a.RoadmapID, a.MilestoneIDs[0], []string{b.MilestoneIDs[0]}, "append", "keep_target", false)
	if err == nil || rejectRule(t, err) != domain.RuleMergeSourceMismatch {
		t.Fatalf("want %s, got %v", domain.RuleMergeSourceMismatch, err)
	}
}

func TestMergeMilestonesDeleteSourcesRemovesRowsAndRenumbers(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	target := created.MilestoneIDs[0]
	source := created.MilestoneIDs[1]
	survivor := created.MilestoneIDs[2]

	written, err := f.svc.MergeMilestones(f.ctx, owner.ID, "", created.RoadmapID, target, []string{source}, "append", "keep_target", true)
	if err != nil {
		t.Fatalf("merge with delete_sources: %v", err)
	}
	if written.MilestoneCount != 2 {
		t.Errorf("milestone_count after deleting one source = %d, want 2", written.MilestoneCount)
	}
	if n := f.count(t, `select count(*) from milestones where roadmap_id = $1::uuid`, created.RoadmapID); n != 2 {
		t.Errorf("milestones remaining = %d, want 2", n)
	}
	survivorOrdinal := f.count(t, `select ordinal from milestones where id = $1::uuid`, survivor)
	if survivorOrdinal != 2 {
		t.Errorf("surviving Milestone's ordinal after renumbering = %d, want 2 (contiguous, no gap)", survivorOrdinal)
	}
}

func TestGetQuizForAgentIncludesAnswerKey(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	got, err := f.svc.GetQuizForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision == nil || *got.Revision != 1 {
		t.Errorf("revision = %v, want 1", got.Revision)
	}
	found := false
	for _, q := range got.Questions {
		for _, c := range q.Choices {
			if c.IsCorrect {
				found = true
			}
		}
	}
	if !found {
		t.Error("get_quiz must include the answer key")
	}
}
