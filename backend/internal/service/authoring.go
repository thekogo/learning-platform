package service

import (
	"context"
	"fmt"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

// Tool names, used both as the MCP tool name and as validation_rejections.tool_name.
const (
	ToolListRoadmaps      = "list_roadmaps"
	ToolCreateRoadmap     = "create_roadmap"
	ToolUpdateRoadmap     = "update_roadmap"
	ToolAddMilestone      = "add_milestone"
	ToolUpdateMilestone   = "update_milestone"
	ToolDeleteMilestone   = "delete_milestone"
	ToolReorderMilestones = "reorder_milestones"
	ToolAttachQuiz        = "attach_quiz"
	ToolUpdateQuiz        = "update_quiz"
	ToolGetProgress       = "get_progress"
	ToolGetAttemptDetail  = "get_attempt_detail"
	ToolPublishRoadmap    = "publish_roadmap"
)

// ---------------------------------------------------------------- results

// RoadmapWritten is what every Roadmap-level write answers with.
type RoadmapWritten struct {
	RoadmapID      string   `json:"roadmap_id"`
	Title          string   `json:"title"`
	Goal           string   `json:"goal"`
	MilestoneCount int      `json:"milestone_count"`
	MilestoneIDs   []string `json:"milestone_ids,omitempty"`
	// Deduplicated is true when the content-based duplicate guard recognised
	// this call as a retry of a recent, identically titled write and returned
	// the existing Roadmap instead of creating a second one.
	Deduplicated bool `json:"deduplicated,omitempty"`
	// Forked is true when this call landed on a brand-new Fork rather than the
	// Roadmap the Agent named: it was pinned to a shared Roadmap it does not
	// own, and editing one of those always forks first. RoadmapID above is the
	// Fork's id — use it, not the one just sent, for every call after this one.
	Forked bool `json:"forked,omitempty"`
	// Replayed is true when a stored response was returned for a repeated
	// client_request_id. Set outside the transaction, so it is not stored.
	Replayed bool `json:"replayed,omitempty"`
}

// MilestoneWritten is what every Milestone-level write answers with.
type MilestoneWritten struct {
	RoadmapID      string `json:"roadmap_id"`
	MilestoneID    string `json:"milestone_id"`
	Ordinal        int    `json:"ordinal"`
	Title          string `json:"title"`
	ReferenceCount int    `json:"reference_count"`
	HasQuiz        bool   `json:"has_quiz"`
	MilestoneCount int    `json:"milestone_count"`
	Deduplicated   bool   `json:"deduplicated,omitempty"`
	// See RoadmapWritten.Forked — same meaning, same obligation on the caller.
	Forked   bool `json:"forked,omitempty"`
	Replayed bool `json:"replayed,omitempty"`
	// Revision is the Milestone's revision after this write — 0 for writes
	// that don't touch a single Milestone's content in a way ADR-0005 tracks
	// (add_milestone, delete_milestone, reorder_milestones). Chain a
	// following partial edit's expected_revision off this without a round
	// trip back through get_milestone.
	Revision int `json:"revision,omitempty"`
}

// MilestoneDeleted is what delete_milestone answers with.
type MilestoneDeleted struct {
	RoadmapID      string `json:"roadmap_id"`
	MilestoneID    string `json:"milestone_id"`
	MilestoneCount int    `json:"milestone_count"`
	Forked         bool   `json:"forked,omitempty"`
	Replayed       bool   `json:"replayed,omitempty"`
}

// MilestonesReordered is what reorder_milestones answers with.
type MilestonesReordered struct {
	RoadmapID    string   `json:"roadmap_id"`
	MilestoneIDs []string `json:"milestone_ids"`
	Forked       bool     `json:"forked,omitempty"`
	Replayed     bool     `json:"replayed,omitempty"`
}

// QuizWritten is what attach_quiz and update_quiz answer with. It carries no
// answer keys: a tool response is not a place to restate them.
type QuizWritten struct {
	RoadmapID     string `json:"roadmap_id"`
	MilestoneID   string `json:"milestone_id"`
	QuizID        string `json:"quiz_id"`
	QuestionCount int    `json:"question_count"`
	Forked        bool   `json:"forked,omitempty"`
	Replayed      bool   `json:"replayed,omitempty"`
	// Revision is the Quiz's revision after this write. attach_quiz and
	// update_quiz always report 1 — replacing a Quiz wholesale resets its
	// revision, see descUpdateQuiz. update_quiz_question reports the bumped
	// counter, independent of the owning Milestone's own revision.
	Revision int `json:"revision,omitempty"`
}

// PublishedVersionWritten is what publish_roadmap answers with.
type PublishedVersionWritten struct {
	RoadmapID          string    `json:"roadmap_id"`
	PublishedVersionID string    `json:"published_version_id"`
	Title              string    `json:"title"`
	Goal               string    `json:"goal"`
	MilestoneCount     int       `json:"milestone_count"`
	PublishedAt        time.Time `json:"published_at"`
	Replayed           bool      `json:"replayed,omitempty"`
}

// ---------------------------------------------------------------- create

// CreateRoadmap writes a whole Roadmap in one atomic call. Always fresh: there
// is nothing to fork, since the Agent holds no existing pin yet.
func (s *Service) CreateRoadmap(ctx context.Context, learnerID, clientRequestID string, in domain.RoadmapInput) (RoadmapWritten, error) {
	if r := domain.ValidateRoadmap(in); r != nil {
		return RoadmapWritten{}, s.reject(ctx, learnerID, ToolCreateRoadmap, r)
	}

	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolCreateRoadmap,
		func(ctx context.Context, tx *store.Store) (RoadmapWritten, error) {
			// Second net, for an Agent that retried without a
			// client_request_id: a Roadmap this owner titled the same way
			// moments ago is a retry, not a new plan.
			if existingID, found, err := tx.FindRecentRoadmapByTitle(ctx, learnerID, in.Title, s.duplicateWindow); err != nil {
				return RoadmapWritten{}, err
			} else if found {
				ids, err := tx.MilestoneIDsInOrder(ctx, existingID)
				if err != nil {
					return RoadmapWritten{}, err
				}
				return RoadmapWritten{
					RoadmapID: existingID, Title: in.Title, Goal: in.Goal,
					MilestoneCount: len(ids), MilestoneIDs: ids, Deduplicated: true,
				}, nil
			}

			roadmapID, err := tx.CreateRoadmap(ctx, learnerID, in)
			if err != nil {
				return RoadmapWritten{}, err
			}
			ids, err := tx.MilestoneIDsInOrder(ctx, roadmapID)
			if err != nil {
				return RoadmapWritten{}, err
			}
			return RoadmapWritten{
				RoadmapID: roadmapID, Title: in.Title, Goal: in.Goal,
				MilestoneCount: len(ids), MilestoneIDs: ids,
			}, nil
		})
	if err != nil {
		return RoadmapWritten{}, err
	}
	out.Replayed = replayed
	return out, nil
}

