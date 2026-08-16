package store

import (
	"context"
	"fmt"
)

// SearchHit is one Milestone whose title or body matched a search query.
type SearchHit struct {
	RoadmapID   string
	MilestoneID string
	Title       string
	Body        string
}

// SearchOwnedMilestones searches this Learner's own live Milestones by
// title/body, optionally scoped to one Roadmap (roadmapID nil searches every
// owned Roadmap). Plain ILIKE: the per-Learner corpus is small, and this
// codebase carries no Postgres extension beyond core (ADR-0004), so
// tsvector/pg_trgm are not worth a migration for the relevance ranking they
// would buy here.
func (s *Store) SearchOwnedMilestones(ctx context.Context, learnerID string, roadmapID *string, query string) ([]SearchHit, error) {
	const q = `
select m.roadmap_id::text, m.id::text, m.title, m.body
  from milestones m
  join roadmaps r on r.id = m.roadmap_id
 where r.owner_id = $1::uuid and r.deleted_at is null
   and ($2::uuid is null or m.roadmap_id = $2::uuid)
   and (m.title ilike '%' || $3 || '%' or m.body ilike '%' || $3 || '%')
 order by m.roadmap_id, m.ordinal`

	rows, err := s.db.Query(ctx, q, learnerID, roadmapID, query)
	if err != nil {
		return nil, fmt.Errorf("searching owned milestones: %w", err)
	}
	defer rows.Close()

	var out []SearchHit
	for rows.Next() {
		var h SearchHit
		if err := rows.Scan(&h.RoadmapID, &h.MilestoneID, &h.Title, &h.Body); err != nil {
			return nil, fmt.Errorf("scanning owned search hit: %w", err)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// SearchPinnedMilestones searches Published Milestones of Roadmaps this
// Learner is enrolled in via sharing, optionally scoped to one Roadmap.
// roadmap_id in the result is the live Roadmap's id — the same opaque id
// every other pinned read surfaces (see reading.go) — never the Published
// Version id.
func (s *Store) SearchPinnedMilestones(ctx context.Context, learnerID string, roadmapID *string, query string) ([]SearchHit, error) {
	const q = `
select pv.roadmap_id::text, pm.id::text, pm.title, pm.body
  from published_milestones pm
  join published_versions pv on pv.id = pm.published_version_id
  join enrollments e on e.published_version_id = pv.id
 where e.learner_id = $1::uuid
   and ($2::uuid is null or pv.roadmap_id = $2::uuid)
   and (pm.title ilike '%' || $3 || '%' or pm.body ilike '%' || $3 || '%')
 order by pv.roadmap_id, pm.ordinal`

	rows, err := s.db.Query(ctx, q, learnerID, roadmapID, query)
	if err != nil {
		return nil, fmt.Errorf("searching pinned milestones: %w", err)
	}
	defer rows.Close()

	var out []SearchHit
	for rows.Next() {
		var h SearchHit
		if err := rows.Scan(&h.RoadmapID, &h.MilestoneID, &h.Title, &h.Body); err != nil {
			return nil, fmt.Errorf("scanning pinned search hit: %w", err)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
