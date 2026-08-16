package service

import (
	"context"
	"fmt"

	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

const (
	ToolAppendToMilestone     = "append_to_milestone"
	ToolPatchMilestoneSection = "patch_milestone_section"
)

// writeBodyEdit backs both AppendToMilestone and PatchMilestoneSection: both
// read the current body, compute a new one with a pure domain function, check
// the 20 KB bound, snapshot the pre-write state to history, and write the
// result back with the same revision-check shape UpdateMilestone uses. Only
// how the new body is computed differs between the two tools.
func (s *Service) writeBodyEdit(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID string, expectedRevision *int, tool string,
	compute func(currentBody string) (string, *domain.Rejection)) (MilestoneWritten, error) {

	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, tool,
		func(ctx context.Context, tx *store.Store) (MilestoneWritten, error) {
			roadmap, forked, err := tx.LockOrFork(ctx, learnerID, roadmapID)
			if err != nil {
				return MilestoneWritten{}, notFound(err, roadmapMissing(roadmapID))
			}
			id := roadmap.ID
			resolvedMilestoneID := milestoneID
			if forked {
				resolvedMilestoneID, err = tx.MilestoneIDAtSameOrdinal(ctx, milestoneID, id)
				if err != nil {
					return MilestoneWritten{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
				}
			}
			current, err := tx.GetMilestone(ctx, id, resolvedMilestoneID)
			if err != nil {
				return MilestoneWritten{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
			}

			newBody, rej := compute(current.Body)
			if rej != nil {
				rej.Detail["milestone_id"] = resolvedMilestoneID
				return MilestoneWritten{}, s.reject(ctx, learnerID, tool, rej)
			}
			if len(newBody) > domain.MaxMilestoneBodyBytes {
				return MilestoneWritten{}, s.reject(ctx, learnerID, tool, &domain.Rejection{
					Rule: domain.RuleMilestoneBodySize,
					Message: fmt.Sprintf("The resulting body would be %d bytes; the limit is %d bytes. Shorten what you are adding, move detail into a Reference, or split the Milestone in two.",
						len(newBody), domain.MaxMilestoneBodyBytes),
					Detail: map[string]any{"milestone_id": resolvedMilestoneID, "bytes": len(newBody), "max_bytes": domain.MaxMilestoneBodyBytes},
				})
			}

			if err := tx.PushMilestoneHistory(ctx, resolvedMilestoneID, current.Title, current.Body, current.References); err != nil {
				return MilestoneWritten{}, err
			}
			newRevision, mismatch, err := tx.SetMilestoneBody(ctx, resolvedMilestoneID, newBody, expectedRevision)
			if err != nil {
				return MilestoneWritten{}, err
			}
			if mismatch {
				return MilestoneWritten{}, checkRevisionConflict("Milestone", resolvedMilestoneID, expectedRevision, current.Revision, forked)
			}
			count, err := tx.CountMilestones(ctx, id)
			if err != nil {
				return MilestoneWritten{}, err
			}
			return MilestoneWritten{
				RoadmapID: id, MilestoneID: resolvedMilestoneID, Ordinal: current.Ordinal, Title: current.Title,
				ReferenceCount: current.ReferenceCount, HasQuiz: current.HasQuiz, MilestoneCount: count, Forked: forked,
				Revision: newRevision,
			}, nil
		})
	if err != nil {
		return MilestoneWritten{}, err
	}
	out.Replayed = replayed
	return out, nil
}

// AppendToMilestone inserts content at the start, the end, or after an
// exactly-matched heading of a Milestone's body, without resending the whole
// thing. Forks first if roadmapID is a shared Roadmap the Agent does not own
// — see UpdateMilestone's note on LockOrFork.
func (s *Service) AppendToMilestone(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID, content, position, afterHeading string, expectedRevision *int) (MilestoneWritten, error) {
	return s.writeBodyEdit(ctx, learnerID, clientRequestID, roadmapID, milestoneID, expectedRevision, ToolAppendToMilestone,
		func(currentBody string) (string, *domain.Rejection) {
			return domain.AppendToBody(currentBody, content, position, afterHeading)
		})
}

// PatchMilestoneSection replaces, extends, or removes the section under one
// exactly-matched heading of a Milestone's body. Forks first if roadmapID is
// a shared Roadmap the Agent does not own — see UpdateMilestone's note on
// LockOrFork.
func (s *Service) PatchMilestoneSection(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID, heading, newContent, mode string, expectedRevision *int) (MilestoneWritten, error) {
	return s.writeBodyEdit(ctx, learnerID, clientRequestID, roadmapID, milestoneID, expectedRevision, ToolPatchMilestoneSection,
		func(currentBody string) (string, *domain.Rejection) {
			return domain.PatchSection(currentBody, heading, newContent, mode)
		})
}