// UpdateRoadmap changes a Roadmap's title and goal. Nil leaves a field alone.
//
// If roadmapID is one the Agent does not own but the Learner is pinned to via
// sharing, this transparently creates a Fork and applies the change there
// instead — see LockOrFork and RoadmapWritten.Forked.
func (s *Service) UpdateRoadmap(ctx context.Context, learnerID, clientRequestID, roadmapID string, title, goal *string) (RoadmapWritten, error) {
	if title != nil && *title == "" {
		return RoadmapWritten{}, s.reject(ctx, learnerID, ToolUpdateRoadmap, &domain.Rejection{
			Rule:    domain.RuleRoadmapTitleRequired,
			Message: "A Roadmap needs a non-empty title. Omit `title` to leave it as it is.",
			Detail:  map[string]any{"roadmap_id": roadmapID},
		})
	}

	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolUpdateRoadmap,
		func(ctx context.Context, tx *store.Store) (RoadmapWritten, error) {
			roadmap, forked, err := tx.LockOrFork(ctx, learnerID, roadmapID)
			if err != nil {
				return RoadmapWritten{}, notFound(err, roadmapMissing(roadmapID))
			}
			id := roadmap.ID
			if err := tx.UpdateRoadmap(ctx, id, title, goal); err != nil {
				return RoadmapWritten{}, notFound(err, roadmapMissing(id))
			}
			count, err := tx.CountMilestones(ctx, id)
			if err != nil {
				return RoadmapWritten{}, err
			}
			result := RoadmapWritten{RoadmapID: id, Title: roadmap.Title, Goal: roadmap.Goal, MilestoneCount: count, Forked: forked}
			if title != nil {
				result.Title = *title
			}
			if goal != nil {
				result.Goal = *goal
			}
			return result, nil
		})
	if err != nil {
		return RoadmapWritten{}, err
	}
	out.Replayed = replayed
	return out, nil
}

