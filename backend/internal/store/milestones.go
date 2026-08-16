package store

import (
	"context"
	"fmt"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// InsertMilestone writes one Milestone with its References and, if present,
// its Quiz. It does not validate; validation happens before the transaction
// opens so that a rejection can be logged with its own connection.
func (s *Store) InsertMilestone(ctx context.Context, roadmapID string, ordinal int, m domain.MilestoneInput) (string, error) {
	const insert = `
insert into milestones (roadmap_id, ordinal, title, body)
values ($1::uuid, $2, $3, $4) returning id::text`

	var milestoneID string
	if err := s.db.QueryRow(ctx, insert, roadmapID, ordinal, m.Title, m.Body).Scan(&milestoneID); err != nil {
		return "", fmt.Errorf("inserting milestone: %w", err)
	}
	if err := s.ReplaceReferences(ctx, milestoneID, m.References); err != nil {
		return "", err
	}
	if m.Quiz != nil {
		if _, err := s.ReplaceQuiz(ctx, milestoneID, *m.Quiz); err != nil {
			return "", err
		}
	}
	return milestoneID, nil
}

// ReplaceReferences swaps a Milestone's References for a new list.
func (s *Store) ReplaceReferences(ctx context.Context, milestoneID string, refs []domain.ReferenceInput) error {
	if _, err := s.db.Exec(ctx, `delete from milestone_references where milestone_id = $1::uuid`, milestoneID); err != nil {
		return fmt.Errorf("clearing references: %w", err)
	}
	const insert = `
insert into milestone_references (milestone_id, ordinal, url, title) values ($1::uuid, $2, $3, $4)`
	for i, r := range refs {
		if _, err := s.db.Exec(ctx, insert, milestoneID, i+1, r.URL, r.Title); err != nil {
			return fmt.Errorf("inserting reference: %w", err)
		}
	}
	return nil
}

// ListMilestones returns a Roadmap's Milestones in suggested order, without
// their bodies — the contract's list shapes carry no `body`.
func (s *Store) ListMilestones(ctx context.Context, roadmapID string) ([]domain.Milestone, error) {
	const q = `
select m.id::text, m.roadmap_id::text, m.ordinal, m.title,
       exists (select 1 from quizzes z where z.milestone_id = m.id),
       (select count(*) from milestone_references mr where mr.milestone_id = m.id),
       m.created_at, m.updated_at
  from milestones m
 where m.roadmap_id = $1::uuid
 order by m.ordinal`

	rows, err := s.db.Query(ctx, q, roadmapID)
	if err != nil {
		return nil, fmt.Errorf("listing milestones: %w", err)
	}
	defer rows.Close()

	var out []domain.Milestone
	for rows.Next() {
		var m domain.Milestone
		if err := rows.Scan(&m.ID, &m.RoadmapID, &m.Ordinal, &m.Title,
			&m.HasQuiz, &m.ReferenceCount, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning milestone: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetMilestone reads one Milestone of a Roadmap, with its body and References.
func (s *Store) GetMilestone(ctx context.Context, roadmapID, milestoneID string) (domain.Milestone, error) {
	const q = `
select m.id::text, m.roadmap_id::text, m.ordinal, m.title, m.body,
       exists (select 1 from quizzes z where z.milestone_id = m.id),
       m.created_at, m.updated_at, m.revision
  from milestones m
 where m.id = $1::uuid and m.roadmap_id = $2::uuid`

	var m domain.Milestone
	err := s.db.QueryRow(ctx, q, milestoneID, roadmapID).Scan(
		&m.ID, &m.RoadmapID, &m.Ordinal, &m.Title, &m.Body, &m.HasQuiz, &m.CreatedAt, &m.UpdatedAt, &m.Revision)
	if noRows(err) {
		return domain.Milestone{}, ErrNotFound
	}
	if err != nil {
		return domain.Milestone{}, fmt.Errorf("reading milestone: %w", err)
	}

	refs, err := s.ListReferences(ctx, milestoneID)
	if err != nil {
		return domain.Milestone{}, err
	}
	m.References = refs
	m.ReferenceCount = len(refs)
	return m, nil
}

// ListReferences reads a Milestone's References in citation order.
func (s *Store) ListReferences(ctx context.Context, milestoneID string) ([]domain.Reference, error) {
	const q = `
select id::text, ordinal, url, title from milestone_references
 where milestone_id = $1::uuid order by ordinal`

	rows, err := s.db.Query(ctx, q, milestoneID)
	if err != nil {
		return nil, fmt.Errorf("listing references: %w", err)
	}
	defer rows.Close()

	var out []domain.Reference
	for rows.Next() {
		var r domain.Reference
		if err := rows.Scan(&r.ID, &r.Ordinal, &r.URL, &r.Title); err != nil {
			return nil, fmt.Errorf("scanning reference: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CountMilestones counts a Roadmap's Milestones.
func (s *Store) CountMilestones(ctx context.Context, roadmapID string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `select count(*) from milestones where roadmap_id = $1::uuid`, roadmapID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("counting milestones: %w", err)
	}
	return n, nil
}

// MilestoneIDsInOrder lists a Roadmap's Milestone ids in suggested order.
func (s *Store) MilestoneIDsInOrder(ctx context.Context, roadmapID string) ([]string, error) {
	rows, err := s.db.Query(ctx,
		`select id::text from milestones where roadmap_id = $1::uuid order by ordinal`, roadmapID)
	if err != nil {
		return nil, fmt.Errorf("listing milestone ids: %w", err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning milestone id: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// MilestoneBelongsTo reports whether a Milestone is part of a Roadmap.
func (s *Store) MilestoneBelongsTo(ctx context.Context, roadmapID, milestoneID string) error {
	var one int
	err := s.db.QueryRow(ctx,
		`select 1 from milestones where id = $1::uuid and roadmap_id = $2::uuid`, milestoneID, roadmapID).Scan(&one)
	if noRows(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("checking milestone: %w", err)
	}
	return nil
}

// AppendMilestone adds a Milestone at the end of the suggested order.
func (s *Store) AppendMilestone(ctx context.Context, roadmapID string, m domain.MilestoneInput) (string, error) {
	var next int
	err := s.db.QueryRow(ctx,
		`select coalesce(max(ordinal), 0) + 1 from milestones where roadmap_id = $1::uuid`, roadmapID).Scan(&next)
	if err != nil {
		return "", fmt.Errorf("finding next ordinal: %w", err)
	}
	return s.InsertMilestone(ctx, roadmapID, next, m)
}

// InsertMilestoneAt adds a Milestone at a 1-based position, shifting the
// Milestones after it down. Safe because milestones_roadmap_ordinal_key is
// deferred to commit.
func (s *Store) InsertMilestoneAt(ctx context.Context, roadmapID string, position int, m domain.MilestoneInput) (string, error) {
	const shift = `update milestones set ordinal = ordinal + 1 where roadmap_id = $1::uuid and ordinal >= $2`
	if _, err := s.db.Exec(ctx, shift, roadmapID, position); err != nil {
		return "", fmt.Errorf("making room for a milestone: %w", err)
	}
	return s.InsertMilestone(ctx, roadmapID, position, m)
}

// UpdateMilestoneFields changes a Milestone's title and body, atomically
// checking and bumping revision in the same statement (ADR-0005) — no
// separate read-then-write, so there is no window for a second writer to land
// in between. A nil title/body pointer leaves that column alone, so an Agent
// can fix a title without resending 20 KB. expected nil skips the check.
//
// mismatch is true only when expected was given and did not match. By the
// time this runs the caller has already confirmed the Milestone exists via
// MilestoneBelongsTo, so zero rows affected here can only mean a stale
// revision, never a missing row.
func (s *Store) UpdateMilestoneFields(ctx context.Context, milestoneID string, title, body *string, expected *int) (newRevision int, mismatch bool, err error) {
	const q = `
update milestones
   set title = coalesce($2, title), body = coalesce($3, body), revision = revision + 1
 where id = $1::uuid and ($4::int is null or revision = $4)
 returning revision`

	err = s.db.QueryRow(ctx, q, milestoneID, title, body, expected).Scan(&newRevision)
	if noRows(err) {
		return 0, true, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("updating milestone: %w", err)
	}
	return newRevision, false, nil
}

// SetMilestoneBody atomically writes a precomputed body and bumps/checks
// revision — the counterpart of UpdateMilestoneFields for callers that must
// read-modify-write the body themselves (append_to_milestone,
// patch_milestone_section, merge_milestones, restore_milestone_version)
// rather than sending a whole new body straight from the Agent.
func (s *Store) SetMilestoneBody(ctx context.Context, milestoneID, newBody string, expected *int) (newRevision int, mismatch bool, err error) {
	const q = `
update milestones set body = $2, revision = revision + 1
 where id = $1::uuid and ($3::int is null or revision = $3)
 returning revision`

	err = s.db.QueryRow(ctx, q, milestoneID, newBody, expected).Scan(&newRevision)
	if noRows(err) {
		return 0, true, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("setting milestone body: %w", err)
	}
	return newRevision, false, nil
}

// RestoreMilestoneFrom overwrites a Milestone's title and body from a history
// snapshot, atomically bumping/checking revision the same way
// UpdateMilestoneFields does. References are restored separately, by the
// service layer calling ReplaceReferences — this method only owns the two
// columns a revision bump is meaningful against.
func (s *Store) RestoreMilestoneFrom(ctx context.Context, milestoneID, title, body string, expected *int) (newRevision int, mismatch bool, err error) {
	const q = `
update milestones set title = $2, body = $3, revision = revision + 1
 where id = $1::uuid and ($4::int is null or revision = $4)
 returning revision`

	err = s.db.QueryRow(ctx, q, milestoneID, title, body, expected).Scan(&newRevision)
	if noRows(err) {
		return 0, true, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("restoring milestone: %w", err)
	}
	return newRevision, false, nil
}

// DeleteMilestone removes a Milestone and closes the gap in the suggested
// order. Quiz Attempts survive: quiz_attempts.milestone_id is set null rather
// than cascaded.
func (s *Store) DeleteMilestone(ctx context.Context, roadmapID, milestoneID string) error {
	tag, err := s.db.Exec(ctx,
		`delete from milestones where id = $1::uuid and roadmap_id = $2::uuid`, milestoneID, roadmapID)
	if err != nil {
		return fmt.Errorf("deleting milestone: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return s.renumber(ctx, roadmapID)
}

func (s *Store) renumber(ctx context.Context, roadmapID string) error {
	const q = `
update milestones m
   set ordinal = ranked.position
  from (select id, row_number() over (order by ordinal) as position
          from milestones where roadmap_id = $1::uuid) ranked
 where m.id = ranked.id and m.ordinal <> ranked.position`

	if _, err := s.db.Exec(ctx, q, roadmapID); err != nil {
		return fmt.Errorf("renumbering milestones: %w", err)
	}
	return nil
}

// ReorderMilestones assigns new ordinals in one statement per Milestone,
// inside the caller's transaction. The deferred unique constraint means the
// intermediate states never have to be gap-free.
func (s *Store) ReorderMilestones(ctx context.Context, roadmapID string, orderedIDs []string) error {
	const q = `update milestones set ordinal = $3 where id = $1::uuid and roadmap_id = $2::uuid`
	for i, id := range orderedIDs {
		tag, err := s.db.Exec(ctx, q, id, roadmapID, i+1)
		if err != nil {
			return fmt.Errorf("reordering milestones: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
	}
	return nil
}

// FindRecentMilestoneByTitle backs the content-based duplicate guard for
// add_milestone, the same way FindRecentRoadmapByTitle does for Roadmaps.
func (s *Store) FindRecentMilestoneByTitle(ctx context.Context, roadmapID, title string, within time.Duration) (string, bool, error) {
	const q = `
select id::text from milestones
 where roadmap_id = $1::uuid and lower(title) = lower($2)
   and created_at > now() - $3::interval
 order by created_at desc limit 1`

	var id string
	err := s.db.QueryRow(ctx, q, roadmapID, title, within.String()).Scan(&id)
	if noRows(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("checking for a duplicate milestone: %w", err)
	}
	return id, true, nil
}
