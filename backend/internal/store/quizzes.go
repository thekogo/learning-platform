package store

import (
	"context"
	"fmt"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// ReplaceQuiz swaps a Milestone's Quiz for a new one, wholesale.
//
// Deleting the old Quiz does not erase the history of Learners who already sat
// it: quiz_attempts.quiz_id is `on delete set null`, and each answer keeps a
// copy of the prompt it was written against.
func (s *Store) ReplaceQuiz(ctx context.Context, milestoneID string, in domain.QuizInput) (string, error) {
	if _, err := s.db.Exec(ctx, `delete from quizzes where milestone_id = $1::uuid`, milestoneID); err != nil {
		return "", fmt.Errorf("clearing quiz: %w", err)
	}

	var quizID string
	err := s.db.QueryRow(ctx,
		`insert into quizzes (milestone_id) values ($1::uuid) returning id::text`, milestoneID).Scan(&quizID)
	if err != nil {
		return "", fmt.Errorf("inserting quiz: %w", err)
	}

	const insertQuestion = `
insert into quiz_questions (quiz_id, ordinal, question_type, prompt, accepted_answers, explanation)
values ($1::uuid, $2, $3, $4, $5, $6) returning id::text`
	const insertChoice = `
insert into quiz_choices (question_id, ordinal, body, is_correct) values ($1::uuid, $2, $3, $4)`

	for i, q := range in.Questions {
		// The quiz_questions_answer_shape_check constraint requires
		// accepted_answers to be null for multiple_choice and non-empty for
		// short_answer, so the nil here is load-bearing.
		var accepted []string
		if q.QuestionType == domain.QuestionShortAnswer {
			accepted = q.AcceptedAnswers
		}
		var questionID string
		if err := s.db.QueryRow(ctx, insertQuestion,
			quizID, i+1, q.QuestionType, q.Prompt, accepted, q.Explanation).Scan(&questionID); err != nil {
			return "", fmt.Errorf("inserting quiz question: %w", err)
		}
		for j, c := range q.Choices {
			if _, err := s.db.Exec(ctx, insertChoice, questionID, j+1, c.Body, c.IsCorrect); err != nil {
				return "", fmt.Errorf("inserting quiz choice: %w", err)
			}
		}
	}
	return quizID, nil
}

// QuizForMilestone reads a Milestone's Quiz with its answer keys.
//
// The keys are here because marking happens server-side. Nothing that reaches
// a Learner may be built straight from this: see web.NewQuizView, which is the
// only projection allowed to face the browser.
func (s *Store) QuizForMilestone(ctx context.Context, milestoneID string) (domain.Quiz, error) {
	var quiz domain.Quiz
	err := s.db.QueryRow(ctx,
		`select id::text, milestone_id::text, revision from quizzes where milestone_id = $1::uuid`, milestoneID).
		Scan(&quiz.ID, &quiz.MilestoneID, &quiz.Revision)
	if noRows(err) {
		return domain.Quiz{}, ErrNotFound
	}
	if err != nil {
		return domain.Quiz{}, fmt.Errorf("reading quiz: %w", err)
	}

	const questionsQ = `
select id::text, ordinal, question_type, prompt, coalesce(accepted_answers, '{}'), explanation
  from quiz_questions where quiz_id = $1::uuid order by ordinal`

	rows, err := s.db.Query(ctx, questionsQ, quiz.ID)
	if err != nil {
		return domain.Quiz{}, fmt.Errorf("listing quiz questions: %w", err)
	}
	defer rows.Close()

	byID := map[string]int{}
	for rows.Next() {
		var q domain.Question
		if err := rows.Scan(&q.ID, &q.Ordinal, &q.QuestionType, &q.Prompt, &q.AcceptedAnswers, &q.Explanation); err != nil {
			return domain.Quiz{}, fmt.Errorf("scanning quiz question: %w", err)
		}
		byID[q.ID] = len(quiz.Questions)
		quiz.Questions = append(quiz.Questions, q)
	}
	if err := rows.Err(); err != nil {
		return domain.Quiz{}, err
	}
	if len(quiz.Questions) == 0 {
		return quiz, nil
	}

	const choicesQ = `
select c.question_id::text, c.id::text, c.ordinal, c.body, c.is_correct
  from quiz_choices c
  join quiz_questions q on q.id = c.question_id
 where q.quiz_id = $1::uuid
 order by q.ordinal, c.ordinal`

	crows, err := s.db.Query(ctx, choicesQ, quiz.ID)
	if err != nil {
		return domain.Quiz{}, fmt.Errorf("listing quiz choices: %w", err)
	}
	defer crows.Close()

	for crows.Next() {
		var questionID string
		var c domain.Choice
		if err := crows.Scan(&questionID, &c.ID, &c.Ordinal, &c.Body, &c.IsCorrect); err != nil {
			return domain.Quiz{}, fmt.Errorf("scanning quiz choice: %w", err)
		}
		if i, ok := byID[questionID]; ok {
			quiz.Questions[i].Choices = append(quiz.Questions[i].Choices, c)
		}
	}
	return quiz, crows.Err()
}

// QuizExists reports whether a Milestone already owns a Quiz.
func (s *Store) QuizExists(ctx context.Context, milestoneID string) (bool, error) {
	var exists bool
	err := s.db.QueryRow(ctx,
		`select exists (select 1 from quizzes where milestone_id = $1::uuid)`, milestoneID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("checking for a quiz: %w", err)
	}
	return exists, nil
}

// BumpQuizRevision atomically checks expected against the Quiz's current
// revision (skipped when expected is nil) and increments it by one —
// update_quiz_question's counterpart of UpdateMilestoneFields, independent of
// the owning Milestone's own revision (ADR-0005).
func (s *Store) BumpQuizRevision(ctx context.Context, quizID string, expected *int) (newRevision int, mismatch bool, err error) {
	const q = `
update quizzes set revision = revision + 1
 where id = $1::uuid and ($2::int is null or revision = $2)
 returning revision`

	err = s.db.QueryRow(ctx, q, quizID, expected).Scan(&newRevision)
	if noRows(err) {
		return 0, true, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("updating quiz revision: %w", err)
	}
	return newRevision, false, nil
}

// DeleteQuiz removes a Milestone's Quiz entirely — merge_milestones'
// quiz_strategy: keep_none reaches for this rather than ReplaceQuiz with an
// empty question list, since an empty Quiz would itself violate
// MinQuestionsPerQuiz. Attempts survive: quiz_attempts.quiz_id is `on delete
// set null`, exactly as it already is for attach_quiz/update_quiz.
func (s *Store) DeleteQuiz(ctx context.Context, milestoneID string) error {
	if _, err := s.db.Exec(ctx, `delete from quizzes where milestone_id = $1::uuid`, milestoneID); err != nil {
		return fmt.Errorf("deleting quiz: %w", err)
	}
	return nil
}
