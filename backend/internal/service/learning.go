package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

// Surface names for validation_rejections.tool_name when the rejection came
// from the website rather than from an Agent. The rejection log is about which
// rule was set wrong, and that question does not care which door the bad
// submission came through.
const surfaceSetProgress = "web:put_milestone_progress"

// ---------------------------------------------------------------- quiz views

// A QuizChoiceView is one option as the Learner sees it: no `is_correct`.
type QuizChoiceView struct {
	ID      string `json:"id"`
	Ordinal int    `json:"ordinal"`
	Body    string `json:"body"`
}

// A QuizQuestionView is one question as the Learner sees it.
//
// The struct has no field for `is_correct`, `accepted_answers` or
// `explanation`, so the answer key cannot leak by someone forgetting a
// `json:"-"` tag. Marking happens server-side; the key never needs to travel.
type QuizQuestionView struct {
	ID           string           `json:"id"`
	Ordinal      int              `json:"ordinal"`
	QuestionType string           `json:"question_type"`
	Prompt       string           `json:"prompt"`
	Choices      []QuizChoiceView `json:"choices,omitempty"`
}

// A QuizView is a Quiz as delivered to the Learner, before marking.
type QuizView struct {
	QuizID         string             `json:"quiz_id"`
	MilestoneID    string             `json:"milestone_id"`
	MilestoneTitle string             `json:"milestone_title"`
	Questions      []QuizQuestionView `json:"questions"`
}

// NewQuizView projects a stored Quiz onto what the Learner may see. It is the
// only permitted path from domain.Quiz to a response body.
func NewQuizView(q domain.Quiz, milestoneTitle string) QuizView {
	view := QuizView{
		QuizID: q.ID, MilestoneID: q.MilestoneID, MilestoneTitle: milestoneTitle,
		Questions: []QuizQuestionView{},
	}
	for _, question := range q.Questions {
		qv := QuizQuestionView{
			ID: question.ID, Ordinal: question.Ordinal,
			QuestionType: question.QuestionType, Prompt: question.Prompt,
		}
		for _, c := range question.Choices {
			qv.Choices = append(qv.Choices, QuizChoiceView{ID: c.ID, Ordinal: c.Ordinal, Body: c.Body})
		}
		view.Questions = append(view.Questions, qv)
	}
	return view
}

// A MarkedAnswerView is one marked answer. This is the only response that
// carries the key, and it is only ever produced after the Learner has
// committed to an answer. `correct_answer` is text: for multiple choice it is
// the correct option's body, never its id.
type MarkedAnswerView struct {
	// Null once the Agent has rewritten that Quiz, which a low mark is exactly
	// what provokes — the expected case, not an error. Flattening it to "" would
	// hand every answer in a rewritten Attempt the same value, which is worse
	// than absent for anything keying off it.
	QuestionID    *string `json:"question_id"`
	Ordinal       int     `json:"ordinal"`
	IsCorrect     bool    `json:"is_correct"`
	Given         string  `json:"given"`
	CorrectAnswer string  `json:"correct_answer"`
	Explanation   string  `json:"explanation"`
}

// A MarkedAttempt is a marked Attempt, whether just submitted or read back.
type MarkedAttempt struct {
	AttemptID     string             `json:"attempt_id"`
	CorrectCount  int                `json:"correct_count"`
	QuestionCount int                `json:"question_count"`
	SubmittedAt   time.Time          `json:"submitted_at"`
	Answers       []MarkedAnswerView `json:"answers"`
}

// GetQuiz reads a Milestone's Quiz for the Learner to sit — owned, or pinned
// via sharing.
func (s *Service) GetQuiz(ctx context.Context, learnerID, roadmapID, milestoneID string) (QuizView, error) {
	ma, err := s.milestoneAccessFor(ctx, learnerID, roadmapID, milestoneID)
	if err != nil {
		return QuizView{}, err
	}
	quiz, err := s.quizForAccess(ctx, ma.access, milestoneID)
	if err != nil {
		return QuizView{}, notFound(err, fmt.Sprintf("Milestone %s has no Quiz.", milestoneID))
	}
	return NewQuizView(quiz, ma.title), nil
}

func (s *Service) quizForAccess(ctx context.Context, access roadmapAccess, milestoneID string) (domain.Quiz, error) {
	if access.owned {
		return s.store.QuizForMilestone(ctx, milestoneID)
	}
	return s.store.PublishedQuizForMilestone(ctx, milestoneID)
}

