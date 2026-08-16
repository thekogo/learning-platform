package service

import (
	"context"
	"fmt"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

const (
	ToolGetMilestoneHistory     = "get_milestone_history"
	ToolRestoreMilestoneVersion = "restore_milestone_version"
)

// defaultHistoryLimit is also the ring buffer's cap (see
// Store.PushMilestoneHistory) — a limit above this can never return more.
const defaultHistoryLimit = 10

// MilestoneHistorySnapshot is one past state of a Milestone's editable
// content, as get_milestone_history answers with.
type MilestoneHistorySnapshot struct {
	HistoryID  string          `json:"history_id"`
	Title      string          `json:"title"`
	Body       string          `json:"body"`
	References []ReferenceView `json:"references"`
	CapturedAt time.Time       `json:"captured_at"`
}

// GetMilestoneHistory reads a Milestone's past snapshots, newest first,
// capped at limit (defaulting to, and never exceeding, 10 — the ring
// buffer never holds more). Pinned (Published) content has no history
// table backing it, so a pinned caller gets an empty list rather than an
// error: a read should not fail just because there is nothing to show.
func (s *Service) GetMilestoneHistory(ctx context.Context, learnerID, roadmapID, milestoneID string, limit int) ([]MilestoneHistorySnapshot, error) {
	access, err := s.resolveAccess(ctx, learnerID, roadmapID)
	if err != nil {
		return nil, notFound(err, roadmapMissing(roadmapID))
	}
	if !access.owned {
		return []MilestoneHistorySnapshot{}, nil
	}
	if err := s.store.MilestoneBelongsTo(ctx, roadmapID, milestoneID); err != nil {
		return nil, notFound(err, milestoneMissing(milestoneID, roadmapID))
	}
	if limit <= 0 || limit > defaultHistoryLimit {
		limit = defaultHistoryLimit
	}
	entries, err := s.store.ListMilestoneHistory(ctx, milestoneID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]MilestoneHistorySnapshot, 0, len(entries))
	for _, e := range entries {
		out = append(out, MilestoneHistorySnapshot{
			HistoryID: e.ID, Title: e.Title, Body: e.Body,
			References: referenceViews(e.References), CapturedAt: e.CapturedAt,
		})
	}
	return out, nil
}

// RestoreMilestoneVersion overwrites a live Milestone's title/body/References
// from one of its own history snapshots, first snapshotting the current
// (about-to-be-overwritten) state — so a restore is itself undoable. Forks
// first if roadmapID is a shared Roadmap the Agent does not own — see
// UpdateMilestone's note on LockOrFork.
func (s *Service) RestoreMilestoneVersion(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID, historyID string, expectedRevision *int) (MilestoneWritten, error) {
	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolRestoreMilestoneVersion,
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

			snapshot, err := tx.GetMilestoneHistoryEntry(ctx, resolvedMilestoneID, historyID)
			if err != nil {
				if forked {
					// ForkRoadmap never seeds milestone_history: a freshly
					// copied Milestone genuinely has none yet, a different
					// situation from "that history id does not exist" and
					// worth its own message rather than a bare 404.
					return MilestoneWritten{}, apierr.NotFound(fmt.Sprintf(
						"This Roadmap was just forked; the Fork has no history yet, only the original does. There is nothing to restore to id %s.", historyID))
				}
				return MilestoneWritten{}, notFound(err, fmt.Sprintf("Milestone %s has no history entry %s.", resolvedMilestoneID, historyID))
			}

			if err := tx.PushMilestoneHistory(ctx, resolvedMilestoneID, current.Title, current.Body, current.References); err != nil {
				return MilestoneWritten{}, err
			}
			newRevision, mismatch, err := tx.RestoreMilestoneFrom(ctx, resolvedMilestoneID, snapshot.Title, snapshot.Body, expectedRevision)
			if err != nil {
				return MilestoneWritten{}, err
			}
			if mismatch {
				return MilestoneWritten{}, checkRevisionConflict("Milestone", resolvedMilestoneID, expectedRevision, current.Revision, forked)
			}
			refInputs := make([]domain.ReferenceInput, 0, len(snapshot.References))
			for _, r := range snapshot.References {
				refInputs = append(refInputs, domain.ReferenceInput{URL: r.URL, Title: r.Title})
			}
			if err := tx.ReplaceReferences(ctx, resolvedMilestoneID, refInputs); err != nil {
				return MilestoneWritten{}, err
			}

			count, err := tx.CountMilestones(ctx, id)
			if err != nil {
				return MilestoneWritten{}, err
			}
			return MilestoneWritten{
				RoadmapID: id, MilestoneID: resolvedMilestoneID, Ordinal: current.Ordinal, Title: snapshot.Title,
				ReferenceCount: len(refInputs), HasQuiz: current.HasQuiz, MilestoneCount: count, Forked: forked,
				Revision: newRevision,
			}, nil
		})
	if err != nil {
		return MilestoneWritten{}, err
	}
	out.Replayed = replayed
	return out, nil
}
