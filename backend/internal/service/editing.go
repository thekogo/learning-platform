package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// EditMilestone is Editor Mode's one write: the Learner replaces a
// Milestone's title, body, and references directly from the web UI, in
// place of their Agent (ADR-0006).
//
// Owner only, and deliberately so: UpdateMilestone's LockOrFork forks a
// Roadmap the caller does not own, which is exactly right for an Agent but
// wrong for a human clicking "Edit" on someone else's shared Roadmap — see
// ADR-0006. A non-owner (including a Learner merely pinned to this Roadmap
// via sharing, or one with no relationship to it at all) gets the same
// not-found a genuinely missing Milestone would, never a fork: resolveAccess
// is the chokepoint that keeps absent and forbidden indistinguishable.
//
// This reuses UpdateMilestone's write path exactly — same validation, same
// history snapshot, same revision bump and conflict check — with a fresh
// client_request_id each call: Editor Mode has no idempotency-replay need,
// unlike an Agent's tool calls.
func (s *Service) EditMilestone(ctx context.Context, learnerID, roadmapID, milestoneID, title, body string, references []domain.ReferenceInput, expectedRevision int) (MilestoneDetail, error) {
	access, err := s.resolveAccess(ctx, learnerID, roadmapID)
	if err != nil {
		return MilestoneDetail{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
	}
	if !access.owned {
		return MilestoneDetail{}, apierr.NotFound(milestoneMissing(milestoneID, roadmapID))
	}

	clientRequestID := uuid.New().String()
	rev := expectedRevision
	if _, err := s.UpdateMilestone(ctx, learnerID, clientRequestID, roadmapID, milestoneID,
		&title, &body, references, true, &rev); err != nil {
		return MilestoneDetail{}, err
	}

	return s.GetMilestone(ctx, learnerID, roadmapID, milestoneID)
}
