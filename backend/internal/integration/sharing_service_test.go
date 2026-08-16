package integration

import (
	"errors"
	"net/http"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
)

// TestForkOnWrite exercises the service layer's LockOrFork sweep: a Learner
// pinned to someone else's shared Roadmap edits it through the ordinary
// authoring calls, and the edit lands on an automatically created Fork
// instead of the original.
func TestForkOnWrite(t *testing.T) {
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

	// The sharee reads the share link and enrolls, which is how they come to
	// hold Published Milestone ids for this Roadmap.
	shared, err := f.svc.GetSharedRoadmap(f.ctx, sharee.ID, created.RoadmapID)
	if err != nil {
		t.Fatalf("reading shared roadmap: %v", err)
	}
	if shared.Owned {
		t.Fatal("the sharee does not own this Roadmap")
	}
	if _, err := f.svc.EnrollInShared(f.ctx, sharee.ID, created.RoadmapID); err != nil {
		t.Fatalf("enrolling: %v", err)
	}
	pubMilestoneID := shared.Milestones[0].ID

	newTitle := "My rewrite"
	written, err := f.svc.UpdateMilestone(f.ctx, sharee.ID, "", created.RoadmapID, pubMilestoneID, &newTitle, nil, nil, false, nil)
	if err != nil {
		t.Fatalf("editing a shared Roadmap: %v", err)
	}
	if !written.Forked {
		t.Fatal("editing a pinned, non-owned Roadmap must fork")
	}
	if written.RoadmapID == created.RoadmapID {
		t.Fatal("the Fork must not be the original Roadmap id")
	}
	forkID := written.RoadmapID

	// The original is untouched.
	original, err := f.svc.GetRoadmap(f.ctx, owner.ID, created.RoadmapID)
	if err != nil {
		t.Fatal(err)
	}
	if original.Milestones[0].Title == newTitle {
		t.Fatal("the edit leaked into the original Roadmap")
	}

	// The Fork carries the edit and is owned by the sharee.
	forkDetail, err := f.svc.GetRoadmap(f.ctx, sharee.ID, forkID)
	if err != nil {
		t.Fatalf("reading the fork: %v", err)
	}
	if !forkDetail.Owned {
		t.Fatal("the sharee should own their Fork")
	}
	if forkDetail.ForkedFrom == nil || *forkDetail.ForkedFrom != created.RoadmapID {
		t.Errorf("fork.ForkedFrom = %v, want %s", forkDetail.ForkedFrom, created.RoadmapID)
	}
	if forkDetail.Milestones[0].Title != newTitle {
		t.Errorf("fork milestone title = %q, want %q", forkDetail.Milestones[0].Title, newTitle)
	}

	// A second edit, now using the Fork's own id, does not fork again.
	again := "Second rewrite"
	written2, err := f.svc.UpdateMilestone(f.ctx, sharee.ID, "", forkID, forkDetail.Milestones[0].ID, &again, nil, nil, false, nil)
	if err != nil {
		t.Fatalf("editing the fork: %v", err)
	}
	if written2.Forked {
		t.Fatal("editing a Roadmap the Learner now owns must not fork again")
	}
	if written2.RoadmapID != forkID {
		t.Errorf("second edit roadmap_id = %s, want %s", written2.RoadmapID, forkID)
	}
}

// TestPublishAndShareRoadmap exercises PublishRoadmap and GetSharedRoadmap
// end to end through the service layer.
func TestPublishAndShareRoadmap(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	visitor := f.learner(t, "visitor")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}

	// Never published: not even the owner can preview a share link yet.
	if _, err := f.svc.GetSharedRoadmap(f.ctx, owner.ID, created.RoadmapID); err == nil {
		t.Fatal("an unpublished Roadmap should not be shareable")
	}

	pv, err := f.svc.PublishRoadmap(f.ctx, owner.ID, "", created.RoadmapID)
	if err != nil {
		t.Fatalf("publishing: %v", err)
	}
	if pv.MilestoneCount != 3 {
		t.Errorf("published milestone_count = %d, want 3", pv.MilestoneCount)
	}

	ownerView, err := f.svc.GetSharedRoadmap(f.ctx, owner.ID, created.RoadmapID)
	if err != nil {
		t.Fatal(err)
	}
	if !ownerView.Owned {
		t.Error("the owner previewing their own share link should see owned: true")
	}

	visitorView, err := f.svc.GetSharedRoadmap(f.ctx, visitor.ID, created.RoadmapID)
	if err != nil {
		t.Fatal(err)
	}
	if visitorView.Owned {
		t.Error("a visitor should see owned: false")
	}
	if len(visitorView.Milestones) != 3 {
		t.Errorf("visitor sees %d Milestones, want 3", len(visitorView.Milestones))
	}
	if visitorView.Enrollment != nil {
		t.Error("a visitor who has not enrolled should carry no Enrollment")
	}
}

