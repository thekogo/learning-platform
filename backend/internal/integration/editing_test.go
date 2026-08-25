package integration

import (
	"errors"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// TestEditMilestoneOwnerSucceeds is Editor Mode's core path: an owner
// replaces title/body/references and reads back the same full MilestoneDetail
// shape GET answers with, revision bumped and is_owner true.
func TestEditMilestoneOwnerSucceeds(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	before, err := f.svc.GetMilestone(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if before.Revision != 1 {
		t.Fatalf("a freshly created Milestone should start at revision 1, got %d", before.Revision)
	}
	if !before.IsOwner {
		t.Fatal("the owner's own read should say is_owner: true")
	}

	newRefs := []domain.ReferenceInput{{URL: "https://doc.rust-lang.org/nomicon/", Title: "The Nomicon"}}
	detail, err := f.svc.EditMilestone(f.ctx, owner.ID, created.RoadmapID, milestoneID,
		"Move semantics, edited", "New study material.", newRefs, before.Revision)
	if err != nil {
		t.Fatalf("editing: %v", err)
	}

	if detail.Title != "Move semantics, edited" {
		t.Errorf("title = %q", detail.Title)
	}
	if detail.Body != "New study material." {
		t.Errorf("body = %q", detail.Body)
	}
	if len(detail.References) != 1 || detail.References[0].URL != newRefs[0].URL {
		t.Errorf("references = %+v", detail.References)
	}
	if detail.Revision != before.Revision+1 {
		t.Errorf("revision = %d, want %d", detail.Revision, before.Revision+1)
	}
	if !detail.IsOwner {
		t.Error("is_owner should be true for the owner's own edit")
	}

	// The response is a fresh read, not a stale echo.
	reread, err := f.svc.GetMilestone(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if reread.Title != detail.Title || reread.Revision != detail.Revision {
		t.Errorf("GetMilestone after the edit = %+v, want it to match the edit's response %+v", reread, detail)
	}
}

// TestEditMilestoneNonOwnerNotFoundNoFork is the one place ADR-0006
// deliberately diverges from every other UpdateMilestone caller: a Learner
// without ownership is rejected outright, the same not_found a missing
// Milestone would give, and the Roadmap is never forked as a side effect.
func TestEditMilestoneNonOwnerNotFoundNoFork(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	sharee := f.learner(t, "sharee")
	stranger := f.learner(t, "stranger")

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

	roadmapsBefore := f.count(t, `select count(*) from roadmaps`)

	// A sharee pinned to this Roadmap via sharing, but not its owner.
	_, err = f.svc.EditMilestone(f.ctx, sharee.ID, created.RoadmapID, pubMilestoneID,
		"Hijacked", "Not the owner's material.", []domain.ReferenceInput{reference()}, 1)
	assertNotFound(t, err, "a sharee editing a Roadmap they don't own")

	// A stranger with no relationship to the Roadmap at all.
	_, err = f.svc.EditMilestone(f.ctx, stranger.ID, created.RoadmapID, created.MilestoneIDs[0],
		"Hijacked", "Not the owner's material.", []domain.ReferenceInput{reference()}, 1)
	assertNotFound(t, err, "a stranger editing a Roadmap they have no relationship to")

	if n := f.count(t, `select count(*) from roadmaps`); n != roadmapsBefore {
		t.Errorf("roadmaps went from %d to %d; a rejected non-owner edit must not fork", roadmapsBefore, n)
	}
	if n := f.count(t, `select count(*) from roadmaps where forked_from = $1::uuid`, created.RoadmapID); n != 0 {
		t.Errorf("found %d Fork(s) of the Roadmap; a rejected non-owner edit must not fork", n)
	}

	// The owner's content is untouched.
	original, err := f.svc.GetMilestone(f.ctx, owner.ID, created.RoadmapID, created.MilestoneIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	if original.Title == "Hijacked" {
		t.Error("the rejected edit leaked into the owner's Milestone")
	}
}

func assertNotFound(t *testing.T, err error, what string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s should be rejected", what)
	}
	var e *apierr.Error
	if !errors.As(err, &e) || e.Code != apierr.CodeNotFound {
		t.Fatalf("%s: expected a not_found error, got %v", what, err)
	}
}

// TestEditMilestoneStaleRevisionConflicts confirms EditMilestone revision-checks
// exactly like the Agent's update_milestone does.
func TestEditMilestoneStaleRevisionConflicts(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	if _, err := f.svc.EditMilestone(f.ctx, owner.ID, created.RoadmapID, milestoneID,
		"First edit", "Body one.", []domain.ReferenceInput{reference()}, 1); err != nil {
		t.Fatalf("first edit: %v", err)
	}

	_, err = f.svc.EditMilestone(f.ctx, owner.ID, created.RoadmapID, milestoneID,
		"Second edit", "Body two.", []domain.ReferenceInput{reference()}, 1)
	if err == nil {
		t.Fatal("a stale expected_revision should be rejected")
	}
	var e *apierr.Error
	if !errors.As(err, &e) || e.Code != apierr.CodeConflict {
		t.Fatalf("expected a conflict error, got %v", err)
	}

	current, err := f.svc.GetMilestone(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Title != "First edit" {
		t.Errorf("the rejected write must not have applied: title = %q", current.Title)
	}
}

// TestEditMilestonePropagatesValidation confirms EditMilestone does not
// reimplement UpdateMilestone's validation, just reuses it untouched.
func TestEditMilestonePropagatesValidation(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	before, err := f.svc.GetMilestone(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.svc.EditMilestone(f.ctx, owner.ID, created.RoadmapID, milestoneID,
		"", "Body.", []domain.ReferenceInput{reference()}, before.Revision); err == nil {
		t.Error("an empty title should be refused")
	}
	if _, err := f.svc.EditMilestone(f.ctx, owner.ID, created.RoadmapID, milestoneID,
		"A title", "Body.", []domain.ReferenceInput{}, before.Revision); err == nil {
		t.Error("empty references should be refused; a Milestone needs at least one")
	}

	// Neither refusal should have applied.
	after, err := f.svc.GetMilestone(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != before.Revision {
		t.Errorf("a rejected edit must not bump revision: %d -> %d", before.Revision, after.Revision)
	}
}

// TestGetMilestonePinnedShowsNoRevisionOrOwnership confirms GET's Published
// side of the contract: is_owner false and revision 0, since a Published
// Milestone has no Revision at all (ADR-0005).
func TestGetMilestonePinnedShowsNoRevisionOrOwnership(t *testing.T) {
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

	pinned, err := f.svc.GetMilestone(f.ctx, sharee.ID, created.RoadmapID, pubMilestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if pinned.IsOwner {
		t.Error("a pinned, non-owned Milestone should report is_owner: false")
	}
	if pinned.Revision != 0 {
		t.Errorf("revision = %d, want 0 for Published content", pinned.Revision)
	}

	owned, err := f.svc.GetMilestone(f.ctx, owner.ID, created.RoadmapID, created.MilestoneIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	if !owned.IsOwner {
		t.Error("the owner's own read should report is_owner: true")
	}
	if owned.Revision != 1 {
		t.Errorf("revision = %d, want 1 for a freshly created Milestone", owned.Revision)
	}
}