// SubmitAttempt marks a submission and appends the Attempt.
//
// Marking is server-side and immediate. The Attempt is appended, never
// updated: retakes are unlimited and every one is kept, because the history of
// what was got wrong is the point of the platform. Works the same whether the
// Roadmap is owned or pinned via sharing — only which tables it lands in
// differs, and that is decided once, here.
func (s *Service) SubmitAttempt(ctx context.Context, learnerID, roadmapID, milestoneID string, answers []domain.SubmittedAnswer) (MarkedAttempt, error) {
	ma, err := s.milestoneAccessFor(ctx, learnerID, roadmapID, milestoneID)
	if err != nil {
		return MarkedAttempt{}, err
	}
	quiz, err := s.quizForAccess(ctx, ma.access, milestoneID)
	if err != nil {
		return MarkedAttempt{}, notFound(err, fmt.Sprintf("Milestone %s has no Quiz to attempt.", milestoneID))
	}
	if len(quiz.Questions) == 0 {
		return MarkedAttempt{}, apierr.Conflict(fmt.Sprintf("The Quiz on Milestone %s has no questions.", milestoneID))
	}

	marking, err := domain.Mark(quiz.Questions, answers)
	if err != nil {
		var unanswerable *domain.ErrUnanswerable
		if errors.As(err, &unanswerable) {
			return MarkedAttempt{}, apierr.BadRequest("This submission could not be marked: " + unanswerable.Reason)
		}
		return MarkedAttempt{}, err
	}

	var rec store.AttemptRecord
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		if ma.access.owned {
			enrollmentID, err := tx.EnsureEnrollment(ctx, learnerID, roadmapID)
			if err != nil {
				return err
			}
			rec, err = tx.RecordAttempt(ctx, enrollmentID, quiz.ID, milestoneID, marking)
			return err
		}
		enrollment, err := tx.EnsurePinnedEnrollment(ctx, learnerID, roadmapID)
		if err != nil {
			return err
		}
		rec, err = tx.RecordPublishedAttempt(ctx, enrollment.ID, quiz.ID, milestoneID, marking)
		return err
	})
	if err != nil {
		return MarkedAttempt{}, err
	}

	out := MarkedAttempt{
		AttemptID: rec.ID, CorrectCount: marking.CorrectCount,
		QuestionCount: marking.QuestionCount, SubmittedAt: rec.SubmittedAt,
		Answers: make([]MarkedAnswerView, 0, len(marking.Answers)),
	}
	for _, a := range marking.Answers {
		// A freshly marked answer always knows its question: the Quiz was read
		// moments ago to mark it.
		questionID := a.QuestionID
		out.Answers = append(out.Answers, MarkedAnswerView{
			QuestionID: &questionID, Ordinal: a.Ordinal, IsCorrect: a.IsCorrect,
			Given: a.Given, CorrectAnswer: a.CorrectAnswer, Explanation: a.Explanation,
		})
	}
	return out, nil
}

// GetAttempt reads one past Attempt in the same shape a fresh submission
// returns, so that a Learner can review an Attempt long after sitting it —
// owned, or pinned via sharing.
//
// The key comes from the Attempt's own snapshot rather than from the current
// Quiz: the Agent may well have rewritten it since, which is exactly what a
// low mark provokes.
func (s *Service) GetAttempt(ctx context.Context, learnerID, roadmapID, milestoneID, attemptID string) (MarkedAttempt, error) {
	ma, err := s.milestoneAccessFor(ctx, learnerID, roadmapID, milestoneID)
	if err != nil {
		return MarkedAttempt{}, err
	}

	var rec store.AttemptRecord
	if ma.access.owned {
		enrollment, found, err := s.store.FindEnrollment(ctx, learnerID, roadmapID)
		if err != nil {
			return MarkedAttempt{}, err
		}
		if !found {
			return MarkedAttempt{}, apierr.NotFound(attemptMissing(attemptID))
		}
		rec, err = s.store.GetAttempt(ctx, enrollment.ID, milestoneID, attemptID)
		if err != nil {
			return MarkedAttempt{}, notFound(err, attemptMissing(attemptID))
		}
	} else {
		if ma.access.enrollmentID == nil {
			return MarkedAttempt{}, apierr.NotFound(attemptMissing(attemptID))
		}
		rec, err = s.store.GetPublishedAttempt(ctx, *ma.access.enrollmentID, milestoneID, attemptID)
		if err != nil {
			return MarkedAttempt{}, notFound(err, attemptMissing(attemptID))
		}
	}

	out := MarkedAttempt{
		AttemptID: rec.ID, CorrectCount: rec.CorrectCount,
		QuestionCount: rec.QuestionCount, SubmittedAt: rec.SubmittedAt,
		Answers: make([]MarkedAnswerView, 0, len(rec.Answers)),
	}
	for _, a := range rec.Answers {
		// question_id goes null when the Quiz is rewritten; the answer itself
		// survives, so the field empties rather than the row disappearing. It
		// travels as null, so a reader can tell "rewritten" from "id unknown".
		out.Answers = append(out.Answers, MarkedAnswerView{
			QuestionID: a.QuestionID, Ordinal: a.Ordinal, IsCorrect: a.IsCorrect,
			Given: a.AnswerBody, CorrectAnswer: a.CorrectAnswer, Explanation: a.Explanation,
		})
	}
	return out, nil
}

