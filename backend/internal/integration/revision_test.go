package integration

import (
	"errors"
	"strings"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
)

// TestUpdateMilestoneBumpsRevisionAndSnapshotsHistory covers ADR-0005's core
// mechanism: every update_milestone call increments revision by one and
// records the pre-write state in milestone_history.
func TestUpdateMilestoneBumpsRevisionAndSnapshotsHistory(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	first, err := f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if first.Revision == nil || *first.Revision != 1 {
		t.Fatalf("a freshly created Milestone should start at revision 1, got %v", first.Revision)
	}

	titleA := "Move semantics, revisited"
	written, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, &titleA, nil, nil, false, nil)
	if err != nil {
		t.Fatalf("first update: %v", err)
	}
	if written.Revision != 2 {
		t.Errorf("revision after one update = %d, want 2", written.Revision)
	}

	titleB := "Move semantics, once more"
	written2, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, &titleB, nil, nil, false, nil)
	if err != nil {
		t.Fatalf("second update: %v", err)
	}
	if written2.Revision != 3 {
		t.Errorf("revision after two updates = %d, want 3", written2.Revision)
	}

	if n := f.count(t, `select count(*) from milestone_history where milestone_id = $1::uuid`, milestoneID); n != 2 {
		t.Errorf("two overwriting updates should leave two history snapshots, got %d", n)
	}
}

// TestUpdateMilestoneRejectsStaleRevision confirms a stale expected_revision
// is rejected as a conflict, and that the rejected write never applied.
func TestUpdateMilestoneRejectsStaleRevision(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	titleA := "First writer wins"
	if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, &titleA, nil, nil, false, nil); err != nil {
		t.Fatalf("first update: %v", err)
	}

	stale := 1
	titleB := "Second writer, stale revision"
	_, err = f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, &titleB, nil, nil, false, &stale)
	if err == nil {
		t.Fatal("a stale expected_revision should be rejected")
	}
	var e *apierr.Error
	if !errors.As(err, &e) || e.Code != apierr.CodeConflict {
		t.Fatalf("expected a conflict error, got %v", err)
	}
	if !strings.Contains(e.Message, "expected_revision") {
		t.Errorf("the conflict message should name the mismatch, got %q", e.Message)
	}

	current, err := f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Title != titleA {
		t.Errorf("the rejected write must not have applied: title = %q, want %q", current.Title, titleA)
	}
}

// TestUpdateMilestoneOmittedRevisionNeverConflicts confirms expected_revision
// is best-effort: omitting it always succeeds regardless of how many writes
// happened in between.
func TestUpdateMilestoneOmittedRevisionNeverConflicts(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	for i, title := range []string{"First", "Second", "Third"} {
		if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, &title, nil, nil, false, nil); err != nil {
			t.Fatalf("update %d with no expected_revision should never conflict: %v", i, err)
		}
	}
}

// TestUpdateMilestoneForkedRevisionMessageNamesTheFork covers ADR-0005's
// carve-out: a revision conflict on a call that also just forked must say so
// explicitly, since the fix (re-fetch under the new roadmap_id) differs from
// the ordinary "someone else edited it" case.
func TestUpdateMilestoneForkedRevisionMessageNamesTheFork(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	sharee := f.learner(t, "sharee")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.PublishRoadmap(f.ctx, owner.ID, "", created.RoadmapID); err != nil {
		t.Fatalf("publishing: %v", err)
	}
	shared, err := f.svc.GetSharedRoadmap(f.ctx, sharee.ID, created.RoadmapID)
	if err != nil {
		t.Fatalf("reading shared roadmap: %v", err)
	}
	if _, err := f.svc.EnrollInShared(f.ctx, sharee.ID, created.RoadmapID); err != nil {
		t.Fatalf("enrolling: %v", err)
	}
	pubMilestoneID := shared.Milestones[0].ID

	// A stale expected_revision the sharee could only have gotten by reading
	// the Published Milestone before this, their very first edit — which is
	// exactly the moment a Fork gets created underneath the write.
	stale := 99
	title := "My rewrite"
	_, err = f.svc.UpdateMilestone(f.ctx, sharee.ID, "", created.RoadmapID, pubMilestoneID, &title, nil, nil, false, &stale)
	if err == nil {
		t.Fatal("a stale revision against a Published Milestone id should be rejected")
	}
	var e *apierr.Error
	if !errors.As(err, &e) || e.Code != apierr.CodeConflict {
		t.Fatalf("expected a conflict error, got %v", err)
	}
	if !strings.Contains(e.Message, "forked") {
		t.Errorf("the conflict message should name the fork, got %q", e.Message)
	}
}

