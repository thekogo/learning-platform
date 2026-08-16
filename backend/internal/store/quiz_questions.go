package store

import (
	"context"
	"fmt"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// insertChoices writes one question's multiple_choice options — the
// per-question half of ReplaceQuiz's insert loop, factored out so
// AddQuizQuestion and ReplaceQuizQuestion can reuse it for one question at a
// time instead of duplicating the SQL.
func (s *Store) insertChoices(ctx context.Context, questionID string, choices []domain.ChoiceInput) error {
	const insertChoice = `
insert into quiz_choices (question_id, ordinal, body, is_correct) values ($1::uuid, $2, $3, $4)`
	for j, c := range choices {
		if _, err := s.db.Exec(ctx, insertChoice, questionID, j+1, c.Body, c.IsCorrect); err != nil {
			return fmt.Errorf("inserting quiz choice: %w", err)
		}
	}
	return nil
}

// AddQuizQuestion appends one question, with its choices if any, at the end
// of a Quiz's ordinal order.
func (s *Store) AddQuizQuestion(ctx context.Context, quizID string, q domain.QuestionInput) (string, error) {
	var nextOrdinal int
	err := s.db.QueryRow(ctx,
		`select coalesce(max(ordinal), 0) + 1 from quiz_questions where quiz_id = $1::uuid`, quizID).Scan(&nextOrdinal)
	if err != nil {
		return "", fmt.Errorf("finding next question ordinal: %w", err)
	}

	// The quiz_questions_answer_shape_check constraint requires
	// accepted_answers to be null for multiple_choice and non-empty for
	// short_answer — see ReplaceQuiz, whose insert this mirrors for one
	// question instead of a loop.
	var accepted []string
	if q.QuestionType == domain.QuestionShortAnswer {
		accepted = q.AcceptedAnswers
	}
	const insertQuestion = `
insert into quiz_questions (quiz_id, ordinal, question_type, prompt, accepted_answers, explanation)
values ($1::uuid, $2, $3, $4, $5, $6) returning id::text`
	var questionID string
	if err := s.db.QueryRow(ctx, insertQuestion,
		quizID, nextOrdinal, q.QuestionType, q.Prompt, accepted, q.Explanation).Scan(&questionID); err != nil {
		return "", fmt.Errorf("inserting quiz question: %w", err)
	}
	if err := s.insertChoices(ctx, questionID, q.Choices); err != nil {
		return "", err
	}
	return questionID, nil
}

// ReplaceQuizQuestion overwrites one question's content in place — same
// ordinal, new prompt/type/choices/accepted_answers/explanation.
func (s *Store) ReplaceQuizQuestion(ctx context.Context, quizID, questionID string, q domain.QuestionInput) error {
	var accepted []string
	if q.QuestionType == domain.QuestionShortAnswer {
		accepted = q.AcceptedAnswers
	}
	const update = `
update quiz_questions
   set question_type = $3, prompt = $4, accepted_answers = $5, explanation = $6, updated_at = now()
 where id = $1::uuid and quiz_id = $2::uuid`
	tag, err := s.db.Exec(ctx, update, questionID, quizID, q.QuestionType, q.Prompt, accepted, q.Explanation)
	if err != nil {
		return fmt.Errorf("updating quiz question: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := s.db.Exec(ctx, `delete from quiz_choices where question_id = $1::uuid`, questionID); err != nil {
		return fmt.Errorf("clearing quiz choices: %w", err)
	}
	return s.insertChoices(ctx, questionID, q.Choices)
}

// DeleteQuizQuestion removes one question and renumbers the rest contiguous
// — the quiz_questions counterpart of Store.DeleteMilestone's renumber.
func (s *Store) DeleteQuizQuestion(ctx context.Context, quizID, questionID string) error {
	tag, err := s.db.Exec(ctx,
		`delete from quiz_questions where id = $1::uuid and quiz_id = $2::uuid`, questionID, quizID)
	if err != nil {
		return fmt.Errorf("deleting quiz question: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return s.renumberQuestions(ctx, quizID)
}

func (s *Store) renumberQuestions(ctx context.Context, quizID string) error {
	const q = `
update quiz_questions qq
   set ordinal = ranked.position
  from (select id, row_number() over (order by ordinal) as position
          from quiz_questions where quiz_id = $1::uuid) ranked
 where qq.id = ranked.id and qq.ordinal <> ranked.position`
	if _, err := s.db.Exec(ctx, q, quizID); err != nil {
		return fmt.Errorf("renumbering quiz questions: %w", err)
	}
	return nil
}

// QuestionBelongsTo reports whether a question is part of a Quiz — the
// quiz-question counterpart of MilestoneBelongsTo.
func (s *Store) QuestionBelongsTo(ctx context.Context, quizID, questionID string) error {
	var one int
	err := s.db.QueryRow(ctx,
		`select 1 from quiz_questions where id = $1::uuid and quiz_id = $2::uuid`, questionID, quizID).Scan(&one)
	if noRows(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("checking quiz question: %w", err)
	}
	return nil
}

// CountQuizQuestions counts a Quiz's questions, for the MinQuestionsPerQuiz
// floor a delete must not cross.
func (s *Store) CountQuizQuestions(ctx context.Context, quizID string) (int, error) {
	var n int
	if err := s.db.QueryRow(ctx, `select count(*) from quiz_questions where quiz_id = $1::uuid`, quizID).Scan(&n); err != nil {
		return 0, fmt.Errorf("counting quiz questions: %w", err)
	}
	return n, nil
}