// TestEnrollInShared exercises EnrollInShared's stickiness and its refusal
// when the caller already owns the Roadmap.
func TestEnrollInShared(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	sharee := f.learner(t, "sharee")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.PublishRoadmap(f.ctx, owner.ID, "", created.RoadmapID); err != nil {
		t.Fatal(err)
	}

	first, err := f.svc.EnrollInShared(f.ctx, sharee.ID, created.RoadmapID)
	if err != nil {
		t.Fatalf("enrolling: %v", err)
	}
	second, err := f.svc.EnrollInShared(f.ctx, sharee.ID, created.RoadmapID)
	if err != nil {
		t.Fatalf("enrolling again: %v", err)
	}
	if first.ID != second.ID {
		t.Error("EnrollInShared must be sticky, not create a second Enrollment")
	}

	if _, err := f.svc.EnrollInShared(f.ctx, owner.ID, created.RoadmapID); err == nil {
		t.Fatal("an owner enrolling in their own Roadmap should be refused")
	} else {
		var e *apierr.Error
		if !errors.As(err, &e) || e.Status != http.StatusConflict {
			t.Fatalf("owner self-enroll error = %v, want 409", err)
		}
	}
}

// TestUnsharedRoadmapStaysHidden extends the "absent and forbidden are the
// same answer" invariant TestOneLearnerCannotTouchAnother checks to Phase
// 1.5: a Learner with no ownership and no Enrollment gets 404 from every
// sharing-aware read on a Roadmap that was never published, and can freely
// preview one that was — read-only, until they touch progress or enroll.
func TestUnsharedRoadmapStaysHidden(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	stranger := f.learner(t, "stranger")

	unpublished, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Unpublished"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.GetSharedRoadmap(f.ctx, stranger.ID, unpublished.RoadmapID); err == nil {
		t.Error("a never-published Roadmap should not be shareable")
	}
	if _, err := f.svc.GetProgress(f.ctx, stranger.ID, unpublished.RoadmapID); err == nil {
		t.Error("a stranger should not read progress on an unpublished Roadmap")
	}
	if _, err := f.svc.GetQuiz(f.ctx, stranger.ID, unpublished.RoadmapID, unpublished.MilestoneIDs[0]); err == nil {
		t.Error("a stranger should not read a Quiz on an unpublished Roadmap")
	}

	published, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Published"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.PublishRoadmap(f.ctx, owner.ID, "", published.RoadmapID); err != nil {
		t.Fatal(err)
	}

	view, err := f.svc.GetSharedRoadmap(f.ctx, stranger.ID, published.RoadmapID)
	if err != nil {
		t.Fatalf("a published Roadmap should be freely previewable: %v", err)
	}
	if len(view.Milestones) != 3 {
		t.Errorf("preview shows %d Milestones, want 3", len(view.Milestones))
	}

	// Read-only until enrolled: GetRoadmap ("my Roadmaps") is not the preview
	// page, and must not show a Roadmap the stranger has never touched.
	if _, err := f.svc.GetRoadmap(f.ctx, stranger.ID, published.RoadmapID); err == nil {
		t.Error("GetRoadmap should 404 for a Learner who has viewed but never enrolled")
	}

	// Touching progress enrolls lazily, exactly like Phase 1 does for an
	// owner's freshly created Roadmap.
	inProgress := "in_progress"
	if _, err := f.svc.SetMilestoneProgress(f.ctx, stranger.ID, published.RoadmapID, view.Milestones[0].ID, &inProgress, nil, false); err != nil {
		t.Fatalf("setting progress should lazily enroll: %v", err)
	}
	if _, err := f.svc.GetRoadmap(f.ctx, stranger.ID, published.RoadmapID); err != nil {
		t.Errorf("GetRoadmap should now succeed, once enrolled: %v", err)
	}
}