// ---------------------------------------------------------------- milestones

// AddMilestone appends or inserts one Milestone. position is 1-based; nil
// appends. Forks first if roadmapID is a shared Roadmap the Agent does not
// own — see UpdateRoadmap's note on LockOrFork.
func (s *Service) AddMilestone(ctx context.Context, learnerID, clientRequestID, roadmapID string, position *int, in domain.MilestoneInput) (MilestoneWritten, error) {
	if r := domain.ValidateMilestone(positionOrZero(position), in); r != nil {
		return MilestoneWritten{}, s.reject(ctx, learnerID, ToolAddMilestone, r)
	}

	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolAddMilestone,
		func(ctx context.Context, tx *store.Store) (MilestoneWritten, error) {
			roadmap, forked, err := tx.LockOrFork(ctx, learnerID, roadmapID)
			if err != nil {
				return MilestoneWritten{}, notFound(err, roadmapMissing(roadmapID))
			}
			id := roadmap.ID
			if existingID, found, err := tx.FindRecentMilestoneByTitle(ctx, id, in.Title, s.duplicateWindow); err != nil {
				return MilestoneWritten{}, err
			} else if found {
				m, err := tx.GetMilestone(ctx, id, existingID)
				if err != nil {
					return MilestoneWritten{}, err
				}
				count, err := tx.CountMilestones(ctx, id)
				if err != nil {
					return MilestoneWritten{}, err
				}
				return MilestoneWritten{
					RoadmapID: id, MilestoneID: m.ID, Ordinal: m.Ordinal, Title: m.Title,
					ReferenceCount: m.ReferenceCount, HasQuiz: m.HasQuiz,
					MilestoneCount: count, Deduplicated: true, Forked: forked,
				}, nil
			}

			count, err := tx.CountMilestones(ctx, id)
			if err != nil {
				return MilestoneWritten{}, err
			}
			if r := domain.ValidateMilestoneCountWhileEditing(count + 1); r != nil {
				return MilestoneWritten{}, s.reject(ctx, learnerID, ToolAddMilestone, r)
			}

			var milestoneID string
			if position != nil {
				at := *position
				if at < 1 {
					at = 1
				}
				if at > count+1 {
					at = count + 1
				}
				milestoneID, err = tx.InsertMilestoneAt(ctx, id, at, in)
			} else {
				milestoneID, err = tx.AppendMilestone(ctx, id, in)
			}
			if err != nil {
				return MilestoneWritten{}, err
			}
			m, err := tx.GetMilestone(ctx, id, milestoneID)
			if err != nil {
				return MilestoneWritten{}, err
			}
			return MilestoneWritten{
				RoadmapID: id, MilestoneID: m.ID, Ordinal: m.Ordinal, Title: m.Title,
				ReferenceCount: m.ReferenceCount, HasQuiz: m.HasQuiz, MilestoneCount: count + 1, Forked: forked,
			}, nil
		})
	if err != nil {
		return MilestoneWritten{}, err
	}
	out.Replayed = replayed
	return out, nil
}

