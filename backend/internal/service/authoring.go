package service

import (
	"context"
	"fmt"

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
	Replayed       bool   `json:"replayed,omitempty"`
}

// MilestoneDeleted is what delete_milestone answers with.
type MilestoneDeleted struct {
	RoadmapID      string `json:"roadmap_id"`
	MilestoneID    string `json:"milestone_id"`
	MilestoneCount int    `json:"milestone_count"`
	Replayed       bool   `json:"replayed,omitempty"`
}

// MilestonesReordered is what reorder_milestones answers with.
type MilestonesReordered struct {
	RoadmapID    string   `json:"roadmap_id"`
	MilestoneIDs []string `json:"milestone_ids"`
	Replayed     bool     `json:"replayed,omitempty"`
}

// QuizWritten is what attach_quiz and update_quiz answer with. It carries no
// answer keys: a tool response is not a place to restate them.
type QuizWritten struct {
	RoadmapID     string `json:"roadmap_id"`
	MilestoneID   string `json:"milestone_id"`
	QuizID        string `json:"quiz_id"`
	QuestionCount int    `json:"question_count"`
	Replayed      bool   `json:"replayed,omitempty"`
}

// ---------------------------------------------------------------- create

// CreateRoadmap writes a whole Roadmap in one atomic call.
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
			roadmap, err := tx.LockRoadmap(ctx, learnerID, roadmapID)
			if err != nil {
				return RoadmapWritten{}, notFound(err, roadmapMissing(roadmapID))
			}
			if err := tx.UpdateRoadmap(ctx, roadmapID, title, goal); err != nil {
				return RoadmapWritten{}, notFound(err, roadmapMissing(roadmapID))
			}
			count, err := tx.CountMilestones(ctx, roadmapID)
			if err != nil {
				return RoadmapWritten{}, err
			}
			result := RoadmapWritten{RoadmapID: roadmapID, Title: roadmap.Title, Goal: roadmap.Goal, MilestoneCount: count}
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
// appends.
func (s *Service) AddMilestone(ctx context.Context, learnerID, clientRequestID, roadmapID string, position *int, in domain.MilestoneInput) (MilestoneWritten, error) {
	if r := domain.ValidateMilestone(positionOrZero(position), in); r != nil {
		return MilestoneWritten{}, s.reject(ctx, learnerID, ToolAddMilestone, r)
	}

	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolAddMilestone,
		func(ctx context.Context, tx *store.Store) (MilestoneWritten, error) {
			if _, err := tx.LockRoadmap(ctx, learnerID, roadmapID); err != nil {
				return MilestoneWritten{}, notFound(err, roadmapMissing(roadmapID))
			}
			if existingID, found, err := tx.FindRecentMilestoneByTitle(ctx, roadmapID, in.Title, s.duplicateWindow); err != nil {
				return MilestoneWritten{}, err
			} else if found {
				m, err := tx.GetMilestone(ctx, roadmapID, existingID)
				if err != nil {
					return MilestoneWritten{}, err
				}
				count, err := tx.CountMilestones(ctx, roadmapID)
				if err != nil {
					return MilestoneWritten{}, err
				}
				return MilestoneWritten{
					RoadmapID: roadmapID, MilestoneID: m.ID, Ordinal: m.Ordinal, Title: m.Title,
					ReferenceCount: m.ReferenceCount, HasQuiz: m.HasQuiz,
					MilestoneCount: count, Deduplicated: true,
				}, nil
			}

			count, err := tx.CountMilestones(ctx, roadmapID)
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
				milestoneID, err = tx.InsertMilestoneAt(ctx, roadmapID, at, in)
			} else {
				milestoneID, err = tx.AppendMilestone(ctx, roadmapID, in)
			}
			if err != nil {
				return MilestoneWritten{}, err
			}
			m, err := tx.GetMilestone(ctx, roadmapID, milestoneID)
			if err != nil {
				return MilestoneWritten{}, err
			}
			return MilestoneWritten{
				RoadmapID: roadmapID, MilestoneID: m.ID, Ordinal: m.Ordinal, Title: m.Title,
				ReferenceCount: m.ReferenceCount, HasQuiz: m.HasQuiz, MilestoneCount: count + 1,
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
// resent body.
func (s *Service) UpdateMilestone(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID string, title, body *string, references []domain.ReferenceInput, referencesGiven bool) (MilestoneWritten, error) {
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
			if _, err := tx.LockRoadmap(ctx, learnerID, roadmapID); err != nil {
				return MilestoneWritten{}, notFound(err, roadmapMissing(roadmapID))
			}
			if err := tx.MilestoneBelongsTo(ctx, roadmapID, milestoneID); err != nil {
				return MilestoneWritten{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
			}
			if err := tx.UpdateMilestoneFields(ctx, milestoneID, title, body); err != nil {
				return MilestoneWritten{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
			}
			if referencesGiven {
				if err := tx.ReplaceReferences(ctx, milestoneID, references); err != nil {
					return MilestoneWritten{}, err
				}
			}
			m, err := tx.GetMilestone(ctx, roadmapID, milestoneID)
			if err != nil {
				return MilestoneWritten{}, err
			}
			count, err := tx.CountMilestones(ctx, roadmapID)
			if err != nil {
				return MilestoneWritten{}, err
			}
			return MilestoneWritten{
				RoadmapID: roadmapID, MilestoneID: m.ID, Ordinal: m.Ordinal, Title: m.Title,
				ReferenceCount: m.ReferenceCount, HasQuiz: m.HasQuiz, MilestoneCount: count,
			}, nil
		})
	if err != nil {
		return MilestoneWritten{}, err
	}
	out.Replayed = replayed
	return out, nil
}

// DeleteMilestone removes one Milestone and closes the gap in the suggested
// order. Attempts at its Quiz survive.
func (s *Service) DeleteMilestone(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID string) (MilestoneDeleted, error) {
	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolDeleteMilestone,
		func(ctx context.Context, tx *store.Store) (MilestoneDeleted, error) {
			if _, err := tx.LockRoadmap(ctx, learnerID, roadmapID); err != nil {
				return MilestoneDeleted{}, notFound(err, roadmapMissing(roadmapID))
			}
			// Membership first, so that deleting a Milestone that is not part
			// of this Roadmap says so rather than complaining about a count.
			if err := tx.MilestoneBelongsTo(ctx, roadmapID, milestoneID); err != nil {
				return MilestoneDeleted{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
			}
			count, err := tx.CountMilestones(ctx, roadmapID)
			if err != nil {
				return MilestoneDeleted{}, err
			}
			if r := domain.ValidateMilestoneCountWhileEditing(count - 1); r != nil {
				r.Detail["roadmap_id"] = roadmapID
				return MilestoneDeleted{}, s.reject(ctx, learnerID, ToolDeleteMilestone, r)
			}
			if err := tx.DeleteMilestone(ctx, roadmapID, milestoneID); err != nil {
				return MilestoneDeleted{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
			}
			return MilestoneDeleted{RoadmapID: roadmapID, MilestoneID: milestoneID, MilestoneCount: count - 1}, nil
		})
	if err != nil {
		return MilestoneDeleted{}, err
	}
	out.Replayed = replayed
	return out, nil
}

// ReorderMilestones assigns new ordinals in a single transaction.
func (s *Service) ReorderMilestones(ctx context.Context, learnerID, clientRequestID, roadmapID string, orderedIDs []string) (MilestonesReordered, error) {
	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolReorderMilestones,
		func(ctx context.Context, tx *store.Store) (MilestonesReordered, error) {
			if _, err := tx.LockRoadmap(ctx, learnerID, roadmapID); err != nil {
				return MilestonesReordered{}, notFound(err, roadmapMissing(roadmapID))
			}
			existing, err := tx.MilestoneIDsInOrder(ctx, roadmapID)
			if err != nil {
				return MilestonesReordered{}, err
			}
			if r := domain.ValidateOrdinalSet(existing, orderedIDs); r != nil {
				r.Detail["roadmap_id"] = roadmapID
				return MilestonesReordered{}, s.reject(ctx, learnerID, ToolReorderMilestones, r)
			}
			if err := tx.ReorderMilestones(ctx, roadmapID, orderedIDs); err != nil {
				return MilestonesReordered{}, notFound(err, roadmapMissing(roadmapID))
			}
			return MilestonesReordered{RoadmapID: roadmapID, MilestoneIDs: orderedIDs}, nil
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

func (s *Service) writeQuiz(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID string, in domain.QuizInput, tool string) (QuizWritten, error) {
	if r := domain.ValidateQuiz("This Milestone", in); r != nil {
		r.Detail["milestone_id"] = milestoneID
		return QuizWritten{}, s.reject(ctx, learnerID, tool, r)
	}

	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, tool,
		func(ctx context.Context, tx *store.Store) (QuizWritten, error) {
			if _, err := tx.LockRoadmap(ctx, learnerID, roadmapID); err != nil {
				return QuizWritten{}, notFound(err, roadmapMissing(roadmapID))
			}
			if err := tx.MilestoneBelongsTo(ctx, roadmapID, milestoneID); err != nil {
				return QuizWritten{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
			}
			exists, err := tx.QuizExists(ctx, milestoneID)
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
			quizID, err := tx.ReplaceQuiz(ctx, milestoneID, in)
			if err != nil {
				return QuizWritten{}, err
			}
			return QuizWritten{
				RoadmapID: roadmapID, MilestoneID: milestoneID, QuizID: quizID,
				QuestionCount: len(in.Questions),
			}, nil
		})
	if err != nil {
		return QuizWritten{}, err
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
	return fmt.Sprintf("No Roadmap %s belongs to this Learner. Call list_roadmaps to see the Roadmaps you can edit; a deleted Roadmap is no longer editable.", roadmapID)
}

func milestoneMissing(milestoneID, roadmapID string) string {
	return fmt.Sprintf("Roadmap %s has no Milestone %s. Call get_progress or list_roadmaps for the current Milestone ids.", roadmapID, milestoneID)
}
