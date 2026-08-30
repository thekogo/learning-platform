package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// PushMilestoneHistory records the PRE-write state of a Milestone — the
// title/body/References as they read just before an overwriting call is
// about to change them — then evicts everything past the newest 10
// snapshots for that Milestone. Every write that overwrites a live
// Milestone's title/body/References calls this first, so
// restore_milestone_version always has something recent to offer
// (ADR-0005). Forks never call this: a freshly copied Milestone has nothing
// to snapshot yet.
func (s *Store) PushMilestoneHistory(ctx context.Context, milestoneID, title, body string, refs []domain.Reference) error {
	// json.RawMessage, not a bare []byte: pgx's type map only recognises the
	// named type as JSON-compatible. A plain []byte bound to a jsonb column
	// encodes as bytea instead and Postgres rejects it — see Connect's comment
	// on DefaultQueryExecMode for why this only surfaced once Describe-based
	// inference was no longer there to paper over it.
	payload, err := json.Marshal(refs)
	if err != nil {
		return fmt.Errorf("encoding history references: %w", err)
	}
	refsJSON := json.RawMessage(payload)

	const insert = `
insert into milestone_history (milestone_id, title, body, references_json)
values ($1::uuid, $2, $3, $4)`
	if _, err := s.db.Exec(ctx, insert, milestoneID, title, body, refsJSON); err != nil {
		return fmt.Errorf("recording milestone history: %w", err)
	}

	const evict = `
delete from milestone_history
 where milestone_id = $1::uuid
   and id not in (
     select id from milestone_history where milestone_id = $1::uuid
     order by captured_at desc limit 10)`
	if _, err := s.db.Exec(ctx, evict, milestoneID); err != nil {
		return fmt.Errorf("evicting old milestone history: %w", err)
	}
	return nil
}

// ListMilestoneHistory reads a Milestone's snapshots, newest first, capped at
// limit.
func (s *Store) ListMilestoneHistory(ctx context.Context, milestoneID string, limit int) ([]domain.MilestoneHistoryEntry, error) {
	const q = `
select id::text, milestone_id::text, title, body, references_json, captured_at
  from milestone_history
 where milestone_id = $1::uuid
 order by captured_at desc
 limit $2`

	rows, err := s.db.Query(ctx, q, milestoneID, limit)
	if err != nil {
		return nil, fmt.Errorf("listing milestone history: %w", err)
	}
	defer rows.Close()

	var out []domain.MilestoneHistoryEntry
	for rows.Next() {
		var e domain.MilestoneHistoryEntry
		var payload []byte
		if err := rows.Scan(&e.ID, &e.MilestoneID, &e.Title, &e.Body, &payload, &e.CapturedAt); err != nil {
			return nil, fmt.Errorf("scanning milestone history: %w", err)
		}
		if err := json.Unmarshal(payload, &e.References); err != nil {
			return nil, fmt.Errorf("decoding history references: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetMilestoneHistoryEntry reads one snapshot by id, scoped to milestoneID so
// an Agent cannot restore from another Milestone's history by guessing an id.
func (s *Store) GetMilestoneHistoryEntry(ctx context.Context, milestoneID, historyID string) (domain.MilestoneHistoryEntry, error) {
	const q = `
select id::text, milestone_id::text, title, body, references_json, captured_at
  from milestone_history
 where id = $1::uuid and milestone_id = $2::uuid`

	var e domain.MilestoneHistoryEntry
	var payload []byte
	err := s.db.QueryRow(ctx, q, historyID, milestoneID).Scan(&e.ID, &e.MilestoneID, &e.Title, &e.Body, &payload, &e.CapturedAt)
	if noRows(err) {
		return domain.MilestoneHistoryEntry{}, ErrNotFound
	}
	if err != nil {
		return domain.MilestoneHistoryEntry{}, fmt.Errorf("reading milestone history entry: %w", err)
	}
	if err := json.Unmarshal(payload, &e.References); err != nil {
		return domain.MilestoneHistoryEntry{}, fmt.Errorf("decoding history references: %w", err)
	}
	return e, nil
}
