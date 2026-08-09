package identity_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/identity"
	"github.com/thekogo/learning-platform/backend/internal/identity/identitytest"
)

type harness struct {
	auth      *identity.Authenticator
	provider  *identitytest.Provider
	sessions  *identitytest.Sessions
	directory *identitytest.Directory
}

func newHarness(t *testing.T) harness {
	t.Helper()
	p := identitytest.NewProvider()
	s := identitytest.NewSessions()
	d := identitytest.NewDirectory()
	return harness{
		auth: identity.NewAuthenticator(nil, p, d, s, identity.Options{
			SessionTTL:    time.Hour,
			RefreshLeeway: time.Minute,
		}),
		provider: p, sessions: s, directory: d,
	}
}

func (h harness) signUp(t *testing.T) identity.SignedIn {
	t.Helper()
	out, err := h.auth.SignUp(context.Background(), "learner@example.com", "correct horse battery", "test-agent")
	if err != nil {
		t.Fatalf("signing up: %v", err)
	}
	return out
}

// TestSessionTokenIsStoredHashed is the whole point of token_hash: a database
// leak must not be a session leak.
func TestSessionTokenIsStoredHashed(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	signedIn := h.signUp(t)

	if signedIn.CookieToken == "" {
		t.Fatal("no cookie token was minted")
	}
	want := sha256.Sum256([]byte(signedIn.CookieToken))
	stored := h.sessions.StoredTokenHashes()
	if len(stored) != 1 {
		t.Fatalf("expected one stored session, got %d", len(stored))
	}
	if stored[0] == signedIn.CookieToken {
		t.Fatal("the cookie value itself was stored; it must be hashed")
	}
	if stored[0] != hex.EncodeToString(want[:]) {
		t.Fatalf("stored value is not the SHA-256 of the cookie token: got %s", stored[0])
	}
}

// TestProviderTokensStayServerSide guards the amended ADR-0004: the browser
// holds an opaque id and nothing else.
func TestProviderTokensStayServerSide(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	signedIn := h.signUp(t)

	rows := h.sessions.Rows()
	if len(rows) != 1 {
		t.Fatalf("expected one session row, got %d", len(rows))
	}
	if rows[0].ProviderAccessToken == "" || rows[0].ProviderRefreshToken == "" {
		t.Fatal("the provider's tokens should be kept in the session row")
	}
	if signedIn.CookieToken == rows[0].ProviderAccessToken || signedIn.CookieToken == rows[0].ProviderRefreshToken {
		t.Fatal("the cookie must not carry a provider token")
	}
}

func TestAuthenticateSessionResolvesTheLearner(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	signedIn := h.signUp(t)

	caller, err := h.auth.AuthenticateSession(context.Background(), signedIn.CookieToken)
	if err != nil {
		t.Fatalf("authenticating: %v", err)
	}
	if caller.Learner.ID != signedIn.Caller.Learner.ID {
		t.Fatalf("resolved learner %q, want %q", caller.Learner.ID, signedIn.Caller.Learner.ID)
	}
	if caller.ViaAgent {
		t.Error("a browser session is not an Agent")
	}
}

func TestAuthenticateSessionRejectsBadCredentials(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		token func(h harness, signedIn identity.SignedIn) string
	}{
		{"no cookie at all", func(harness, identity.SignedIn) string { return "" }},
		{"a token that was never issued", func(harness, identity.SignedIn) string { return "not-a-real-token" }},
		{"a revoked session", func(h harness, s identity.SignedIn) string {
			if err := h.auth.LogOut(context.Background(), s.CookieToken); err != nil {
				panic(err)
			}
			return s.CookieToken
		}},
		{"an expired session", func(h harness, s identity.SignedIn) string {
			h.sessions.Expire(s.Caller.SessionID)
			return s.CookieToken
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			signedIn := h.signUp(t)

			_, err := h.auth.AuthenticateSession(context.Background(), tc.token(h, signedIn))
			if err == nil {
				t.Fatal("expected the session to be refused")
			}
			if got := apierr.From(err); got.Status != http.StatusUnauthorized {
				t.Fatalf("expected 401, got %d (%s)", got.Status, got.Message)
			}
		})
	}
}

// TestProviderTokensRefreshTransparently: there is no refresh endpoint, so the
// middleware has to do it or the session dies at the provider's expiry rather
// than ours.
func TestProviderTokensRefreshTransparently(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	signedIn := h.signUp(t)
	before := h.sessions.Rows()[0].ProviderAccessToken

	h.sessions.SetProviderExpiry(signedIn.Caller.SessionID, time.Now().Add(10*time.Second))

	if _, err := h.auth.AuthenticateSession(context.Background(), signedIn.CookieToken); err != nil {
		t.Fatalf("authenticating: %v", err)
	}
	if h.provider.Refreshes != 1 {
		t.Fatalf("expected exactly one refresh, got %d", h.provider.Refreshes)
	}
	after := h.sessions.Rows()[0]
	if after.ProviderAccessToken == before {
		t.Error("the refreshed access token was not stored")
	}
	if !after.ProviderExpiresAt.After(time.Now().Add(30 * time.Minute)) {
		t.Errorf("provider expiry was not moved forward: %v", after.ProviderExpiresAt)
	}
}

func TestSessionIsRevokedWhenTheProviderWillNotRenewIt(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	signedIn := h.signUp(t)
	h.sessions.SetProviderExpiry(signedIn.Caller.SessionID, time.Now().Add(time.Second))
	h.provider.RefreshFails = true

	_, err := h.auth.AuthenticateSession(context.Background(), signedIn.CookieToken)
	if err == nil {
		t.Fatal("expected the session to be refused")
	}
	if got := apierr.From(err); got.Status != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", got.Status)
	}
	if len(h.sessions.Revoked) != 1 {
		t.Fatalf("a session the provider will not renew must be revoked, revoked=%v", h.sessions.Revoked)
	}
}

func TestLogOutRevokesBothSides(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	signedIn := h.signUp(t)

	if err := h.auth.LogOut(context.Background(), signedIn.CookieToken); err != nil {
		t.Fatalf("logging out: %v", err)
	}
	if len(h.sessions.Revoked) != 1 {
		t.Errorf("our own session should be revoked, got %v", h.sessions.Revoked)
	}
	if len(h.provider.SignedOut) != 1 {
		t.Errorf("the provider's session should be revoked too, got %v", h.provider.SignedOut)
	}
	// Logging out twice is not a failure.
	if err := h.auth.LogOut(context.Background(), signedIn.CookieToken); err != nil {
		t.Errorf("logging out twice should be harmless, got %v", err)
	}
}

func TestLogInRejectsWrongPassword(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.signUp(t)

	_, err := h.auth.LogIn(context.Background(), "learner@example.com", "wrong password!", "")
	if err == nil {
		t.Fatal("expected sign-in to fail")
	}
	if len(h.sessions.Rows()) != 1 {
		t.Fatalf("a failed sign-in must not create a session, rows=%d", len(h.sessions.Rows()))
	}
}

func TestCredentialsAreCheckedBeforeTheProviderIsCalled(t *testing.T) {
	t.Parallel()

	tests := []struct{ name, email, password string }{
		{"no email", "", "correct horse battery"},
		{"not an email", "learner", "correct horse battery"},
		{"password too short", "learner@example.com", "short"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			if _, err := h.auth.SignUp(context.Background(), tc.email, tc.password, ""); err == nil {
				t.Fatal("expected the credentials to be refused")
			}
			if len(h.provider.Accounts) != 0 {
				t.Error("the provider should not have been called")
			}
		})
	}
}
