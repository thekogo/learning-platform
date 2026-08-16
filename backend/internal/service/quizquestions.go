package service

import (
	"context"
	"fmt"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

const ToolUpdateQuizQuestion = "update_quiz_question"

// UpdateQuizQuestion adds, replaces, or deletes one question of a
// Milestone's Quiz, bumping the Quiz's own revision — independent of the
// owning Milestone's (ADR-0005). questionID nil means add; questionID given
// with del false replaces that question in place; questionID given with del
// true removes it, refusing to drop the Quiz below MinQuestionsPerQuiz.
// Forks first if roadmapID is a shared Roadmap the Agent does not own — see
// UpdateMilestone's note on LockOrFork.
func (s *Service) UpdateQuizQuestion(ctx context.Context, learnerID, clientRequestID, roadmapID, milestoneID string, questionID *string, question *domain.QuestionInput, del bool, expectedQuizRevision *int) (QuizWritten, error) {
	switch {
	case del && questionID == nil:
		return QuizWritten{}, apierr.BadRequest("delete is true but question_id is omitted. Name the question to delete, from get_quiz.")
	case del && question != nil:
		return QuizWritten{}, apierr.BadRequest("delete is true and question is also given — delete or replace, not both.")
	case !del && question == nil:
		return QuizWritten{}, apierr.BadRequest("Send question to add or replace a question, or delete: true with question_id to remove one.")
	}
	if question != nil {
		if r := domain.ValidateQuestion("This question", 1, *question); r != nil {
			r.Detail["milestone_id"] = milestoneID
			return QuizWritten{}, s.reject(ctx, learnerID, ToolUpdateQuizQuestion, r)
		}
	}

	out, replayed, err := writeThrough(ctx, s, learnerID, clientRequestID, ToolUpdateQuizQuestion,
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
			quiz, err := tx.QuizForMilestone(ctx, resolvedMilestoneID)
			if err != nil {
				return QuizWritten{}, notFound(err, fmt.Sprintf(
					"Milestone %s has no Quiz to change a question of. Call attach_quiz to give it one.", milestoneID))
			}
			quizID := quiz.ID

			// Forking copies a Milestone's Quiz wholesale (ForkRoadmap calls
			// InsertMilestone -> ReplaceQuiz), which mints new question ids
			// with no bridge back to the original's the way
			// MilestoneIDAtSameOrdinal provides for Milestones. A
			// questionID named against the original therefore cannot be
			// resolved on the Fork — say so, rather than silently
			// mis-resolving or 404ing with no explanation.
			if forked && questionID != nil {
				return QuizWritten{}, apierr.Conflict(fmt.Sprintf(
					"This Roadmap was just forked, which copied its Quizzes fresh — question %s from the original no longer exists on the Fork. Call get_quiz again and retry against the Fork's own question ids.",
					*questionID))
			}

			bump := func() (int, error) {
				newRevision, mismatch, err := tx.BumpQuizRevision(ctx, quizID, expectedQuizRevision)
				if err != nil {
					return 0, err
				}
				if mismatch {
					return 0, checkRevisionConflict("Quiz", quizID, expectedQuizRevision, quiz.Revision, forked)
				}
				return newRevision, nil
			}
			respond := func(revision int) (QuizWritten, error) {
				count, err := tx.CountQuizQuestions(ctx, quizID)
				if err != nil {
					return QuizWritten{}, err
				}
				return QuizWritten{
					RoadmapID: id, MilestoneID: resolvedMilestoneID, QuizID: quizID,
					QuestionCount: count, Forked: forked, Revision: revision,
				}, nil
			}

			switch {
			case del:
				count, err := tx.CountQuizQuestions(ctx, quizID)
				if err != nil {
					return QuizWritten{}, err
				}
				if count-1 < domain.MinQuestionsPerQuiz {
					return QuizWritten{}, s.reject(ctx, learnerID, ToolUpdateQuizQuestion, &domain.Rejection{
						Rule: domain.RuleQuizQuestionCount,
						Message: fmt.Sprintf("Deleting this question would leave %d; a Quiz needs at least %d. Add a replacement first if you mean to swap it, not just remove it.",
							count-1, domain.MinQuestionsPerQuiz),
						Detail: map[string]any{"count": count - 1, "min": domain.MinQuestionsPerQuiz, "quiz_id": quizID},
					})
				}
				if err := tx.QuestionBelongsTo(ctx, quizID, *questionID); err != nil {
					return QuizWritten{}, notFound(err, fmt.Sprintf("Quiz %s has no question %s.", quizID, *questionID))
				}
				revision, err := bump()
				if err != nil {
					return QuizWritten{}, err
				}
				if err := tx.DeleteQuizQuestion(ctx, quizID, *questionID); err != nil {
					return QuizWritten{}, notFound(err, fmt.Sprintf("Quiz %s has no question %s.", quizID, *questionID))
				}
				return respond(revision)

			case questionID != nil:
				if err := tx.QuestionBelongsTo(ctx, quizID, *questionID); err != nil {
					return QuizWritten{}, notFound(err, fmt.Sprintf("Quiz %s has no question %s.", quizID, *questionID))
				}
				revision, err := bump()
				if err != nil {
					return QuizWritten{}, err
				}
				if err := tx.ReplaceQuizQuestion(ctx, quizID, *questionID, *question); err != nil {
					return QuizWritten{}, err
				}
				return respond(revision)

			default: // add
				revision, err := bump()
				if err != nil {
					return QuizWritten{}, err
				}
				if _, err := tx.AddQuizQuestion(ctx, quizID, *question); err != nil {
					return QuizWritten{}, err
				}
				return respond(revision)
			}
		})
	if err != nil {
		return QuizWritten{}, err
	}
	out.Replayed = replayed
	return out, nil
}
