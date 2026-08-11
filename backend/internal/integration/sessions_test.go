package integration

import (
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/store"
)

// The session SQL a fake cannot check: which rows a bulk revoke touches, and —
// far more importantly — which it leaves alone.

// session creates one browser session for a Learner, and returns the cookie
// token it is keyed by.
func (f fixture) session(t *testing.T, learnerID, token string, expiresAt time.Time) store.WebSession {
	t.Helper()
	hash := sha256.Sum256([]byte(token))
	ws, err := f.store.CreateWebSession(f.ctx, learnerID, hash[:],
		"provider-access-"+token, "provider-refresh-"+token,
		time.Now().Add(time.Hour), expiresAt, "test-agent")
	if err != nil {
		t.Fatalf("creating session %s: %v", token, err)
	}
	return ws
}

func (f fixture) sessionLives(t *testing.T, token string) bool {
	t.Helper()
	hash := sha256.Sum256([]byte(token))
	_, err := f.store.WebSessionByTokenHash(f.ctx, hash[:])
	if err == nil {
		return true
	}
	if errors.Is(err, store.ErrNotFound) {
		return false
	}
	t.Fatalf("looking up session %s: %v", token, err)
	return false
}

// TestRevokingEverySessionForALearnerLeavesEveryOtherLearnerSignedIn is the
// blast radius of a password reset, in SQL. One person resetting their password
// must sign that person out of everything, and nobody else out of anything.
func TestRevokingEverySessionForALearnerLeavesEveryOtherLearnerSignedIn(t *testing.T) {
	f := newFixture(t)
	alice := f.learner(t, "alice")
	bob := f.learner(t, "bob")

	live := time.Now().Add(24 * time.Hour)
	f.session(t, alice.ID, "alice-laptop", live)
	f.session(t, alice.ID, "alice-phone", live)
	stale := f.session(t, alice.ID, "alice-old-tablet", time.Now().Add(-time.Minute))
	f.session(t, bob.ID, "bob-laptop", live)

	revoked, err := f.store.RevokeAllForLearner(f.ctx, alice.ID)
	if err != nil {
		t.Fatalf("revoking: %v", err)
	}
	if revoked != 2 {
		t.Errorf("revoked %d sessions, want the 2 that were live", revoked)
	}

	for _, token := range []string{"alice-laptop", "alice-phone"} {
		if f.sessionLives(t, token) {
			t.Errorf("%s survived the reset", token)
		}
	}
	if !f.sessionLives(t, "bob-laptop") {
		t.Error("Alice resetting her password signed Bob out")
	}

	// The already-dead row is left as it was found: revoked_at is the record of
	// when a session ended, and an expired session did not end now.
	if n := f.count(t, `select count(*) from web_sessions where id = $1::uuid and revoked_at is null`, stale.ID); n != 1 {
		t.Error("an already-expired session was stamped as revoked by the reset")
	}
	// The rows stay: they are the record that the sessions existed.
	if n := f.count(t, `select count(*) from web_sessions where learner_id = $1::uuid`, alice.ID); n != 3 {
		t.Errorf("expected all 3 of Alice's rows to remain, got %d", n)
	}
}

// TestRevokingEverySessionTwiceRevokesNothingTheSecondTime: the count is what
// gets logged against a reset, so it has to mean "sessions this call ended",
// not "rows that matched".
func TestRevokingEverySessionTwiceRevokesNothingTheSecondTime(t *testing.T) {
	f := newFixture(t)
	learner := f.learner(t, "carol")
	f.session(t, learner.ID, "carol-laptop", time.Now().Add(24*time.Hour))

	if n, err := f.store.RevokeAllForLearner(f.ctx, learner.ID); err != nil || n != 1 {
		t.Fatalf("first revoke: %d, %v", n, err)
	}
	if n, err := f.store.RevokeAllForLearner(f.ctx, learner.ID); err != nil || n != 0 {
		t.Fatalf("second revoke: %d, %v; an already-revoked session is not ended again", n, err)
	}
	// A Learner with no sessions at all is not an error either: a reset from a
	// browser that was never signed in is an ordinary reset.
	if n, err := f.store.RevokeAllForLearner(f.ctx, f.learner(t, "dave").ID); err != nil || n != 0 {
		t.Fatalf("revoking for a Learner with no sessions: %d, %v", n, err)
	}
}