// TestGetMilestoneForAgentIncludesAnswerKeyAndRevision confirms the
// authoring Agent's read includes what the Learner-facing quiz view must
// never leak.
func TestGetMilestoneForAgentIncludesAnswerKeyAndRevision(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0] // seeded with a Quiz by roadmapInput

	detail, err := f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Quiz == nil {
		t.Fatal("this Milestone was seeded with a Quiz")
	}
	if detail.Quiz.Revision == nil || *detail.Quiz.Revision != 1 {
		t.Errorf("quiz revision = %v, want 1", detail.Quiz.Revision)
	}
	foundCorrect := false
	for _, q := range detail.Quiz.Questions {
		for _, c := range q.Choices {
			if c.IsCorrect {
				foundCorrect = true
			}
		}
	}
	if !foundCorrect {
		t.Error("get_milestone's embedded quiz must include the answer key — none of the choices came back is_correct")
	}
}

// TestGetMilestoneForAgentWorksForPinnedLearner confirms reads work
// identically for content the Learner is merely pinned to, per ADR-0005.
func TestGetMilestoneForAgentWorksForPinnedLearner(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	sharee := f.learner(t, "sharee")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.PublishRoadmap(f.ctx, owner.ID, "", created.RoadmapID); err != nil {
		t.Fatalf("publishing: %v", err)
	}
	shared, err := f.svc.GetSharedRoadmap(f.ctx, sharee.ID, created.RoadmapID)
	if err != nil {
		t.Fatalf("reading shared roadmap: %v", err)
	}
	pubMilestoneID := shared.Milestones[0].ID

	// Before enrolling: no Enrollment yet, so Progress must be nil, not a
	// fabricated not_started — but the read itself still succeeds.
	beforeEnroll, err := f.svc.GetMilestoneForAgent(f.ctx, sharee.ID, created.RoadmapID, pubMilestoneID)
	if err != nil {
		t.Fatalf("reading a pinned Milestone before enrolling: %v", err)
	}
	if beforeEnroll.Progress != nil {
		t.Errorf("progress before any Enrollment should be nil, got %+v", beforeEnroll.Progress)
	}
	if beforeEnroll.Revision != nil {
		t.Errorf("revision for Published content should be nil, got %v", beforeEnroll.Revision)
	}

	if _, err := f.svc.EnrollInShared(f.ctx, sharee.ID, created.RoadmapID); err != nil {
		t.Fatalf("enrolling: %v", err)
	}
	afterEnroll, err := f.svc.GetMilestoneForAgent(f.ctx, sharee.ID, created.RoadmapID, pubMilestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if afterEnroll.Progress == nil {
		t.Error("progress after enrolling should no longer be nil")
	}
}

// TestGetMilestonesForAgentRejectsOverCap confirms the bulk read enforces
// the same 30-Milestone ceiling a single Roadmap is bounded to, and logs the
// rejection like every other validation failure.
func TestGetMilestonesForAgentRejectsOverCap(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}

	ids := make([]string, 31)
	for i := range ids {
		ids[i] = created.MilestoneIDs[0]
	}
	_, err = f.svc.GetMilestonesForAgent(f.ctx, owner.ID, created.RoadmapID, ids)
	if err == nil {
		t.Fatal("31 ids should be rejected — 30 is the most a Roadmap can ever hold")
	}
	var e *apierr.Error
	if !errors.As(err, &e) || e.Code != apierr.CodeValidation {
		t.Fatalf("expected a validation error, got %v", err)
	}
	if n := f.count(t, `select count(*) from validation_rejections where rule = $1`, "bulk_milestone_limit"); n != 1 {
		t.Errorf("the rejection should be logged, got %d rows", n)
	}
}
