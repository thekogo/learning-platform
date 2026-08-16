package store

import (
	"context"
	"fmt"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// An AttemptAnswer is one stored answer of one Attempt.
//
// The prompt, the answer, and the key are text copies taken at submission
// time, so an Attempt still reads correctly after the Agent has rewritten the
// Quiz — which it will, since low marks are exactly what prompt a rewrite.
type AttemptAnswer struct {
	QuestionID     *string
	Ordinal        int
	QuestionPrompt string
	AnswerBody     string
	IsCorrect      bool
	CorrectAnswer  string
	Explanation    string
}

// An AttemptRecord is one stored Attempt.
type AttemptRecord struct {
	ID            string
	MilestoneID   *string
	CorrectCount  int
	QuestionCount int
	SubmittedAt   time.Time
	Answers       []AttemptAnswer
}

// RecordAttempt appends one marked Attempt.
//
// quiz_attempts and quiz_attempt_answers are append-only: nothing in this
// package updates them, and a retake writes a new row rather than replacing
// the last one.
func (s *Store) RecordAttempt(ctx context.Context, enrollmentID, quizID, milestoneID string, marking domain.Marking) (AttemptRecord, error) {
	const insertAttempt = `
insert into quiz_attempts (enrollment_id, quiz_id, milestone_id, correct_count, question_count)
values ($1::uuid, $2::uuid, $3::uuid, $4, $5)
returning id::text, submitted_at`

	rec := AttemptRecord{
		MilestoneID:   &milestoneID,
		CorrectCount:  marking.CorrectCount,
		QuestionCount: marking.QuestionCount,
	}
	err := s.db.QueryRow(ctx, insertAttempt,
		enrollmentID, quizID, milestoneID, marking.CorrectCount, marking.QuestionCount).
		Scan(&rec.ID, &rec.SubmittedAt)
	if err != nil {
		return AttemptRecord{}, fmt.Errorf("recording attempt: %w", err)
	}

	const insertAnswer = `
insert into quiz_attempt_answers
  (attempt_id, question_id, ordinal, question_prompt, answer_body, is_correct, correct_answer, explanation)
values ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8)`

	for _, a := range marking.Answers {
		questionID := a.QuestionID
		if _, err := s.db.Exec(ctx, insertAnswer,
			rec.ID, questionID, a.Ordinal, a.Prompt, a.Given, a.IsCorrect, a.CorrectAnswer, a.Explanation); err != nil {
			return AttemptRecord{}, fmt.Errorf("recording attempt answer: %w", err)
		}
		rec.Answers = append(rec.Answers, AttemptAnswer{
			QuestionID:     &questionID,
			Ordinal:        a.Ordinal,
			QuestionPrompt: a.Prompt,
			AnswerBody:     a.Given,
			IsCorrect:      a.IsCorrect,
			CorrectAnswer:  a.CorrectAnswer,
			Explanation:    a.Explanation,
		})
	}
	return rec, nil
}

// RecordPublishedAttempt is the pinned-side counterpart of RecordAttempt: it
// appends a marked Attempt against a Published Quiz and Milestone rather than
// a live one, because a pinned Enrollment's Attempt history has to survive
// the owner rewriting or deleting the Quiz it was sat against.
func (s *Store) RecordPublishedAttempt(ctx context.Context, enrollmentID, publishedQuizID, publishedMilestoneID string, marking domain.Marking) (AttemptRecord, error) {
	const insertAttempt = `
insert into quiz_attempts (enrollment_id, published_quiz_id, published_milestone_id, correct_count, question_count)
values ($1::uuid, $2::uuid, $3::uuid, $4, $5)
returning id::text, submitted_at`

	rec := AttemptRecord{
		MilestoneID:   &publishedMilestoneID,
		CorrectCount:  marking.CorrectCount,
		QuestionCount: marking.QuestionCount,
	}
	err := s.db.QueryRow(ctx, insertAttempt,
		enrollmentID, publishedQuizID, publishedMilestoneID, marking.CorrectCount, marking.QuestionCount).
		Scan(&rec.ID, &rec.SubmittedAt)
	if err != nil {
		return AttemptRecord{}, fmt.Errorf("recording published attempt: %w", err)
	}

	const insertAnswer = `
insert into quiz_attempt_answers
  (attempt_id, question_id, ordinal, question_prompt, answer_body, is_correct, correct_answer, explanation)
values ($1::uuid, null, $2, $3, $4, $5, $6, $7)`

	// question_id is left null, not set to the Published Question's id:
	// quiz_attempt_answers.question_id FKs to the live quiz_questions table,
	// which a Published Question was never a row of. The answer needs no FK to
	// read correctly regardless — question_prompt, answer_body, correct_answer
	// and explanation are already a full text snapshot taken at submission time.
	for _, a := range marking.Answers {
		if _, err := s.db.Exec(ctx, insertAnswer,
			rec.ID, a.Ordinal, a.Prompt, a.Given, a.IsCorrect, a.CorrectAnswer, a.Explanation); err != nil {
			return AttemptRecord{}, fmt.Errorf("recording published attempt answer: %w", err)
		}
		rec.Answers = append(rec.Answers, AttemptAnswer{
			Ordinal:        a.Ordinal,
			QuestionPrompt: a.Prompt,
			AnswerBody:     a.Given,
			IsCorrect:      a.IsCorrect,
			CorrectAnswer:  a.CorrectAnswer,
			Explanation:    a.Explanation,
		})
	}
	return rec, nil
}

// ListPublishedAttempts is the pinned-side counterpart of ListAttempts.
func (s *Store) ListPublishedAttempts(ctx context.Context, enrollmentID, publishedMilestoneID string, limit int) ([]AttemptRecord, error) {
	const q = `
select id::text, published_milestone_id::text, correct_count, question_count, submitted_at
  from quiz_attempts
 where enrollment_id = $1::uuid and published_milestone_id = $2::uuid
 order by submitted_at desc, id desc
 limit $3`

	rows, err := s.db.Query(ctx, q, enrollmentID, publishedMilestoneID, limit)
	if err != nil {
		return nil, fmt.Errorf("listing published attempts: %w", err)
	}
	defer rows.Close()

	var attempts []AttemptRecord
	for rows.Next() {
		var a AttemptRecord
		if err := rows.Scan(&a.ID, &a.MilestoneID, &a.CorrectCount, &a.QuestionCount, &a.SubmittedAt); err != nil {
			return nil, fmt.Errorf("scanning published attempt: %w", err)
		}
		attempts = append(attempts, a)
	}
	return attempts, rows.Err()
}

// ListPublishedAttemptsWithAnswers is the pinned-side counterpart of
// ListAttemptsWithAnswers.
func (s *Store) ListPublishedAttemptsWithAnswers(ctx context.Context, enrollmentID, publishedMilestoneID string, limit int) ([]AttemptRecord, error) {
	attempts, err := s.ListPublishedAttempts(ctx, enrollmentID, publishedMilestoneID, limit)
	if err != nil || len(attempts) == 0 {
		return attempts, err
	}
	return s.attachAnswers(ctx, attempts)
}

func (s *Store) attachAnswers(ctx context.Context, attempts []AttemptRecord) ([]AttemptRecord, error) {
	index := make(map[string]int, len(attempts))
	ids := make([]string, 0, len(attempts))
	for i, a := range attempts {
		index[a.ID] = i
		ids = append(ids, a.ID)
	}

	const q = `
select attempt_id::text, question_id::text, ordinal, question_prompt, answer_body,
       is_correct, correct_answer, explanation
  from quiz_attempt_answers
 where attempt_id = any($1::uuid[])
 order by attempt_id, ordinal`

	rows, err := s.db.Query(ctx, q, ids)
	if err != nil {
		return nil, fmt.Errorf("listing attempt answers: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var attemptID string
		var a AttemptAnswer
		if err := rows.Scan(&attemptID, &a.QuestionID, &a.Ordinal, &a.QuestionPrompt,
			&a.AnswerBody, &a.IsCorrect, &a.CorrectAnswer, &a.Explanation); err != nil {
			return nil, fmt.Errorf("scanning attempt answer: %w", err)
		}
		if i, ok := index[attemptID]; ok {
			attempts[i].Answers = append(attempts[i].Answers, a)
		}
	}
	return attempts, rows.Err()
}

// GetPublishedAttempt is the pinned-side counterpart of GetAttempt.
func (s *Store) GetPublishedAttempt(ctx context.Context, enrollmentID, publishedMilestoneID, attemptID string) (AttemptRecord, error) {
	const q = `
select id::text, published_milestone_id::text, correct_count, question_count, submitted_at
  from quiz_attempts
 where id = $1::uuid and enrollment_id = $2::uuid and published_milestone_id = $3::uuid`

	var rec AttemptRecord
	err := s.db.QueryRow(ctx, q, attemptID, enrollmentID, publishedMilestoneID).
		Scan(&rec.ID, &rec.MilestoneID, &rec.CorrectCount, &rec.QuestionCount, &rec.SubmittedAt)
	if noRows(err) {
		return AttemptRecord{}, ErrNotFound
	}
	if err != nil {
		return AttemptRecord{}, fmt.Errorf("reading published attempt: %w", err)
	}

	const answersQ = `
select question_id::text, ordinal, question_prompt, answer_body, is_correct, correct_answer, explanation
  from quiz_attempt_answers where attempt_id = $1::uuid order by ordinal`

	rows, err := s.db.Query(ctx, answersQ, attemptID)
	if err != nil {
		return AttemptRecord{}, fmt.Errorf("listing attempt answers: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var a AttemptAnswer
		if err := rows.Scan(&a.QuestionID, &a.Ordinal, &a.QuestionPrompt, &a.AnswerBody,
			&a.IsCorrect, &a.CorrectAnswer, &a.Explanation); err != nil {
			return AttemptRecord{}, fmt.Errorf("scanning attempt answer: %w", err)
		}
		rec.Answers = append(rec.Answers, a)
	}
	return rec, rows.Err()
}

const attemptColumns = `id::text, milestone_id::text, correct_count, question_count, submitted_at`

// ListAttempts returns the Learner's Attempts at one Milestone, newest first,
// without their per-question answers. The web list shows counts only; one
// Attempt's detail is a separate read.
func (s *Store) ListAttempts(ctx context.Context, enrollmentID, milestoneID string, limit int) ([]AttemptRecord, error) {
	const q = `
select ` + attemptColumns + `
  from quiz_attempts
 where enrollment_id = $1::uuid and milestone_id = $2::uuid
 order by submitted_at desc, id desc
 limit $3`

	rows, err := s.db.Query(ctx, q, enrollmentID, milestoneID, limit)
	if err != nil {
		return nil, fmt.Errorf("listing attempts: %w", err)
	}
	defer rows.Close()

	var attempts []AttemptRecord
	for rows.Next() {
		var a AttemptRecord
		if err := rows.Scan(&a.ID, &a.MilestoneID, &a.CorrectCount, &a.QuestionCount, &a.SubmittedAt); err != nil {
			return nil, fmt.Errorf("scanning attempt: %w", err)
		}
		attempts = append(attempts, a)
	}
	return attempts, rows.Err()
}

// ListAttemptsWithAnswers returns Attempts complete with their answers. It
// backs the Agent's get_attempt_detail, which is the only way to see which
// specific answers were wrong.
func (s *Store) ListAttemptsWithAnswers(ctx context.Context, enrollmentID, milestoneID string, limit int) ([]AttemptRecord, error) {
	attempts, err := s.ListAttempts(ctx, enrollmentID, milestoneID, limit)
	if err != nil || len(attempts) == 0 {
		return attempts, err
	}

	index := make(map[string]int, len(attempts))
	ids := make([]string, 0, len(attempts))
	for i, a := range attempts {
		index[a.ID] = i
		ids = append(ids, a.ID)
	}

	const q = `
select attempt_id::text, question_id::text, ordinal, question_prompt, answer_body,
       is_correct, correct_answer, explanation
  from quiz_attempt_answers
 where attempt_id = any($1::uuid[])
 order by attempt_id, ordinal`

	rows, err := s.db.Query(ctx, q, ids)
	if err != nil {
		return nil, fmt.Errorf("listing attempt answers: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var attemptID string
		var a AttemptAnswer
		if err := rows.Scan(&attemptID, &a.QuestionID, &a.Ordinal, &a.QuestionPrompt,
			&a.AnswerBody, &a.IsCorrect, &a.CorrectAnswer, &a.Explanation); err != nil {
			return nil, fmt.Errorf("scanning attempt answer: %w", err)
		}
		if i, ok := index[attemptID]; ok {
			attempts[i].Answers = append(attempts[i].Answers, a)
		}
	}
	return attempts, rows.Err()
}

// GetAttempt reads one Attempt of one Milestone, with its answers.
//
// The Enrollment scopes the lookup, so one Learner cannot read another's
// Attempt by guessing an id.
func (s *Store) GetAttempt(ctx context.Context, enrollmentID, milestoneID, attemptID string) (AttemptRecord, error) {
	const q = `
select ` + attemptColumns + `
  from quiz_attempts
 where id = $1::uuid and enrollment_id = $2::uuid and milestone_id = $3::uuid`

	var rec AttemptRecord
	err := s.db.QueryRow(ctx, q, attemptID, enrollmentID, milestoneID).
		Scan(&rec.ID, &rec.MilestoneID, &rec.CorrectCount, &rec.QuestionCount, &rec.SubmittedAt)
	if noRows(err) {
		return AttemptRecord{}, ErrNotFound
	}
	if err != nil {
		return AttemptRecord{}, fmt.Errorf("reading attempt: %w", err)
	}

	const answersQ = `
select question_id::text, ordinal, question_prompt, answer_body, is_correct, correct_answer, explanation
  from quiz_attempt_answers where attempt_id = $1::uuid order by ordinal`

	rows, err := s.db.Query(ctx, answersQ, attemptID)
	if err != nil {
		return AttemptRecord{}, fmt.Errorf("listing attempt answers: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var a AttemptAnswer
		if err := rows.Scan(&a.QuestionID, &a.Ordinal, &a.QuestionPrompt, &a.AnswerBody,
			&a.IsCorrect, &a.CorrectAnswer, &a.Explanation); err != nil {
			return AttemptRecord{}, fmt.Errorf("scanning attempt answer: %w", err)
		}
		rec.Answers = append(rec.Answers, a)
	}
	return rec, rows.Err()
}
