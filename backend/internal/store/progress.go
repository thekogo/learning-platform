package store

import (
	"context"
	"fmt"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// EnsureEnrollment returns the Learner's Enrollment on a Roadmap, creating it
// on first contact. A Learner never has two Enrollments on the same Roadmap;
// the unique constraint is what makes the retry below safe.
func (s *Store) EnsureEnrollment(ctx context.Context, learnerID, roadmapID string) (string, error) {
	const find = `select id::text from enrollments where learner_id = $1::uuid and roadmap_id = $2::uuid`

	var id string
	err := s.db.QueryRow(ctx, find, learnerID, roadmapID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !noRows(err) {
		return "", fmt.Errorf("reading enrollment: %w", err)
	}

	const insert = `
insert into enrollments (learner_id, roadmap_id) values ($1::uuid, $2::uuid)
on conflict on constraint enrollments_learner_roadmap_key do nothing
returning id::text`

	err = s.db.QueryRow(ctx, insert, learnerID, roadmapID).Scan(&id)
	if noRows(err) {
		// Another request created it between the select and the insert.
		if err := s.db.QueryRow(ctx, find, learnerID, roadmapID).Scan(&id); err != nil {
			return "", fmt.Errorf("reading enrollment: %w", err)
		}
		return id, nil
	}
	if err != nil {
		return "", fmt.Errorf("creating enrollment: %w", err)
	}
	return id, nil
}

// An Enrollment is one Learner's run through one Roadmap. It holds all
// progress; a Roadmap holds none.
type Enrollment struct {
	ID          string
	RoadmapID   string
	StartedAt   time.Time
	LastResetAt *time.Time
}

// FindEnrollment returns the Learner's Enrollment, or false if they have never
// touched the Roadmap. Reads use this rather than EnsureEnrollment: a GET must
// not create rows.
func (s *Store) FindEnrollment(ctx context.Context, learnerID, roadmapID string) (Enrollment, bool, error) {
	const q = `
select id::text, roadmap_id::text, started_at, last_reset_at
  from enrollments where learner_id = $1::uuid and roadmap_id = $2::uuid`

	var e Enrollment
	err := s.db.QueryRow(ctx, q, learnerID, roadmapID).Scan(&e.ID, &e.RoadmapID, &e.StartedAt, &e.LastResetAt)
	if noRows(err) {
		return Enrollment{}, false, nil
	}
	if err != nil {
		return Enrollment{}, false, fmt.Errorf("reading enrollment: %w", err)
	}
	return e, true, nil
}

// SetMilestoneProgress records status and Confidence for one Milestone.
//
// Confidence is only written when the Learner actually sent one, so marking a
// Milestone done does not silently erase how well they said they understood
// it. completed_at is set the first time the status becomes done and kept at
// that first value afterwards.
func (s *Store) SetMilestoneProgress(ctx context.Context, enrollmentID, milestoneID string, status *string, confidence *int, confidenceGiven bool) (domain.MilestoneProgress, error) {
	const q = `
insert into milestone_progress (enrollment_id, milestone_id, status, confidence, completed_at)
values ($1::uuid, $2::uuid, coalesce($3::text, 'not_started'), $4::smallint,
        case when $3::text = 'done' then now() end)
on conflict on constraint milestone_progress_enrollment_milestone_key do update
   set status = coalesce($3::text, milestone_progress.status),
       confidence = case when $5::boolean then $4::smallint else milestone_progress.confidence end,
       completed_at = case
         when coalesce($3::text, milestone_progress.status) = 'done'
           then coalesce(milestone_progress.completed_at, now())
         else null
       end
returning milestone_id::text, status, confidence, completed_at`

	var p domain.MilestoneProgress
	err := s.db.QueryRow(ctx, q, enrollmentID, milestoneID, status, confidence, confidenceGiven).
		Scan(&p.MilestoneID, &p.Status, &p.Confidence, &p.CompletedAt)
	if err != nil {
		return domain.MilestoneProgress{}, fmt.Errorf("recording progress: %w", err)
	}
	return p, nil
}

// ProgressForRoadmap returns one row per Milestone of the Roadmap, in
// suggested order, whether or not the Learner has an Enrollment yet.
//
// This is exactly what the get_progress tool returns: status, Confidence,
// latest and best mark, attempt count, last attempt time. It is deliberately
// small — the per-question answers cost a second call.
func (s *Store) ProgressForRoadmap(ctx context.Context, learnerID, roadmapID string) ([]domain.MilestoneProgress, error) {
	const q = `
select m.id::text,
       coalesce(mp.status, 'not_started'),
       mp.confidence,
       mp.completed_at,
       (select a.correct_count from quiz_attempts a
         where a.enrollment_id = e.id and a.milestone_id = m.id
         order by a.submitted_at desc, a.id desc limit 1),
       (select max(a.correct_count) from quiz_attempts a
         where a.enrollment_id = e.id and a.milestone_id = m.id),
       (select a.question_count from quiz_attempts a
         where a.enrollment_id = e.id and a.milestone_id = m.id
         order by a.submitted_at desc, a.id desc limit 1),
       (select count(*) from quiz_attempts a
         where a.enrollment_id = e.id and a.milestone_id = m.id),
       (select max(a.submitted_at) from quiz_attempts a
         where a.enrollment_id = e.id and a.milestone_id = m.id)
  from milestones m
  left join enrollments e
    on e.roadmap_id = m.roadmap_id and e.learner_id = $1::uuid
  left join milestone_progress mp
    on mp.enrollment_id = e.id and mp.milestone_id = m.id
 where m.roadmap_id = $2::uuid
 order by m.ordinal`

	rows, err := s.db.Query(ctx, q, learnerID, roadmapID)
	if err != nil {
		return nil, fmt.Errorf("reading progress: %w", err)
	}
	defer rows.Close()

	var out []domain.MilestoneProgress
	for rows.Next() {
		var p domain.MilestoneProgress
		if err := rows.Scan(&p.MilestoneID, &p.Status, &p.Confidence, &p.CompletedAt,
			&p.LatestScore, &p.BestScore, &p.QuestionCount, &p.AttemptCount, &p.LastAttemptAt); err != nil {
			return nil, fmt.Errorf("scanning progress: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ResetEnrollment clears the Learner's progress on a Roadmap and stamps
// last_reset_at. Attempts are untouched: an Attempt is kept forever and is
// never erased by a reset.
func (s *Store) ResetEnrollment(ctx context.Context, enrollmentID string) (Enrollment, error) {
	if _, err := s.db.Exec(ctx,
		`delete from milestone_progress where enrollment_id = $1::uuid`, enrollmentID); err != nil {
		return Enrollment{}, fmt.Errorf("clearing progress: %w", err)
	}
	const q = `
update enrollments set last_reset_at = now() where id = $1::uuid
returning id::text, roadmap_id::text, started_at, last_reset_at`

	var e Enrollment
	if err := s.db.QueryRow(ctx, q, enrollmentID).Scan(&e.ID, &e.RoadmapID, &e.StartedAt, &e.LastResetAt); err != nil {
		return Enrollment{}, fmt.Errorf("recording reset: %w", err)
	}
	return e, nil
}
