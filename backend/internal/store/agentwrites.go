package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/thekogo/learning-platform/backend/internal/idempotency"
)

// LookupWriteRequest returns the stored response for an Agent's
// client_request_id, if that write already happened.
func (s *Store) LookupWriteRequest(ctx context.Context, learnerID, clientRequestID string) (idempotency.Record, bool, error) {
	const q = `
select tool_name, response from agent_write_requests
 where learner_id = $1::uuid and client_request_id = $2`

	var rec idempotency.Record
	err := s.db.QueryRow(ctx, q, learnerID, clientRequestID).Scan(&rec.ToolName, &rec.Response)
	if noRows(err) {
		return idempotency.Record{}, false, nil
	}
	if err != nil {
		return idempotency.Record{}, false, fmt.Errorf("reading agent write request: %w", err)
	}
	return rec, true, nil
}

// SaveWriteRequest records a completed write. It must be called on the same
// transaction as the write itself.
func (s *Store) SaveWriteRequest(ctx context.Context, learnerID, clientRequestID, toolName string, response json.RawMessage) error {
	const q = `
insert into agent_write_requests (learner_id, client_request_id, tool_name, response)
values ($1::uuid, $2, $3, $4)`

	if _, err := s.db.Exec(ctx, q, learnerID, clientRequestID, toolName, response); err != nil {
		return fmt.Errorf("recording agent write request: %w", err)
	}
	return nil
}

// IsDuplicateWriteRequest reports whether err is the collision raised when the
// same client_request_id is saved twice.
func (s *Store) IsDuplicateWriteRequest(err error) bool {
	return isUniqueViolation(err, "agent_write_requests_learner_request_key")
}

// RecordRejection logs a rejected submission.
//
// Every rejection is written from day one: the log is the evidence for which
// validation rules were set wrong, and without it an Agent stuck in a retry
// loop is invisible. It runs outside the caller's transaction on purpose —
// a rejection rolls the write back, and the record of it must survive that.
func (s *Store) RecordRejection(ctx context.Context, learnerID, toolName, rule string, detail map[string]any) error {
	payload, err := json.Marshal(detail)
	if err != nil {
		payload = []byte(`{}`)
	}
	// json.RawMessage, not the bare []byte json.Marshal returns: pgx's type
	// map only recognises the named type as JSON-compatible, see Connect's
	// comment on DefaultQueryExecMode and PushMilestoneHistory.
	detailJSON := json.RawMessage(payload)
	const q = `
insert into validation_rejections (learner_id, tool_name, rule, detail)
values (nullif($1, '')::uuid, $2, $3, $4)`

	if _, err := s.db.Exec(ctx, q, learnerID, toolName, rule, detailJSON); err != nil {
		return fmt.Errorf("recording validation rejection: %w", err)
	}
	return nil
}
