package idempotency_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/idempotency"
)

// fakeStore is an in-memory stand-in for agent_write_requests plus a
// transaction. The "transaction" is only as real as it needs to be: writes are
// applied to a scratch value and committed at the end, so a failed save leaves
// nothing behind, exactly as a rollback would.
type fakeStore struct {
	mu       sync.Mutex
	records  map[string]idempotency.Record
	roadmaps []string
	// beforeSave runs inside the transaction, after the write, to simulate a
	// concurrent retry committing first.
	beforeSave func()
}

func newFakeStore() *fakeStore {
	return &fakeStore{records: map[string]idempotency.Record{}}
}

type fakeTx struct {
	store   *fakeStore
	written []string
	saved   *idempotency.Record
	savedID string
}

func (s *fakeStore) LookupWriteRequest(_ context.Context, learnerID, clientRequestID string) (idempotency.Record, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[learnerID+"/"+clientRequestID]
	return rec, ok, nil
}

func (s *fakeStore) InTx(ctx context.Context, fn func(*fakeTx) error) error {
	tx := &fakeTx{store: s}
	if err := fn(tx); err != nil {
		return err // rolled back: nothing from tx reaches the store
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roadmaps = append(s.roadmaps, tx.written...)
	if tx.saved != nil {
		s.records[tx.savedID] = *tx.saved
	}
	return nil
}

var errDuplicate = errors.New("duplicate client_request_id")

func (t *fakeTx) SaveWriteRequest(_ context.Context, learnerID, clientRequestID, toolName string, response json.RawMessage) error {
	if t.store.beforeSave != nil {
		t.store.beforeSave()
	}
	t.store.mu.Lock()
	_, exists := t.store.records[learnerID+"/"+clientRequestID]
	t.store.mu.Unlock()
	if exists {
		return errDuplicate
	}
	t.savedID = learnerID + "/" + clientRequestID
	t.saved = &idempotency.Record{ToolName: toolName, Response: response}
	return nil
}

func (t *fakeTx) IsDuplicateWriteRequest(err error) bool { return errors.Is(err, errDuplicate) }

func (s *fakeStore) roadmapCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.roadmaps)
}

type created struct {
	RoadmapID string `json:"roadmap_id"`
}

func writeRoadmap(id string) func(context.Context, *fakeTx) (any, error) {
	return func(_ context.Context, tx *fakeTx) (any, error) {
		tx.written = append(tx.written, id)
		return created{RoadmapID: id}, nil
	}
}

// TestReplayReturnsTheStoredResponse is the failure this exists to prevent: an
// Agent that times out retries, and without the replay cache the Learner ends
// up with two Roadmaps.
func TestReplayReturnsTheStoredResponse(t *testing.T) {
	t.Parallel()

	st := newFakeStore()
	runner := idempotency.NewRunner[*fakeTx](st)
	ctx := context.Background()

	first, err := runner.Do(ctx, "learner-1", "req-1", "create_roadmap", writeRoadmap("roadmap-1"))
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	if first.Replayed {
		t.Error("the first call is not a replay")
	}

	second, err := runner.Do(ctx, "learner-1", "req-1", "create_roadmap", writeRoadmap("roadmap-2"))
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if !second.Replayed {
		t.Error("the retry should have been served from the replay cache")
	}
	if string(second.Response) != string(first.Response) {
		t.Errorf("retry returned %s, want the stored %s", second.Response, first.Response)
	}
	if got := st.roadmapCount(); got != 1 {
		t.Fatalf("the retry wrote again: %d Roadmaps exist, want 1", got)
	}
}

func TestDifferentRequestIdsBothWrite(t *testing.T) {
	t.Parallel()

	st := newFakeStore()
	runner := idempotency.NewRunner[*fakeTx](st)
	ctx := context.Background()

	if _, err := runner.Do(ctx, "learner-1", "req-1", "create_roadmap", writeRoadmap("roadmap-1")); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Do(ctx, "learner-1", "req-2", "create_roadmap", writeRoadmap("roadmap-2")); err != nil {
		t.Fatal(err)
	}
	if got := st.roadmapCount(); got != 2 {
		t.Fatalf("two distinct writes should produce two Roadmaps, got %d", got)
	}
}

