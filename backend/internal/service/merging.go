package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

const ToolMergeMilestones = "merge_milestones"

// MergeMilestones combines one or more source Milestones into a target: body
// per merge_strategy, References as a URL-deduped union, Quiz per
// quiz_strategy. It carries no expected_revision — unlike every other write
// in this file it touches several Milestone rows, not one, so there is no
// single revision to check against; this is a deliberate scope decision, not
// an oversight. Forks first if roadmapID is a shared Roadmap the Agent does
// not own — see UpdateMilestone's note on LockOrFork.
func (s *Service) MergeMilestones(ctx context.Context, learnerID, clientRequestID, roadmapID, targetMilestoneID string, sourceMilestoneIDs []string, mergeStrategy, quizStrategy string, deleteSources bool) (MilestoneWritten, error) {
	if mergeStrategy != "append" && mergeStrategy != "prepend" {
		return MilestoneWritten{}, s.reject(ctx, learnerID, ToolMergeMilestones, &domain.Rejection{
			Rule:    domain.RuleMergeStrategyInvalid,
			Message: fmt.Sprintf("merge_strategy is %q; it must be \"append\" or \"prepend\".", mergeStrategy),
			Detail:  map[string]any{"merge_strategy": mergeStrategy},
		})
	}
	switch quizStrategy {
	case "keep_target", "combine", "keep_none":
	default:
		return MilestoneWritten{}, s.reject(ctx, learnerID, ToolMergeMilestones, &domain.Rejection{
			Rule:    domain.RuleMergeStrategyInvalid,
			Message: fmt.Sprintf("quiz_strategy is %q; it must be \"keep_target\", \"combine\", or \"keep_none\".", quizStrategy),
			Detail:  map[string]any{"quiz_strategy": quizStrategy},
		})
	}
	if len(sourceMilestoneIDs) == 0 {
		return MilestoneWritten{}, s.reject(ctx, learnerID, ToolMergeMilestones, &domain.Rejection{
			Rule:    domain.RuleMergeSourceMismatch,
			Message: "source_milestone_ids is empty. Name at least one Milestone to merge into target_milestone_id.",
			Detail:  map[string]any{},
		})
	}
	for _, id := range sourceMilestoneIDs {
		if id == targetMilestoneID {
			return MilestoneWritten{}, s.reject(ctx, learnerID, ToolMergeMilestones, &domain.Rejection{
				Rule:    domain.RuleMergeSourceMismatch,
				Message: fmt.Sprintf("Milestone %s is both target_milestone_id and a source — a Milestone cannot merge into itself.", id),
				Detail:  map[string]any{"milestone_id": id},
			})
		}
	}

	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolMergeMilestones,
		func(ctx context.Context, tx *store.Store) (MilestoneWritten, error) {
			roadmap, forked, err := tx.LockOrFork(ctx, learnerID, roadmapID)
			if err != nil {
				return MilestoneWritten{}, notFound(err, roadmapMissing(roadmapID))
			}
			id := roadmap.ID

			resolvedTarget := targetMilestoneID
			resolvedSources := sourceMilestoneIDs
			if forked {
				resolvedTarget, err = tx.MilestoneIDAtSameOrdinal(ctx, targetMilestoneID, id)
				if err != nil {
					return MilestoneWritten{}, notFound(err, milestoneMissing(targetMilestoneID, roadmapID))
				}
				resolvedSources = make([]string, len(sourceMilestoneIDs))
				for i, sid := range sourceMilestoneIDs {
					resolvedSources[i], err = tx.MilestoneIDAtSameOrdinal(ctx, sid, id)
					if err != nil {
						return MilestoneWritten{}, notFound(err, milestoneMissing(sid, roadmapID))
					}
				}
			}

			// Every source has to belong to this Roadmap, with its own named
			// rejection — not a generic 404 — before anything is read or
			// changed.
			for i, sid := range resolvedSources {
				if err := tx.MilestoneBelongsTo(ctx, id, sid); err != nil {
					return MilestoneWritten{}, s.reject(ctx, learnerID, ToolMergeMilestones, &domain.Rejection{
						Rule: domain.RuleMergeSourceMismatch,
						Message: fmt.Sprintf("source_milestone_ids[%d] (%s) is not part of this Roadmap. merge_milestones only merges within one Roadmap.",
							i, sourceMilestoneIDs[i]),
						Detail: map[string]any{"source_milestone_id": sourceMilestoneIDs[i], "position": i},
					})
				}
			}

			target, err := tx.GetMilestone(ctx, id, resolvedTarget)
			if err != nil {
				return MilestoneWritten{}, notFound(err, milestoneMissing(targetMilestoneID, roadmapID))
			}
			sources := make([]domain.Milestone, len(resolvedSources))
			for i, sid := range resolvedSources {
				m, err := tx.GetMilestone(ctx, id, sid)
				if err != nil {
					return MilestoneWritten{}, notFound(err, milestoneMissing(sourceMilestoneIDs[i], roadmapID))
				}
				sources[i] = m
			}

			var bodyParts []string
			switch mergeStrategy {
			case "append":
				bodyParts = append(bodyParts, target.Body)
				for _, src := range sources {
					bodyParts = append(bodyParts, src.Body)
				}
			case "prepend":
				for _, src := range sources {
					bodyParts = append(bodyParts, src.Body)
				}
				bodyParts = append(bodyParts, target.Body)
			}
			mergedBody := joinBodies(bodyParts)
			if len(mergedBody) > domain.MaxMilestoneBodyBytes {
				return MilestoneWritten{}, s.reject(ctx, learnerID, ToolMergeMilestones, &domain.Rejection{
					Rule: domain.RuleMilestoneBodySize,
					Message: fmt.Sprintf("The merged body would be %d bytes; the limit is %d bytes. Merge fewer Milestones at once, or trim their bodies first.",
						len(mergedBody), domain.MaxMilestoneBodyBytes),
					Detail: map[string]any{"milestone_id": resolvedTarget, "bytes": len(mergedBody), "max_bytes": domain.MaxMilestoneBodyBytes},
				})
			}

			if err := tx.PushMilestoneHistory(ctx, resolvedTarget, target.Title, target.Body, target.References); err != nil {
				return MilestoneWritten{}, err
			}

			combinedRefs := combineReferences(target, sources)
			if err := tx.ReplaceReferences(ctx, resolvedTarget, combinedRefs); err != nil {
				return MilestoneWritten{}, err
			}

			finalHasQuiz := target.HasQuiz
			switch quizStrategy {
			case "keep_none":
				if target.HasQuiz {
					if err := tx.DeleteQuiz(ctx, resolvedTarget); err != nil {
						return MilestoneWritten{}, err
					}
				}
				finalHasQuiz = false
			case "combine":
				combined, hasAny, err := combineQuizzes(ctx, tx, target, sources)
				if err != nil {
					return MilestoneWritten{}, err
				}
				finalHasQuiz = hasAny
				if hasAny {
					if r := domain.ValidateQuiz("The merged Milestone", combined); r != nil {
						r.Detail["milestone_id"] = resolvedTarget
						return MilestoneWritten{}, s.reject(ctx, learnerID, ToolMergeMilestones, r)
					}
					if _, err := tx.ReplaceQuiz(ctx, resolvedTarget, combined); err != nil {
						return MilestoneWritten{}, err
					}
				}
			case "keep_target":
				// No Quiz write at all; finalHasQuiz already matches target.
			}

			// expectedRevision is always nil here — see the doc comment on
			// why merge_milestones has none — so SetMilestoneBody can never
			// report a mismatch and there is nothing to check.
			newRevision, _, err := tx.SetMilestoneBody(ctx, resolvedTarget, mergedBody, nil)
			if err != nil {
				return MilestoneWritten{}, err
			}

			if deleteSources {
				for i, sid := range resolvedSources {
					if err := tx.DeleteMilestone(ctx, id, sid); err != nil {
						return MilestoneWritten{}, notFound(err, milestoneMissing(sourceMilestoneIDs[i], roadmapID))
					}
				}
			}

			count, err := tx.CountMilestones(ctx, id)
			if err != nil {
				return MilestoneWritten{}, err
			}
			return MilestoneWritten{
				RoadmapID: id, MilestoneID: resolvedTarget, Ordinal: target.Ordinal, Title: target.Title,
				ReferenceCount: len(combinedRefs), HasQuiz: finalHasQuiz, MilestoneCount: count, Forked: forked,
				Revision: newRevision,
			}, nil
		})
	if err != nil {
		return MilestoneWritten{}, err
	}
	out.Replayed = replayed
	return out, nil
}

