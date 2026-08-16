package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// PublishRoadmap freezes the Draft's current state into a new Published
// Version: the Roadmap's title and goal, every Milestone with its body, every
// Reference, and every Quiz with its answer key. Call it inside InTx — a
// snapshot half-written is worse than none.
func (s *Store) PublishRoadmap(ctx context.Context, roadmapID string) (domain.PublishedVersion, error) {
	var title, goal string
	err := s.db.QueryRow(ctx, `select title, goal from roadmaps where id = $1::uuid`, roadmapID).Scan(&title, &goal)
	if noRows(err) {
		return domain.PublishedVersion{}, ErrNotFound
	}
	if err != nil {
		return domain.PublishedVersion{}, fmt.Errorf("reading roadmap to publish: %w", err)
	}

	var pv domain.PublishedVersion
	const insertVersion = `
insert into published_versions (roadmap_id, title, goal) values ($1::uuid, $2, $3)
returning id::text, roadmap_id::text, title, goal, published_at`
	if err := s.db.QueryRow(ctx, insertVersion, roadmapID, title, goal).
		Scan(&pv.ID, &pv.RoadmapID, &pv.Title, &pv.Goal, &pv.PublishedAt); err != nil {
		return domain.PublishedVersion{}, fmt.Errorf("inserting published version: %w", err)
	}

	const listLive = `
select id::text, ordinal, title, body from milestones where roadmap_id = $1::uuid order by ordinal`
	rows, err := s.db.Query(ctx, listLive, roadmapID)
	if err != nil {
		return domain.PublishedVersion{}, fmt.Errorf("reading milestones to publish: %w", err)
	}
	type liveMilestone struct {
		id, title, body string
		ordinal         int
	}
	var lms []liveMilestone
	for rows.Next() {
		var m liveMilestone
		if err := rows.Scan(&m.id, &m.ordinal, &m.title, &m.body); err != nil {
			rows.Close()
			return domain.PublishedVersion{}, fmt.Errorf("scanning milestone to publish: %w", err)
		}
		lms = append(lms, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return domain.PublishedVersion{}, err
	}
	rows.Close()

	for _, lm := range lms {
		var publishedMilestoneID string
		const insertMilestone = `
insert into published_milestones (published_version_id, ordinal, title, body)
values ($1::uuid, $2, $3, $4) returning id::text`
		if err := s.db.QueryRow(ctx, insertMilestone, pv.ID, lm.ordinal, lm.title, lm.body).Scan(&publishedMilestoneID); err != nil {
			return domain.PublishedVersion{}, fmt.Errorf("inserting published milestone: %w", err)
		}

		refs, err := s.ListReferences(ctx, lm.id)
		if err != nil {
			return domain.PublishedVersion{}, err
		}
		const insertRef = `
insert into published_references (published_milestone_id, ordinal, url, title) values ($1::uuid, $2, $3, $4)`
		for _, r := range refs {
			if _, err := s.db.Exec(ctx, insertRef, publishedMilestoneID, r.Ordinal, r.URL, r.Title); err != nil {
				return domain.PublishedVersion{}, fmt.Errorf("inserting published reference: %w", err)
			}
		}

		quiz, err := s.QuizForMilestone(ctx, lm.id)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return domain.PublishedVersion{}, err
		}
		if err == nil {
			if err := s.publishQuiz(ctx, publishedMilestoneID, quiz); err != nil {
				return domain.PublishedVersion{}, err
			}
		}
	}
	return pv, nil
}