// TestRequestIdsAreScopedToTheLearner: a client_request_id is the Agent's own
// value, so two Agents can pick the same one.
func TestRequestIdsAreScopedToTheLearner(t *testing.T) {
	t.Parallel()

	st := newFakeStore()
	runner := idempotency.NewRunner[*fakeTx](st)
	ctx := context.Background()

	if _, err := runner.Do(ctx, "learner-1", "req-1", "create_roadmap", writeRoadmap("roadmap-1")); err != nil {
		t.Fatal(err)
	}
	out, err := runner.Do(ctx, "learner-2", "req-1", "create_roadmap", writeRoadmap("roadmap-2"))
	if err != nil {
		t.Fatal(err)
	}
	if out.Replayed {
		t.Error("another Learner's request id must not replay")
	}
	if got := st.roadmapCount(); got != 2 {
		t.Fatalf("expected 2 Roadmaps, got %d", got)
	}
}

func TestWithoutARequestIdEveryCallWrites(t *testing.T) {
	t.Parallel()

	st := newFakeStore()
	runner := idempotency.NewRunner[*fakeTx](st)
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		if _, err := runner.Do(ctx, "learner-1", "", "create_roadmap", writeRoadmap("roadmap")); err != nil {
			t.Fatal(err)
		}
	}
	if got := st.roadmapCount(); got != 2 {
		t.Fatalf("with no client_request_id there is no replay protection here, got %d writes", got)
	}
}

func TestReusingARequestIdForAnotherToolIsRefused(t *testing.T) {
	t.Parallel()

	st := newFakeStore()
	runner := idempotency.NewRunner[*fakeTx](st)
	ctx := context.Background()

	if _, err := runner.Do(ctx, "learner-1", "req-1", "create_roadmap", writeRoadmap("roadmap-1")); err != nil {
		t.Fatal(err)
	}
	_, err := runner.Do(ctx, "learner-1", "req-1", "delete_milestone", writeRoadmap("roadmap-2"))
	var mismatch *idempotency.ErrToolMismatch
	if !errors.As(err, &mismatch) {
		t.Fatalf("expected an ErrToolMismatch, got %v", err)
	}
	if got := st.roadmapCount(); got != 1 {
		t.Fatalf("the refused call must not have written, got %d Roadmaps", got)
	}
}

// TestConcurrentRetryLosesTheRace covers the window between the lookup and the
// save: a second attempt that arrives while the first is still in flight must
// end up serving the first one's response, not writing a second Roadmap.
func TestConcurrentRetryLosesTheRace(t *testing.T) {
	t.Parallel()

	st := newFakeStore()
	runner := idempotency.NewRunner[*fakeTx](st)
	ctx := context.Background()

	var once sync.Once
	st.beforeSave = func() {
		// The competing attempt commits first, exactly once.
		once.Do(func() {
			st.mu.Lock()
			st.records["learner-1/req-1"] = idempotency.Record{
				ToolName: "create_roadmap",
				Response: json.RawMessage(`{"roadmap_id":"roadmap-first"}`),
			}
			st.roadmaps = append(st.roadmaps, "roadmap-first")
			st.mu.Unlock()
		})
	}

	out, err := runner.Do(ctx, "learner-1", "req-1", "create_roadmap", writeRoadmap("roadmap-second"))
	if err != nil {
		t.Fatalf("losing the race should not be an error: %v", err)
	}
	if !out.Replayed {
		t.Error("the loser should serve the winner's response")
	}
	var got created
	if err := json.Unmarshal(out.Response, &got); err != nil {
		t.Fatal(err)
	}
	if got.RoadmapID != "roadmap-first" {
		t.Errorf("served %q, want the committed roadmap-first", got.RoadmapID)
	}
	if n := st.roadmapCount(); n != 1 {
		t.Fatalf("exactly one Roadmap should exist, got %d", n)
	}
}

func TestAFailedWriteIsNotRecorded(t *testing.T) {
	t.Parallel()

	st := newFakeStore()
	runner := idempotency.NewRunner[*fakeTx](st)
	ctx := context.Background()
	boom := errors.New("validation failed")

	_, err := runner.Do(ctx, "learner-1", "req-1", "create_roadmap",
		func(context.Context, *fakeTx) (any, error) { return nil, boom })
	if !errors.Is(err, boom) {
		t.Fatalf("expected the write's own error, got %v", err)
	}
	// A retry must be allowed to succeed: the first attempt wrote nothing.
	out, err := runner.Do(ctx, "learner-1", "req-1", "create_roadmap", writeRoadmap("roadmap-1"))
	if err != nil {
		t.Fatal(err)
	}
	if out.Replayed {
		t.Error("a failed write must not be replayed as if it had succeeded")
	}
}
