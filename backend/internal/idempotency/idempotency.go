// Package idempotency makes an Agent's write happen at most once.
//
// An Agent that times out *will* retry, and without this a retried
// create_roadmap leaves the Learner with two Roadmaps. Every write tool
// accepts a client_request_id; replaying one returns the stored response
// instead of writing again.
//
// The response row lands in the same transaction as the write it describes.
// Anything else has a window in which the write committed and the record of it
// did not, which is the exact failure this exists to prevent.
package idempotency

import (
	"context"
	"encoding/json"
	"fmt"
)

// A Record is one completed write: which tool ran, and what it answered.
type Record struct {
	ToolName string
	Response json.RawMessage
}

// A Saver writes the record of a completed write. It is the transaction the
// write itself ran in.
type Saver interface {
	SaveWriteRequest(ctx context.Context, learnerID, clientRequestID, toolName string, response json.RawMessage) error
	// IsDuplicateWriteRequest reports whether err is the unique-constraint
	// violation raised when the same client_request_id is saved twice — which
	// happens when an Agent retries before the first call has committed.
	IsDuplicateWriteRequest(err error) bool
}

// A Store looks up past writes and opens transactions for new ones.
type Store[TX Saver] interface {
	LookupWriteRequest(ctx context.Context, learnerID, clientRequestID string) (Record, bool, error)
	InTx(ctx context.Context, fn func(TX) error) error
}

// A Runner executes a write at most once per client_request_id.
type Runner[TX Saver] struct {
	store Store[TX]
}

// NewRunner returns a Runner over store.
func NewRunner[TX Saver](store Store[TX]) *Runner[TX] {
	return &Runner[TX]{store: store}
}

// ErrToolMismatch reports a client_request_id reused across two different
// tools. Returning the first tool's response would be worse than refusing.
type ErrToolMismatch struct {
	ClientRequestID string
	StoredTool      string
	RequestedTool   string
}

func (e *ErrToolMismatch) Error() string {
	return fmt.Sprintf(
		"client_request_id %q was already used by %s, so it cannot be reused for %s. Generate a fresh client_request_id for every distinct write, and reuse one only when retrying that same write.",
		e.ClientRequestID, e.StoredTool, e.RequestedTool)
}

// Result is the outcome of a Do call.
type Result struct {
	// Response is the tool's JSON response, whether freshly written or replayed.
	Response json.RawMessage
	// Replayed is true when the write had already happened and the stored
	// response was returned instead.
	Replayed bool
}

// Do runs write at most once for the given client_request_id.
//
// With an empty clientRequestID the write simply runs — an Agent that supplies
// no key gets no replay protection from this, only from the content-based
// duplicate guard the write itself applies.
func (r *Runner[TX]) Do(
	ctx context.Context,
	learnerID, clientRequestID, toolName string,
	write func(ctx context.Context, tx TX) (any, error),
) (Result, error) {
	if clientRequestID == "" {
		var payload json.RawMessage
		err := r.store.InTx(ctx, func(tx TX) error {
			out, err := write(ctx, tx)
			if err != nil {
				return err
			}
			payload, err = json.Marshal(out)
			return err
		})
		if err != nil {
			return Result{}, err
		}
		return Result{Response: payload}, nil
	}

	if rec, found, err := r.store.LookupWriteRequest(ctx, learnerID, clientRequestID); err != nil {
		return Result{}, err
	} else if found {
		if rec.ToolName != toolName {
			return Result{}, &ErrToolMismatch{ClientRequestID: clientRequestID, StoredTool: rec.ToolName, RequestedTool: toolName}
		}
		return Result{Response: rec.Response, Replayed: true}, nil
	}

	var payload json.RawMessage
	var raced bool
	err := r.store.InTx(ctx, func(tx TX) error {
		out, err := write(ctx, tx)
		if err != nil {
			return err
		}
		payload, err = json.Marshal(out)
		if err != nil {
			return err
		}
		if err := tx.SaveWriteRequest(ctx, learnerID, clientRequestID, toolName, payload); err != nil {
			if tx.IsDuplicateWriteRequest(err) {
				// A concurrent retry committed first. Abandon this transaction
				// and serve whatever that one wrote.
				raced = true
			}
			return err
		}
		return nil
	})
	if raced {
		rec, found, lookupErr := r.store.LookupWriteRequest(ctx, learnerID, clientRequestID)
		if lookupErr != nil {
			return Result{}, lookupErr
		}
		if found {
			if rec.ToolName != toolName {
				return Result{}, &ErrToolMismatch{ClientRequestID: clientRequestID, StoredTool: rec.ToolName, RequestedTool: toolName}
			}
			return Result{Response: rec.Response, Replayed: true}, nil
		}
	}
	if err != nil {
		return Result{}, err
	}
	return Result{Response: payload}, nil
}
