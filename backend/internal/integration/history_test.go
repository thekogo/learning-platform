package integration

import (
	"errors"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
)

func TestGetMilestoneHistoryOrdersNewestFirstAndCapsAtTen(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]

	var titles []string
	for i := 0; i < 12; i++ {
		title := string(rune('A' + i))
		titles = append(titles, title)
		if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, &title, nil, nil, false, nil); err != nil {
			t.Fatalf("update %d: %v", i, err)
		}
	}

	history, err := f.svc.GetMilestoneHistory(f.ctx, owner.ID, created.RoadmapID, milestoneID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 10 {
		t.Fatalf("got %d history entries, want 10 (the ring buffer cap)", len(history))
	}
	// Newest first: the most recent snapshot is the title just before the
	// LAST update (titles[10], since titles[11] is the current live title,
	// never itself a history row).
	if got, want := history[0].Title, titles[10]; got != want {
		t.Errorf("newest history entry title = %q, want %q", got, want)
	}
	// 12 updates push 12 snapshots total (the original seeded title, then
	// titles[0..10] — titles[11] is only ever the live title, never itself
	// pushed). The ring buffer keeps the newest 10, evicting the 2 oldest:
	// the original seeded title and titles[0]. Oldest surviving is titles[1].
	if got, want := history[len(history)-1].Title, titles[1]; got != want {
		t.Errorf("oldest surviving history entry title = %q, want %q", got, want)
	}
}

func TestGetMilestoneHistoryReturnsEmptyForPinnedCaller(t *testing.T) {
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
	shared, err := f.svc.GetSharedRoadmap(f.ctx, sharee.ID, created.RoadmapID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.EnrollInShared(f.ctx, sharee.ID, created.RoadmapID); err != nil {
		t.Fatal(err)
	}

	history, err := f.svc.GetMilestoneHistory(f.ctx, sharee.ID, created.RoadmapID, shared.Milestones[0].ID, 0)
	if err != nil {
		t.Fatalf("a pinned caller's history read should not error: %v", err)
	}
	if len(history) != 0 {
		t.Errorf("got %d entries for pinned content, want 0", len(history))
	}
}

func TestRestoreMilestoneVersionUndoesAndIsItselfUndoable(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	milestoneID := created.MilestoneIDs[0]
	original, err := f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}

	second := "Second title"
	if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, &second, nil, nil, false, nil); err != nil {
		t.Fatal(err)
	}
	history, err := f.svc.GetMilestoneHistory(f.ctx, owner.ID, created.RoadmapID, milestoneID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].Title != original.Title {
		t.Fatalf("expected one history entry holding the original title, got %+v", history)
	}
	firstSnapshotID := history[0].HistoryID

	if _, err := f.svc.RestoreMilestoneVersion(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, firstSnapshotID, nil); err != nil {
		t.Fatalf("restore: %v", err)
	}
	restored, err := f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Title != original.Title {
		t.Errorf("title after restore = %q, want %q", restored.Title, original.Title)
	}

	// The restore itself pushed a snapshot of "Second title" — restoring
	// that undoes the restore.
	historyAfterRestore, err := f.svc.GetMilestoneHistory(f.ctx, owner.ID, created.RoadmapID, milestoneID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(historyAfterRestore) != 2 {
		t.Fatalf("got %d history entries after the restore, want 2", len(historyAfterRestore))
	}
	if historyAfterRestore[0].Title != second {
		t.Fatalf("newest history entry after restore should hold %q, got %q", second, historyAfterRestore[0].Title)
	}
	secondSnapshotID := historyAfterRestore[0].HistoryID

	if _, err := f.svc.RestoreMilestoneVersion(f.ctx, owner.ID, "", created.RoadmapID, milestoneID, secondSnapshotID, nil); err != nil {
		t.Fatalf("restoring the restore: %v", err)
	}
	final, err := f.svc.GetMilestoneForAgent(f.ctx, owner.ID, created.RoadmapID, milestoneID)
	if err != nil {
		t.Fatal(err)
	}
	if final.Title != second {
		t.Errorf("title after undoing the restore = %q, want %q", final.Title, second)
	}
}

func TestRestoreMilestoneVersionRejectsHistoryFromAnotherMilestone(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	a, b := created.MilestoneIDs[0], created.MilestoneIDs[1]

	titleA := "A edited"
	if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, a, &titleA, nil, nil, false, nil); err != nil {
		t.Fatal(err)
	}
	historyA, err := f.svc.GetMilestoneHistory(f.ctx, owner.ID, created.RoadmapID, a, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(historyA) == 0 {
		t.Fatal("expected at least one history entry for A")
	}

	_, err = f.svc.RestoreMilestoneVersion(f.ctx, owner.ID, "", created.RoadmapID, b, historyA[0].HistoryID, nil)
	if err == nil {
		t.Fatal("restoring Milestone B from Milestone A's history should be rejected")
	}
	var e *apierr.Error
	if !errors.As(err, &e) || e.Code != apierr.CodeNotFound {
		t.Fatalf("expected a not_found error, got %v", err)
	}
}

func TestRestoreMilestoneVersionOnFreshForkExplainsNoHistory(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	sharee := f.learner(t, "sharee")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	// Give the owner's copy some history before publishing, so there is a
	// real history id in the system — just not on the Fork the sharee is
	// about to create.
	title := "Owner's own edit"
	if _, err := f.svc.UpdateMilestone(f.ctx, owner.ID, "", created.RoadmapID, created.MilestoneIDs[0], &title, nil, nil, false, nil); err != nil {
		t.Fatal(err)
	}
	ownerHistory, err := f.svc.GetMilestoneHistory(f.ctx, owner.ID, created.RoadmapID, created.MilestoneIDs[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ownerHistory) == 0 {
		t.Fatal("expected the owner's Milestone to have history by now")
	}

	if _, err := f.svc.PublishRoadmap(f.ctx, owner.ID, "", created.RoadmapID); err != nil {
		t.Fatal(err)
	}
	shared, err := f.svc.GetSharedRoadmap(f.ctx, sharee.ID, created.RoadmapID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.EnrollInShared(f.ctx, sharee.ID, created.RoadmapID); err != nil {
		t.Fatal(err)
	}
	pubMilestoneID := shared.Milestones[0].ID

	// The sharee's first write forks. Even a real history id (the owner's
	// own) cannot resolve on the brand-new Fork, which has none yet.
	_, err = f.svc.RestoreMilestoneVersion(f.ctx, sharee.ID, "", created.RoadmapID, pubMilestoneID, ownerHistory[0].HistoryID, nil)
	if err == nil {
		t.Fatal("restoring on a Milestone that just forked should be rejected — the Fork has no history of its own")
	}
	var e *apierr.Error
	if !errors.As(err, &e) || e.Code != apierr.CodeNotFound {
		t.Fatalf("expected a not_found error, got %v", err)
	}
}
