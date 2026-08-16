package service

import (
	"context"
	"errors"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

// GetSharedRoadmap reads the content of a Roadmap's latest Published Version
// — the page a share link opens to. Unlike GetRoadmap this works before the
// caller has enrolled, and works for the owner too, previewing what they
// published. 404 if the Roadmap has never been published.
func (s *Service) GetSharedRoadmap(ctx context.Context, learnerID, roadmapID string) (SharedRoadmapDetail, error) {
	pv, found, err := s.store.LatestPublishedVersion(ctx, roadmapID)
	if err != nil {
		return SharedRoadmapDetail{}, err
	}
	if !found {
		return SharedRoadmapDetail{}, apierr.NotFound(roadmapMissing(roadmapID))
	}

	owned := true
	if _, err := s.store.RoadmapOwnedBy(ctx, learnerID, roadmapID); err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			return SharedRoadmapDetail{}, err
		}
		owned = false
	}

	enrollment, foundEnrollment, err := s.store.FindEnrollment(ctx, learnerID, roadmapID)
	if err != nil {
		return SharedRoadmapDetail{}, err
	}
	var enrollmentID *string
	if foundEnrollment {
		enrollmentID = &enrollment.ID
	}

	milestones, err := s.store.ListPublishedMilestones(ctx, pv.ID)
	if err != nil {
		return SharedRoadmapDetail{}, err
	}
	progress, err := s.progressByPublishedMilestone(ctx, enrollmentID, pv.ID)
	if err != nil {
		return SharedRoadmapDetail{}, err
	}

	out := SharedRoadmapDetail{
		ID: roadmapID, Title: pv.Title, Goal: pv.Goal, PublishedAt: pv.PublishedAt,
		Owned:      owned,
		Milestones: publishedMilestoneListItems(milestones, progress),
	}
	if foundEnrollment {
		out.Enrollment = enrollmentView(enrollment)
	}
	return out, nil
}

// EnrollInShared pins a non-owner Learner to a Roadmap's current latest
// Published Version. Sticky: a Learner who already has an Enrollment — pinned
// earlier, or their own if they somehow already owned it — gets that same one
// back rather than moving the pin. 404 if the Roadmap has never been
// published; 409 if the caller owns it outright, since owning it makes
// "enrolling" meaningless — they already have the Draft.
func (s *Service) EnrollInShared(ctx context.Context, learnerID, roadmapID string) (EnrollmentView, error) {
	if _, err := s.store.RoadmapOwnedBy(ctx, learnerID, roadmapID); err == nil {
		return EnrollmentView{}, apierr.Conflict("You already own this Roadmap.")
	} else if !errors.Is(err, store.ErrNotFound) {
		return EnrollmentView{}, err
	}

	e, err := s.store.EnsurePinnedEnrollment(ctx, learnerID, roadmapID)
	if err != nil {
		return EnrollmentView{}, notFound(err, roadmapMissing(roadmapID))
	}
	return *enrollmentView(e), nil
}
