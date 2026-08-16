package integration

import "testing"

func TestSearchContentFindsOwnedMilestones(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	title := "## Borrow checker\nThe borrow checker enforces aliasing rules at compile time."
	if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, created.MilestoneIDs[1], nil, &title, nil, false, nil); err != nil {
		t.Fatal(err)
	}

	hits, err := f.svc.SearchContent(f.ctx, owner.ID, nil, "borrow checker")
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 {
		t.Fatalf("got %d hits, want 1", len(hits))
	}
	if hits[0].MilestoneID != created.MilestoneIDs[1] {
		t.Errorf("hit milestone_id = %s, want %s", hits[0].MilestoneID, created.MilestoneIDs[1])
	}
	if hits[0].RoadmapID != created.RoadmapID {
		t.Errorf("hit roadmap_id = %s, want %s", hits[0].RoadmapID, created.RoadmapID)
	}
}

func TestSearchContentFindsPinnedMilestonesOnlyWhenEnrolled(t *testing.T) {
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

	// Before enrolling, the sharee cannot find it.
	hits, err := f.svc.SearchContent(f.ctx, sharee.ID, nil, "Move semantics")
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("got %d hits before enrolling, want 0", len(hits))
	}

	if _, err := f.svc.EnrollInShared(f.ctx, sharee.ID, created.RoadmapID); err != nil {
		t.Fatal(err)
	}
	hits, err = f.svc.SearchContent(f.ctx, sharee.ID, nil, "Move semantics")
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 {
		t.Fatal("after enrolling, the sharee should find the pinned Roadmap's content")
	}
	if hits[0].RoadmapID != created.RoadmapID {
		t.Errorf("hit roadmap_id = %s, want the live Roadmap id %s, not a Published Version id", hits[0].RoadmapID, created.RoadmapID)
	}
}

func TestSearchContentScopedToOneRoadmap(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	a, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Roadmap Alpha"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Roadmap Beta")); err != nil {
		t.Fatal(err)
	}
	// Both Roadmaps share the same seeded content ("Move semantics"), so an
	// unscoped search would find both.
	scopedID := a.RoadmapID
	hits, err := f.svc.SearchContent(f.ctx, owner.ID, &scopedID, "Move semantics")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hits {
		if h.RoadmapID != a.RoadmapID {
			t.Errorf("scoped search returned a hit from %s, want only %s", h.RoadmapID, a.RoadmapID)
		}
	}
	if len(hits) == 0 {
		t.Fatal("expected at least one hit in the scoped Roadmap")
	}
}

func TestSearchContentNeverCrossesLearners(t *testing.T) {
	f := newFixture(t)
	a := f.learner(t, "learner-a")
	b := f.learner(t, "learner-b")

	if _, err := f.svc.CreateRoadmap(f.ctx, a.ID, "", roadmapInput("Learner A's roadmap")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateRoadmap(f.ctx, b.ID, "", roadmapInput("Learner B's roadmap")); err != nil {
		t.Fatal(err)
	}

	hitsA, err := f.svc.SearchContent(f.ctx, a.ID, nil, "Move semantics")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hitsA {
		found, err := f.svc.GetMilestoneForAgent(f.ctx, a.ID, h.RoadmapID, h.MilestoneID)
		if err != nil {
			t.Fatalf("learner A's own search returned a Milestone they cannot read: %v", err)
		}
		_ = found
	}

	hitsB, err := f.svc.SearchContent(f.ctx, b.ID, nil, "Move semantics")
	if err != nil {
		t.Fatal(err)
	}
	aRoadmaps := map[string]bool{}
	for _, h := range hitsA {
		aRoadmaps[h.RoadmapID] = true
	}
	for _, h := range hitsB {
		if aRoadmaps[h.RoadmapID] {
			t.Errorf("learner B's search returned learner A's roadmap %s", h.RoadmapID)
		}
	}
}

func TestSearchContentRejectsEmptyQuery(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	_, err := f.svc.SearchContent(f.ctx, owner.ID, nil, "   ")
	if err == nil {
		t.Fatal("an empty (or all-whitespace) query should be rejected")
	}
}