// joinBodies concatenates non-blank bodies with a blank line between them, in
// the order given — merge_milestones' append/prepend strategies differ only
// in what order they hand parts to this.
func joinBodies(parts []string) string {
	nonEmpty := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			nonEmpty = append(nonEmpty, p)
		}
	}
	return strings.Join(nonEmpty, "\n\n")
}

// combineReferences unions target's and every source's References, deduped
// by lower-cased URL, target first then sources in the order given — so a
// Reference already on the target is never listed twice.
func combineReferences(target domain.Milestone, sources []domain.Milestone) []domain.ReferenceInput {
	seen := make(map[string]bool)
	var out []domain.ReferenceInput
	add := func(refs []domain.Reference) {
		for _, r := range refs {
			key := strings.ToLower(r.URL)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, domain.ReferenceInput{URL: r.URL, Title: r.Title})
		}
	}
	add(target.References)
	for _, src := range sources {
		add(src.References)
	}
	return out
}

// combineQuizzes unions target's Quiz questions (if any) with every source's
// (if any), target first, renumbering happens implicitly since ReplaceQuiz
// assigns fresh ordinals from the slice order. hasAny is false only when
// neither target nor any source has a Quiz at all — the only shape
// quiz_strategy: combine could otherwise turn into an invalid empty Quiz.
func combineQuizzes(ctx context.Context, tx *store.Store, target domain.Milestone, sources []domain.Milestone) (domain.QuizInput, bool, error) {
	var combined domain.QuizInput
	if target.HasQuiz {
		q, err := tx.QuizForMilestone(ctx, target.ID)
		if err != nil {
			return domain.QuizInput{}, false, err
		}
		combined.Questions = append(combined.Questions, questionsToInput(q.Questions)...)
	}
	for _, src := range sources {
		if !src.HasQuiz {
			continue
		}
		q, err := tx.QuizForMilestone(ctx, src.ID)
		if err != nil {
			return domain.QuizInput{}, false, err
		}
		combined.Questions = append(combined.Questions, questionsToInput(q.Questions)...)
	}
	return combined, len(combined.Questions) > 0, nil
}

func questionsToInput(qs []domain.Question) []domain.QuestionInput {
	out := make([]domain.QuestionInput, 0, len(qs))
	for _, q := range qs {
		qi := domain.QuestionInput{
			QuestionType: q.QuestionType, Prompt: q.Prompt,
			AcceptedAnswers: q.AcceptedAnswers, Explanation: q.Explanation,
		}
		for _, c := range q.Choices {
			qi.Choices = append(qi.Choices, domain.ChoiceInput{Body: c.Body, IsCorrect: c.IsCorrect})
		}
		out = append(out, qi)
	}
	return out
}