// UpdateMilestone revises one Milestone. Every argument is optional; a nil
// pointer leaves that part alone, so fixing a title does not cost 20 KB of
// resent body. Forks first if roadmapID is a shared Roadmap the Agent does
// not own — see UpdateRoadmap's note on LockOrFork. milestoneID must name a
// Milestone of the *original*: it is matched by position, since the Fork's
// Milestones are freshly minted rows with new ids copied from the same
// Published snapshot the Agent was just reading.
func (s *Service) UpdateMilestone(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID string, title, body *string, references []domain.ReferenceInput, referencesGiven bool, expectedRevision *int) (MilestoneWritten, error) {
	if title != nil && *title == "" {
		return MilestoneWritten{}, s.reject(ctx, learnerID, ToolUpdateMilestone, &domain.Rejection{
			Rule:    domain.RuleMilestoneTitleRequired,
			Message: "A Milestone needs a non-empty title. Omit `title` to leave it as it is.",
			Detail:  map[string]any{"milestone_id": milestoneID},
		})
	}
	if body != nil && len(*body) > domain.MaxMilestoneBodyBytes {
		return MilestoneWritten{}, s.reject(ctx, learnerID, ToolUpdateMilestone, &domain.Rejection{
			Rule: domain.RuleMilestoneBodySize,
			Message: fmt.Sprintf("The new `body` is %d bytes; the limit is %d bytes. Move the detail into a Reference, or split the Milestone in two.",
				len(*body), domain.MaxMilestoneBodyBytes),
			Detail: map[string]any{"milestone_id": milestoneID, "bytes": len(*body), "max_bytes": domain.MaxMilestoneBodyBytes},
		})
	}
	if referencesGiven {
		if r := domain.ValidateReferences("This Milestone", references); r != nil {
			r.Detail["milestone_id"] = milestoneID
			return MilestoneWritten{}, s.reject(ctx, learnerID, ToolUpdateMilestone, r)
		}
	}

	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolUpdateMilestone,
		func(ctx context.Context, tx *store.Store) (MilestoneWritten, error) {
			roadmap, forked, err := tx.LockOrFork(ctx, learnerID, roadmapID)
			if err != nil {
				return MilestoneWritten{}, notFound(err, roadmapMissing(roadmapID))
			}
			id := roadmap.ID
			resolvedMilestoneID := milestoneID
			if forked {
				// milestoneID names a Milestone of the original, pinned
				// Roadmap; the Fork's Milestones are new rows. Match by
				// ordinal — LockOrFork copies Milestones in the same order
				// the Agent was just reading them in.
				resolvedMilestoneID, err = tx.MilestoneIDAtSameOrdinal(ctx, milestoneID, id)
				if err != nil {
					return MilestoneWritten{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
				}
			}
			// One read serves both the history snapshot (the state as it was
			// just before this write) and, below, the parts of the response
			// that did not change — a second GetMilestone after the write is
			// not needed, and doubles as the membership check
			// MilestoneBelongsTo used to do alone.
			current, err := tx.GetMilestone(ctx, id, resolvedMilestoneID)
			if err != nil {
				return MilestoneWritten{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
			}
			if err := tx.PushMilestoneHistory(ctx, resolvedMilestoneID, current.Title, current.Body, current.References); err != nil {
				return MilestoneWritten{}, err
			}
			newRevision, mismatch, err := tx.UpdateMilestoneFields(ctx, resolvedMilestoneID, title, body, expectedRevision)
			if err != nil {
				return MilestoneWritten{}, err
			}
			if mismatch {
				return MilestoneWritten{}, checkRevisionConflict("Milestone", resolvedMilestoneID, expectedRevision, current.Revision, forked)
			}
			if referencesGiven {
				if err := tx.ReplaceReferences(ctx, resolvedMilestoneID, references); err != nil {
					return MilestoneWritten{}, err
				}
			}
			count, err := tx.CountMilestones(ctx, id)
			if err != nil {
				return MilestoneWritten{}, err
			}
			finalTitle := current.Title
			if title != nil {
				finalTitle = *title
			}
			refCount := current.ReferenceCount
			if referencesGiven {
				refCount = len(references)
			}
			return MilestoneWritten{
				RoadmapID: id, MilestoneID: resolvedMilestoneID, Ordinal: current.Ordinal, Title: finalTitle,
				ReferenceCount: refCount, HasQuiz: current.HasQuiz, MilestoneCount: count, Forked: forked,
				Revision: newRevision,
			}, nil
		})
	if err != nil {
		return MilestoneWritten{}, err
	}
	out.Replayed = replayed
	return out, nil
}

// DeleteMilestone removes one Milestone and closes the gap in the suggested
// order. Attempts at its Quiz survive. Forks first if roadmapID is a shared
// Roadmap the Agent does not own — see UpdateMilestone's note on matching a
// Milestone id across a Fork.
func (s *Service) DeleteMilestone(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID string) (MilestoneDeleted, error) {
	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolDeleteMilestone,
		func(ctx context.Context, tx *store.Store) (MilestoneDeleted, error) {
			roadmap, forked, err := tx.LockOrFork(ctx, learnerID, roadmapID)
			if err != nil {
				return MilestoneDeleted{}, notFound(err, roadmapMissing(roadmapID))
			}
			id := roadmap.ID
			resolvedMilestoneID := milestoneID
			if forked {
				resolvedMilestoneID, err = tx.MilestoneIDAtSameOrdinal(ctx, milestoneID, id)
				if err != nil {
					return MilestoneDeleted{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
				}
			}
			// Membership first, so that deleting a Milestone that is not part
			// of this Roadmap says so rather than complaining about a count.
			if err := tx.MilestoneBelongsTo(ctx, id, resolvedMilestoneID); err != nil {
				return MilestoneDeleted{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
			}
			count, err := tx.CountMilestones(ctx, id)
			if err != nil {
				return MilestoneDeleted{}, err
			}
			if r := domain.ValidateMilestoneCountWhileEditing(count - 1); r != nil {
				r.Detail["roadmap_id"] = id
				return MilestoneDeleted{}, s.reject(ctx, learnerID, ToolDeleteMilestone, r)
			}
			if err := tx.DeleteMilestone(ctx, id, resolvedMilestoneID); err != nil {
				return MilestoneDeleted{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
			}
			return MilestoneDeleted{RoadmapID: id, MilestoneID: resolvedMilestoneID, MilestoneCount: count - 1, Forked: forked}, nil
		})
	if err != nil {
		return MilestoneDeleted{}, err
	}
	out.Replayed = replayed
	return out, nil
}

// ReorderMilestones assigns new ordinals in a single transaction. Forks first
// if roadmapID is a shared Roadmap the Agent does not own; when it does,
// orderedIDs must still name the *original* Roadmap's Milestones — they are
// matched onto the Fork's by ordinal the same way UpdateMilestone does.
func (s *Service) ReorderMilestones(ctx context.Context, learnerID, clientRequestID, roadmapID string, orderedIDs []string) (MilestonesReordered, error) {
	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolReorderMilestones,
		func(ctx context.Context, tx *store.Store) (MilestonesReordered, error) {
			roadmap, forked, err := tx.LockOrFork(ctx, learnerID, roadmapID)
			if err != nil {
				return MilestonesReordered{}, notFound(err, roadmapMissing(roadmapID))
			}
			id := roadmap.ID

			resolvedIDs := orderedIDs
			if forked {
				resolvedIDs = make([]string, len(orderedIDs))
				for i, originalID := range orderedIDs {
					resolvedIDs[i], err = tx.MilestoneIDAtSameOrdinal(ctx, originalID, id)
					if err != nil {
						return MilestonesReordered{}, notFound(err, milestoneMissing(originalID, roadmapID))
					}
				}
			}

			existing, err := tx.MilestoneIDsInOrder(ctx, id)
			if err != nil {
				return MilestonesReordered{}, err
			}
			if r := domain.ValidateOrdinalSet(existing, resolvedIDs); r != nil {
				r.Detail["roadmap_id"] = id
				return MilestonesReordered{}, s.reject(ctx, learnerID, ToolReorderMilestones, r)
			}
			if err := tx.ReorderMilestones(ctx, id, resolvedIDs); err != nil {
				return MilestonesReordered{}, notFound(err, roadmapMissing(id))
			}
			return MilestonesReordered{RoadmapID: id, MilestoneIDs: resolvedIDs, Forked: forked}, nil
		})
	if err != nil {
		return MilestonesReordered{}, err
	}
	out.Replayed = replayed
	return out, nil
}

// ---------------------------------------------------------------- quizzes

// AttachQuiz gives a Milestone its first Quiz.
func (s *Service) AttachQuiz(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID string, in domain.QuizInput) (QuizWritten, error) {
	return s.writeQuiz(ctx, learnerID, clientRequestID, roadmapID, milestoneID, in, ToolAttachQuiz)
}

// UpdateQuiz replaces a Milestone's Quiz wholesale.
func (s *Service) UpdateQuiz(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID string, in domain.QuizInput) (QuizWritten, error) {
	return s.writeQuiz(ctx, learnerID, clientRequestID, roadmapID, milestoneID, in, ToolUpdateQuiz)
}

// writeQuiz backs both AttachQuiz and UpdateQuiz. Forks first if roadmapID is
// a shared Roadmap the Agent does not own — see UpdateMilestone's note on
// matching a Milestone id across a Fork.
func (s *Service) writeQuiz(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID string, in domain.QuizInput, tool string) (QuizWritten, error) {
	if r := domain.ValidateQuiz("This Milestone", in); r != nil {
		r.Detail["milestone_id"] = milestoneID
		return QuizWritten{}, s.reject(ctx, learnerID, tool, r)
	}

	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, tool,
		func(ctx context.Context, tx *store.Store) (QuizWritten, error) {
			roadmap, forked, err := tx.LockOrFork(ctx, learnerID, roadmapID)
			if err != nil {
				return QuizWritten{}, notFound(err, roadmapMissing(roadmapID))
			}
			id := roadmap.ID
			resolvedMilestoneID := milestoneID
			if forked {
				resolvedMilestoneID, err = tx.MilestoneIDAtSameOrdinal(ctx, milestoneID, id)
				if err != nil {
					return QuizWritten{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
				}
			}
			if err := tx.MilestoneBelongsTo(ctx, id, resolvedMilestoneID); err != nil {
				return QuizWritten{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
			}
			exists, err := tx.QuizExists(ctx, resolvedMilestoneID)
			if err != nil {
				return QuizWritten{}, err
			}
			switch {
			case tool == ToolAttachQuiz && exists:
				return QuizWritten{}, apierr.Conflict(fmt.Sprintf(
					"Milestone %s already owns a Quiz, and a Milestone owns at most one. Call update_quiz to replace it.", milestoneID))
			case tool == ToolUpdateQuiz && !exists:
				return QuizWritten{}, apierr.NotFound(fmt.Sprintf(
					"Milestone %s has no Quiz to update. Call attach_quiz to give it one.", milestoneID))
			}
			quizID, err := tx.ReplaceQuiz(ctx, resolvedMilestoneID, in)
			if err != nil {
				return QuizWritten{}, err
			}
			return QuizWritten{
				RoadmapID: id, MilestoneID: resolvedMilestoneID, QuizID: quizID,
				QuestionCount: len(in.Questions), Forked: forked, Revision: 1,
			}, nil
		})
	if err != nil {
		return QuizWritten{}, err
	}
	out.Replayed = replayed
	return out, nil
}

// ---------------------------------------------------------------- publishing

// PublishRoadmap freezes the owner's current Draft into a new Published
// Version. Owner only: unlike every other authoring tool this never forks —
// there is no sense in which sharing your own Fork's content "forks" it
// again, and a non-owner has nothing here to lock in the first place.
func (s *Service) PublishRoadmap(ctx context.Context, learnerID, clientRequestID, roadmapID string) (PublishedVersionWritten, error) {
	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolPublishRoadmap,
		func(ctx context.Context, tx *store.Store) (PublishedVersionWritten, error) {
			if _, err := tx.LockRoadmap(ctx, learnerID, roadmapID); err != nil {
				return PublishedVersionWritten{}, notFound(err, roadmapMissing(roadmapID))
			}
			pv, err := tx.PublishRoadmap(ctx, roadmapID)
			if err != nil {
				return PublishedVersionWritten{}, err
			}
			milestones, err := tx.ListPublishedMilestones(ctx, pv.ID)
			if err != nil {
				return PublishedVersionWritten{}, err
			}
			return PublishedVersionWritten{
				RoadmapID: pv.RoadmapID, PublishedVersionID: pv.ID, Title: pv.Title, Goal: pv.Goal,
				MilestoneCount: len(milestones), PublishedAt: pv.PublishedAt,
			}, nil
		})
	if err != nil {
		return PublishedVersionWritten{}, err
	}
	out.Replayed = replayed
	return out, nil
}

// ---------------------------------------------------------------- helpers

func positionOrZero(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func roadmapMissing(roadmapID string) string {
	return fmt.Sprintf("No Roadmap %s belongs to this Learner, and none they are enrolled in via sharing is either. Call list_roadmaps to see the Roadmaps you can edit; a deleted Roadmap is no longer editable.", roadmapID)
}

func milestoneMissing(milestoneID, roadmapID string) string {
	return fmt.Sprintf("Roadmap %s has no Milestone %s. Call get_progress or list_roadmaps for the current Milestone ids.", roadmapID, milestoneID)
}
