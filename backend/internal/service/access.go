package service

import (
	"context"
	"errors"

	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

// roadmapAccess is how a Learner may reach a Roadmap: as its owner, reading
// and writing the live Draft, or as someone pinned to a Published Version via
// sharing — read-only, and only ever written to through a Fork.
//
// enrollmentID is nil when the Learner has viewed a share link but never
// enrolled: every Milestone still reads back, just with no progress attached,
// exactly as an owner's freshly created Roadmap would.
type roadmapAccess struct {
	owned              bool
	roadmap            domain.Roadmap
	publishedVersionID string
	enrollmentID       *string
}

// resolveAccess is the chokepoint every read and write in this package that
// takes a roadmapID passes through, now that a Roadmap may belong to someone
// else. ErrNotFound covers every way a Learner may have no business with this
// id — it does not exist, it exists and is someone else's Draft they were
// never pinned to, or it was never published — because absent and forbidden
// must stay indistinguishable.
func (s *Service) resolveAccess(ctx context.Context, learnerID, roadmapID string) (roadmapAccess, error) {
	if r, err := s.store.RoadmapOwnedBy(ctx, learnerID, roadmapID); err == nil {
		return roadmapAccess{owned: true, roadmap: r}, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return roadmapAccess{}, err
	}

	if e, found, err := s.store.FindEnrollment(ctx, learnerID, roadmapID); err != nil {
		return roadmapAccess{}, err
	} else if found && e.PublishedVersionID != nil {
		id := e.ID
		return roadmapAccess{publishedVersionID: *e.PublishedVersionID, enrollmentID: &id}, nil
	}

	if pv, ok, err := s.store.LatestPublishedVersion(ctx, roadmapID); err != nil {
		return roadmapAccess{}, err
	} else if ok {
		return roadmapAccess{publishedVersionID: pv.ID}, nil
	}
	return roadmapAccess{}, store.ErrNotFound
}