func attemptMissing(attemptID string) string {
	return fmt.Sprintf("No Attempt %s on this Milestone belongs to this Learner.", attemptID)
}

// ---------------------------------------------------------------- progress

// SetMilestoneProgress records completion and Confidence for one Milestone —
// owned, or pinned via sharing.
//
// Confidence is the Learner's own rating and is never inferred, so it is only
// written when one was actually sent. Sending it as null clears it, which is a
// different act from leaving it out.
func (s *Service) SetMilestoneProgress(ctx context.Context, learnerID, roadmapID, milestoneID string, status *string, confidence *int, confidenceGiven bool) (MilestoneProgressView, error) {
	if status == nil && !confidenceGiven {
		return MilestoneProgressView{}, apierr.BadRequest("Send at least one of `status` and `confidence`.")
	}
	if status != nil {
		if r := domain.ValidateStatus(*status); r != nil {
			return MilestoneProgressView{}, s.reject(ctx, learnerID, surfaceSetProgress, r)
		}
	}
	if confidenceGiven {
		if r := domain.ValidateConfidence(confidence); r != nil {
			return MilestoneProgressView{}, s.reject(ctx, learnerID, surfaceSetProgress, r)
		}
	}
	ma, err := s.milestoneAccessFor(ctx, learnerID, roadmapID, milestoneID)
	if err != nil {
		return MilestoneProgressView{}, err
	}

	var p domain.MilestoneProgress
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		if ma.access.owned {
			enrollmentID, err := tx.EnsureEnrollment(ctx, learnerID, roadmapID)
			if err != nil {
				return err
			}
			p, err = tx.SetMilestoneProgress(ctx, enrollmentID, milestoneID, status, confidence, confidenceGiven)
			return err
		}
		enrollment, err := tx.EnsurePinnedEnrollment(ctx, learnerID, roadmapID)
		if err != nil {
			return err
		}
		p, err = tx.SetPublishedMilestoneProgress(ctx, enrollment.ID, milestoneID, status, confidence, confidenceGiven)
		return err
	})
	if err != nil {
		return MilestoneProgressView{}, err
	}
	return progressView(p), nil
}

// ResetEnrollment clears the Learner's progress on a Roadmap — owned, or
// pinned via sharing. Attempts survive: they are kept forever and are never
// erased by a reset.
func (s *Service) ResetEnrollment(ctx context.Context, learnerID, roadmapID string) (EnrollmentView, error) {
	access, err := s.resolveAccess(ctx, learnerID, roadmapID)
	if err != nil {
		return EnrollmentView{}, notFound(err, roadmapMissing(roadmapID))
	}

	var out EnrollmentView
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		var enrollmentID string
		if access.owned {
			id, err := tx.EnsureEnrollment(ctx, learnerID, roadmapID)
			if err != nil {
				return err
			}
			enrollmentID = id
		} else {
			e, err := tx.EnsurePinnedEnrollment(ctx, learnerID, roadmapID)
			if err != nil {
				return err
			}
			enrollmentID = e.ID
		}
		e, err := tx.ResetEnrollment(ctx, enrollmentID)
		if err != nil {
			return err
		}
		out = *enrollmentView(e)
		return nil
	})
	return out, err
}