func (s *Store) publishQuiz(ctx context.Context, publishedMilestoneID string, quiz domain.Quiz) error {
	var publishedQuizID string
	if err := s.db.QueryRow(ctx,
		`insert into published_quizzes (published_milestone_id) values ($1::uuid) returning id::text`,
		publishedMilestoneID).Scan(&publishedQuizID); err != nil {
		return fmt.Errorf("inserting published quiz: %w", err)
	}

	const insertQuestion = `
insert into published_quiz_questions (published_quiz_id, ordinal, question_type, prompt, accepted_answers, explanation)
values ($1::uuid, $2, $3, $4, $5, $6) returning id::text`
	const insertChoice = `
insert into published_quiz_choices (published_question_id, ordinal, body, is_correct) values ($1::uuid, $2, $3, $4)`

	for _, q := range quiz.Questions {
		var accepted []string
		if q.QuestionType == domain.QuestionShortAnswer {
			accepted = q.AcceptedAnswers
		}
		var publishedQuestionID string
		if err := s.db.QueryRow(ctx, insertQuestion,
			publishedQuizID, q.Ordinal, q.QuestionType, q.Prompt, accepted, q.Explanation).Scan(&publishedQuestionID); err != nil {
			return fmt.Errorf("inserting published quiz question: %w", err)
		}
		for _, c := range q.Choices {
			if _, err := s.db.Exec(ctx, insertChoice, publishedQuestionID, c.Ordinal, c.Body, c.IsCorrect); err != nil {
				return fmt.Errorf("inserting published quiz choice: %w", err)
			}
		}
	}
	return nil
}

const publishedVersionColumns = `id::text, roadmap_id::text, title, goal, published_at`

// LatestPublishedVersion returns the most recent Published Version of a
// Roadmap, or false if the owner has never published it. This is what a share
// link resolves to and what a fresh Enrollment pins to.
func (s *Store) LatestPublishedVersion(ctx context.Context, roadmapID string) (domain.PublishedVersion, bool, error) {
	const q = `
select ` + publishedVersionColumns + `
  from published_versions where roadmap_id = $1::uuid
 order by published_at desc limit 1`

	var pv domain.PublishedVersion
	err := s.db.QueryRow(ctx, q, roadmapID).Scan(&pv.ID, &pv.RoadmapID, &pv.Title, &pv.Goal, &pv.PublishedAt)
	if noRows(err) {
		return domain.PublishedVersion{}, false, nil
	}
	if err != nil {
		return domain.PublishedVersion{}, false, fmt.Errorf("reading latest published version: %w", err)
	}
	return pv, true, nil
}

// GetPublishedVersion reads one Published Version by id, however old — it is
// what an existing Enrollment stays pinned to even after later ones exist.
func (s *Store) GetPublishedVersion(ctx context.Context, publishedVersionID string) (domain.PublishedVersion, error) {
	const q = `select ` + publishedVersionColumns + ` from published_versions where id = $1::uuid`

	var pv domain.PublishedVersion
	err := s.db.QueryRow(ctx, q, publishedVersionID).Scan(&pv.ID, &pv.RoadmapID, &pv.Title, &pv.Goal, &pv.PublishedAt)
	if noRows(err) {
		return domain.PublishedVersion{}, ErrNotFound
	}
	if err != nil {
		return domain.PublishedVersion{}, fmt.Errorf("reading published version: %w", err)
	}
	return pv, nil
}

