package store

import (
	"context"
	"fmt"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// A RoadmapSummary is one Roadmap plus the Learner's progress through it.
//
// AverageConfidence is nil until the Learner has rated something: Confidence
// is self-reported and the platform never infers a value for it. Owned is
// false for a Roadmap the Learner reached by sharing rather than authored
// themselves — their Enrollment is pinned to a Published Version, not the
// live Draft.
type RoadmapSummary struct {
	ID                string
	Title             string
	Goal              string
	Owned             bool
	ForkedFrom        *string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	MilestoneCount    int
	CompletedCount    int
	InProgressCount   int
	AverageConfidence *float64
	AttemptCount      int
	LastActivityAt    *time.Time
}

// ListRoadmaps returns the Learner's Roadmaps, most recently touched first:
// both the ones they own and the ones they are pinned to via sharing.
// Soft-deleted owned Roadmaps are hidden from their owner but not erased: an
// Enrollment outlives deletion, whether that Enrollment is the owner's own or
// a pinned Learner's.
func (s *Store) ListRoadmaps(ctx context.Context, learnerID string) ([]RoadmapSummary, error) {
	const q = `
with owned as (
  select r.id, r.title, r.goal, true as owned, r.forked_from, r.created_at, r.updated_at,
         (select count(*) from milestones m where m.roadmap_id = r.id) as milestone_count,
         (select count(*) from milestone_progress mp join enrollments e on e.id = mp.enrollment_id
            where e.roadmap_id = r.id and e.learner_id = $1::uuid and mp.status = 'done') as completed_count,
         (select count(*) from milestone_progress mp join enrollments e on e.id = mp.enrollment_id
            where e.roadmap_id = r.id and e.learner_id = $1::uuid and mp.status = 'in_progress') as in_progress_count,
         (select avg(mp.confidence)::float8 from milestone_progress mp join enrollments e on e.id = mp.enrollment_id
            where e.roadmap_id = r.id and e.learner_id = $1::uuid and mp.confidence is not null) as average_confidence,
         (select count(*) from quiz_attempts a join enrollments e on e.id = a.enrollment_id
            where e.roadmap_id = r.id and e.learner_id = $1::uuid) as attempt_count,
         greatest(
           (select max(mp.updated_at) from milestone_progress mp join enrollments e on e.id = mp.enrollment_id
              where e.roadmap_id = r.id and e.learner_id = $1::uuid),
           (select max(a.submitted_at) from quiz_attempts a join enrollments e on e.id = a.enrollment_id
              where e.roadmap_id = r.id and e.learner_id = $1::uuid)) as last_activity_at
    from roadmaps r
   where r.owner_id = $1::uuid and r.deleted_at is null
),
pinned as (
  select r.id, pv.title, pv.goal, false as owned, r.forked_from, r.created_at, pv.published_at as updated_at,
         (select count(*) from published_milestones pm where pm.published_version_id = pv.id) as milestone_count,
         (select count(*) from milestone_progress mp
            where mp.enrollment_id = e.id and mp.status = 'done') as completed_count,
         (select count(*) from milestone_progress mp
            where mp.enrollment_id = e.id and mp.status = 'in_progress') as in_progress_count,
         (select avg(mp.confidence)::float8 from milestone_progress mp
            where mp.enrollment_id = e.id and mp.confidence is not null) as average_confidence,
         (select count(*) from quiz_attempts a where a.enrollment_id = e.id) as attempt_count,
         greatest(
           (select max(mp.updated_at) from milestone_progress mp where mp.enrollment_id = e.id),
           (select max(a.submitted_at) from quiz_attempts a where a.enrollment_id = e.id)) as last_activity_at
    from enrollments e
    join roadmaps r on r.id = e.roadmap_id
    join published_versions pv on pv.id = e.published_version_id
   where e.learner_id = $1::uuid and e.published_version_id is not null
)
select id::text, title, goal, owned, forked_from::text, created_at, updated_at,
       milestone_count, completed_count, in_progress_count, average_confidence,
       attempt_count, last_activity_at
  from (select * from owned union all select * from pinned) combined
 order by coalesce(last_activity_at, updated_at) desc`

	rows, err := s.db.Query(ctx, q, learnerID)
	if err != nil {
		return nil, fmt.Errorf("listing roadmaps: %w", err)
	}
	defer rows.Close()

	var out []RoadmapSummary
	for rows.Next() {
		var r RoadmapSummary
		if err := rows.Scan(&r.ID, &r.Title, &r.Goal, &r.Owned, &r.ForkedFrom, &r.CreatedAt, &r.UpdatedAt,
			&r.MilestoneCount, &r.CompletedCount, &r.InProgressCount,
			&r.AverageConfidence, &r.AttemptCount, &r.LastActivityAt); err != nil {
			return nil, fmt.Errorf("scanning roadmap: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

const roadmapColumns = `id::text, owner_id::text, title, goal, forked_from::text, deleted_at, created_at, updated_at`

// RoadmapOwnedBy reads one Roadmap belonging to the Learner. A Roadmap that
// does not exist and one that belongs to someone else are the same error, so
// ids cannot be probed.
func (s *Store) RoadmapOwnedBy(ctx context.Context, learnerID, roadmapID string) (domain.Roadmap, error) {
	const q = `
select ` + roadmapColumns + `
  from roadmaps
 where id = $1::uuid and owner_id = $2::uuid and deleted_at is null`

	var r domain.Roadmap
	err := s.db.QueryRow(ctx, q, roadmapID, learnerID).Scan(
		&r.ID, &r.OwnerID, &r.Title, &r.Goal, &r.ForkedFrom, &r.DeletedAt, &r.CreatedAt, &r.UpdatedAt)
	if noRows(err) {
		return domain.Roadmap{}, ErrNotFound
	}
	if err != nil {
		return domain.Roadmap{}, fmt.Errorf("reading roadmap: %w", err)
	}
	return r, nil
}

// LockRoadmap re-reads a Roadmap `for update`, so that two concurrent Agent
// writes cannot both pass the Milestone-count check.
func (s *Store) LockRoadmap(ctx context.Context, learnerID, roadmapID string) (domain.Roadmap, error) {
	const q = `
select ` + roadmapColumns + `
  from roadmaps
 where id = $1::uuid and owner_id = $2::uuid and deleted_at is null
   for update`

	var r domain.Roadmap
	err := s.db.QueryRow(ctx, q, roadmapID, learnerID).Scan(
		&r.ID, &r.OwnerID, &r.Title, &r.Goal, &r.ForkedFrom, &r.DeletedAt, &r.CreatedAt, &r.UpdatedAt)
	if noRows(err) {
		return domain.Roadmap{}, ErrNotFound
	}
	if err != nil {
		return domain.Roadmap{}, fmt.Errorf("locking roadmap: %w", err)
	}
	return r, nil
}

// CreateRoadmap inserts a whole Roadmap: Milestones, their References, and
// their Quizzes. Call it inside InTx — an Agent submits a Roadmap in one
// atomic call and a half-written one is worse than none.
func (s *Store) CreateRoadmap(ctx context.Context, ownerID string, in domain.RoadmapInput) (string, error) {
	const insertRoadmap = `
insert into roadmaps (owner_id, title, goal) values ($1::uuid, $2, $3) returning id::text`

	var roadmapID string
	if err := s.db.QueryRow(ctx, insertRoadmap, ownerID, in.Title, in.Goal).Scan(&roadmapID); err != nil {
		return "", fmt.Errorf("inserting roadmap: %w", err)
	}
	for i, m := range in.Milestones {
		if _, err := s.InsertMilestone(ctx, roadmapID, i+1, m); err != nil {
			return "", err
		}
	}
	return roadmapID, nil
}

// UpdateRoadmap changes a Roadmap's title and goal. Nil leaves a field alone.
func (s *Store) UpdateRoadmap(ctx context.Context, roadmapID string, title, goal *string) error {
	const q = `
update roadmaps
   set title = coalesce($2, title),
       goal  = coalesce($3, goal)
 where id = $1::uuid and deleted_at is null`

	tag, err := s.db.Exec(ctx, q, roadmapID, title, goal)
	if err != nil {
		return fmt.Errorf("updating roadmap: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SoftDeleteRoadmap hides a Roadmap from its owner. Rows are never erased:
// enrollments references roadmaps with `on delete restrict` precisely so that
// a hard delete is impossible.
func (s *Store) SoftDeleteRoadmap(ctx context.Context, learnerID, roadmapID string) error {
	const q = `
update roadmaps set deleted_at = now()
 where id = $1::uuid and owner_id = $2::uuid and deleted_at is null`

	tag, err := s.db.Exec(ctx, q, roadmapID, learnerID)
	if err != nil {
		return fmt.Errorf("deleting roadmap: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// FindRecentRoadmapByTitle backs the content-based duplicate guard: an Agent
// whose create_roadmap call timed out will retry, and if it retried without a
// client_request_id the only evidence left is a Roadmap with the same owner
// and the same title, written moments ago.
func (s *Store) FindRecentRoadmapByTitle(ctx context.Context, ownerID, title string, within time.Duration) (string, bool, error) {
	const q = `
select id::text from roadmaps
 where owner_id = $1::uuid and lower(title) = lower($2)
   and deleted_at is null and created_at > now() - $3::interval
 order by created_at desc limit 1`

	var id string
	err := s.db.QueryRow(ctx, q, ownerID, title, within.String()).Scan(&id)
	if noRows(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("checking for a duplicate roadmap: %w", err)
	}
	return id, true, nil
}
