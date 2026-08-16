package integration

import (
	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/store"
	"testing"
)

// TestPublishPinAndFork exercises the store layer Phase 1.5 adds: publishing a
// snapshot, a non-owner pinning to it, tracking progress and an Attempt
// against the pin, and forking the moment that non-owner would edit content.
// This is store-level, not service-level: the service/MCP/web sweep that
// wires LockOrFork into every authoring call is still to come.
func TestPublishPinAndFork(t *testing.T) {
	f := newFixture(t)
	owner := f.learner(t, "owner")
	sharee := f.learner(t, "sharee")
	stranger := f.learner(t, "stranger")

	created, err := f.svc.CreateRoadmap(f.ctx, owner.ID, "", roadmapInput("Rust ownership"))
	if err != nil {
		t.Fatal(err)
	}
	roadmapID := created.RoadmapID
	milestoneID := created.MilestoneIDs[0]

	var pv domain.PublishedVersion
	if err := f.store.InTx(f.ctx, func(tx *store.Store) error {
		var err error
		pv, err = tx.PublishRoadmap(f.ctx, roadmapID)
		return err
	}); err != nil {
		t.Fatalf("publishing: %v", err)
	}
	if pv.Title != "Rust ownership" {
		t.Errorf("published title = %q, want %q", pv.Title, "Rust ownership")
	}

	latest, found, err := f.store.LatestPublishedVersion(f.ctx, roadmapID)
	if err != nil || !found {
		t.Fatalf("LatestPublishedVersion: found=%v err=%v", found, err)
	}
	if latest.ID != pv.ID {
		t.Fatalf("latest published version id mismatch")
	}

	pubMilestones, err := f.store.ListPublishedMilestones(f.ctx, pv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pubMilestones) != 3 {
		t.Fatalf("published milestones = %d, want 3", len(pubMilestones))
	}
	pubMilestoneID := pubMilestones[0].ID
	if !pubMilestones[0].HasQuiz {
		t.Fatal("the first published milestone should carry the Quiz")
	}

	// A non-owner pins to it, lazily, exactly like a fresh Enrollment on an
	// owned Roadmap is created lazily today.
	enrollment, err := f.store.EnsurePinnedEnrollment(f.ctx, sharee.ID, roadmapID)
	if err != nil {
		t.Fatalf("pinning: %v", err)
	}
	if enrollment.PublishedVersionID == nil || *enrollment.PublishedVersionID != pv.ID {
		t.Fatalf("enrollment not pinned to the published version")
	}
	again, err := f.store.EnsurePinnedEnrollment(f.ctx, sharee.ID, roadmapID)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != enrollment.ID {
		t.Error("EnsurePinnedEnrollment must be sticky, not create a second row")
	}

	// The sharee's Roadmap list should show it, unowned, alongside its content.
	list, err := f.store.ListRoadmaps(f.ctx, sharee.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Owned {
		t.Fatalf("sharee's list = %+v, want one unowned entry", list)
	}
	if list[0].MilestoneCount != 3 {
		t.Errorf("pinned milestone_count = %d, want 3", list[0].MilestoneCount)
	}

	// Progress against the pin.
	status := domain.StatusDone
	confidence := 5
	p, err := f.store.SetPublishedMilestoneProgress(f.ctx, enrollment.ID, pubMilestoneID, &status, &confidence, true)
	if err != nil {
		t.Fatalf("recording pinned progress: %v", err)
	}
	if p.Status != domain.StatusDone || p.Confidence == nil || *p.Confidence != 5 {
		t.Errorf("pinned progress = %+v", p)
	}
	report, err := f.store.PublishedProgressForRoadmap(f.ctx, &enrollment.ID, pv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(report) != 3 {
		t.Fatalf("pinned progress report = %d rows, want 3", len(report))
	}

	// An Attempt against the pinned Quiz.
	pubQuiz, err := f.store.PublishedQuizForMilestone(f.ctx, pubMilestoneID)
	if err != nil {
		t.Fatalf("reading published quiz: %v", err)
	}
	marking, err := domain.Mark(pubQuiz.Questions, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := f.store.RecordPublishedAttempt(f.ctx, enrollment.ID, pubQuiz.ID, pubMilestoneID, marking)
	if err != nil {
		t.Fatalf("recording pinned attempt: %v", err)
	}
	fetched, err := f.store.GetPublishedAttempt(f.ctx, enrollment.ID, pubMilestoneID, rec.ID)
	if err != nil {
		t.Fatalf("reading pinned attempt back: %v", err)
	}
	if fetched.QuestionCount != rec.QuestionCount {
		t.Errorf("read-back attempt question_count = %d, want %d", fetched.QuestionCount, rec.QuestionCount)
	}

	// A stranger with no Enrollment at all cannot lock or fork.
	if _, _, err := f.store.LockOrFork(f.ctx, stranger.ID, roadmapID); err != store.ErrNotFound {
		t.Errorf("stranger LockOrFork = %v, want ErrNotFound", err)
	}

	// The owner locks their own Draft without forking.
	ownerLock, forked, err := f.store.LockOrFork(f.ctx, owner.ID, roadmapID)
	if err != nil {
		t.Fatalf("owner LockOrFork: %v", err)
	}
	if forked || ownerLock.ID != roadmapID {
		t.Errorf("owner LockOrFork forked=%v id=%s, want the same live Roadmap", forked, ownerLock.ID)
	}

	// The sharee, pinned but not owning, forks on the first attempted edit.
	fork, forked, err := f.store.LockOrFork(f.ctx, sharee.ID, roadmapID)
	if err != nil {
		t.Fatalf("sharee LockOrFork: %v", err)
	}
	if !forked {
		t.Fatal("a pinned non-owner's LockOrFork must fork")
	}
	if fork.ID == roadmapID {
		t.Fatal("the Fork must be a new Roadmap, not the original id")
	}
	if fork.OwnerID != sharee.ID {
		t.Errorf("fork owner = %s, want the sharee", fork.OwnerID)
	}
	if fork.ForkedFrom == nil || *fork.ForkedFrom != roadmapID {
		t.Errorf("fork.ForkedFrom = %v, want %s", fork.ForkedFrom, roadmapID)
	}
	forkMilestones, err := f.store.ListMilestones(f.ctx, fork.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(forkMilestones) != 3 {
		t.Fatalf("fork has %d Milestones, want 3", len(forkMilestones))
	}
	if !forkMilestones[0].HasQuiz {
		t.Error("the Fork should carry the Quiz its Milestone had")
	}

	// The sharee's pre-fork Enrollment and progress on the original are
	// untouched — nothing migrates.
	stillThere, found, err := f.store.FindEnrollment(f.ctx, sharee.ID, roadmapID)
	if err != nil || !found {
		t.Fatalf("sharee's original Enrollment vanished: found=%v err=%v", found, err)
	}
	if stillThere.ID != enrollment.ID {
		t.Error("forking must not replace the sharee's original Enrollment")
	}
	if n := f.count(t, `select count(*) from milestone_progress where enrollment_id = $1::uuid`, enrollment.ID); n != 1 {
		t.Errorf("sharee's pre-fork progress rows = %d, want 1 (unmigrated)", n)
	}

	// The original Roadmap's own content is untouched by the fork.
	origMilestones, err := f.store.ListMilestones(f.ctx, roadmapID)
	if err != nil {
		t.Fatal(err)
	}
	if len(origMilestones) != 3 {
		t.Errorf("original Roadmap now has %d Milestones, want 3", len(origMilestones))
	}
	if origMilestones[0].ID != milestoneID {
		t.Error("the original Roadmap's Milestone ids must not change")
	}
}