// ListPublishedMilestones returns a Published Version's Milestones in order,
// without their bodies — the list shape, same convention as ListMilestones.
func (s *Store) ListPublishedMilestones(ctx context.Context, publishedVersionID string) ([]domain.PublishedMilestone, error) {
	const q = `
select pm.id::text, pm.ordinal, pm.title,
       exists (select 1 from published_quizzes pq where pq.published_milestone_id = pm.id),
       (select count(*) from published_references pr where pr.published_milestone_id = pm.id)
  from published_milestones pm
 where pm.published_version_id = $1::uuid
 order by pm.ordinal`

	rows, err := s.db.Query(ctx, q, publishedVersionID)
	if err != nil {
		return nil, fmt.Errorf("listing published milestones: %w", err)
	}
	defer rows.Close()

	var out []domain.PublishedMilestone
	for rows.Next() {
		var m domain.PublishedMilestone
		if err := rows.Scan(&m.ID, &m.Ordinal, &m.Title, &m.HasQuiz, &m.ReferenceCount); err != nil {
			return nil, fmt.Errorf("scanning published milestone: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetPublishedMilestone reads one Milestone of a Published Version, with its
// body and References.
func (s *Store) GetPublishedMilestone(ctx context.Context, publishedVersionID, publishedMilestoneID string) (domain.PublishedMilestone, error) {
	const q = `
select pm.id::text, pm.ordinal, pm.title, pm.body,
       exists (select 1 from published_quizzes pq where pq.published_milestone_id = pm.id)
  from published_milestones pm
 where pm.id = $1::uuid and pm.published_version_id = $2::uuid`

	var m domain.PublishedMilestone
	err := s.db.QueryRow(ctx, q, publishedMilestoneID, publishedVersionID).
		Scan(&m.ID, &m.Ordinal, &m.Title, &m.Body, &m.HasQuiz)
	if noRows(err) {
		return domain.PublishedMilestone{}, ErrNotFound
	}
	if err != nil {
		return domain.PublishedMilestone{}, fmt.Errorf("reading published milestone: %w", err)
	}

	const refsQ = `
select id::text, ordinal, url, title from published_references
 where published_milestone_id = $1::uuid order by ordinal`
	rows, err := s.db.Query(ctx, refsQ, publishedMilestoneID)
	if err != nil {
		return domain.PublishedMilestone{}, fmt.Errorf("listing published references: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r domain.Reference
		if err := rows.Scan(&r.ID, &r.Ordinal, &r.URL, &r.Title); err != nil {
			return domain.PublishedMilestone{}, fmt.Errorf("scanning published reference: %w", err)
		}
		m.References = append(m.References, r)
	}
	m.ReferenceCount = len(m.References)
	return m, rows.Err()
}

// PublishedMilestoneBelongsTo reports whether a Milestone is part of a
// Published Version, the pinned-side counterpart of MilestoneBelongsTo.
func (s *Store) PublishedMilestoneBelongsTo(ctx context.Context, publishedVersionID, publishedMilestoneID string) error {
	var one int
	err := s.db.QueryRow(ctx,
		`select 1 from published_milestones where id = $1::uuid and published_version_id = $2::uuid`,
		publishedMilestoneID, publishedVersionID).Scan(&one)
	if noRows(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("checking published milestone: %w", err)
	}
	return nil
}

// PublishedQuizForMilestone reads a Published Milestone's Quiz with its answer
// key, the pinned-side counterpart of QuizForMilestone.
func (s *Store) PublishedQuizForMilestone(ctx context.Context, publishedMilestoneID string) (domain.Quiz, error) {
	var quiz domain.Quiz
	err := s.db.QueryRow(ctx,
		`select id::text, published_milestone_id::text from published_quizzes where published_milestone_id = $1::uuid`,
		publishedMilestoneID).Scan(&quiz.ID, &quiz.MilestoneID)
	if noRows(err) {
		return domain.Quiz{}, ErrNotFound
	}
	if err != nil {
		return domain.Quiz{}, fmt.Errorf("reading published quiz: %w", err)
	}

	const questionsQ = `
select id::text, ordinal, question_type, prompt, coalesce(accepted_answers, '{}'), explanation
  from published_quiz_questions where published_quiz_id = $1::uuid order by ordinal`
	rows, err := s.db.Query(ctx, questionsQ, quiz.ID)
	if err != nil {
		return domain.Quiz{}, fmt.Errorf("listing published quiz questions: %w", err)
	}
	defer rows.Close()

	byID := map[string]int{}
	for rows.Next() {
		var q domain.Question
		if err := rows.Scan(&q.ID, &q.Ordinal, &q.QuestionType, &q.Prompt, &q.AcceptedAnswers, &q.Explanation); err != nil {
			return domain.Quiz{}, fmt.Errorf("scanning published quiz question: %w", err)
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
select q.id::text, c.id::text, c.ordinal, c.body, c.is_correct
  from published_quiz_choices c
  join published_quiz_questions q on q.id = c.published_question_id
 where q.published_quiz_id = $1::uuid
 order by q.ordinal, c.ordinal`
	crows, err := s.db.Query(ctx, choicesQ, quiz.ID)
	if err != nil {
		return domain.Quiz{}, fmt.Errorf("listing published quiz choices: %w", err)
	}
	defer crows.Close()
	for crows.Next() {
		var questionID string
		var c domain.Choice
		if err := crows.Scan(&questionID, &c.ID, &c.Ordinal, &c.Body, &c.IsCorrect); err != nil {
			return domain.Quiz{}, fmt.Errorf("scanning published quiz choice: %w", err)
		}
		if i, ok := byID[questionID]; ok {
			quiz.Questions[i].Choices = append(quiz.Questions[i].Choices, c)
		}
	}
	return quiz, crows.Err()
}
