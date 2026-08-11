package identity_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/identity"
	"github.com/thekogo/learning-platform/backend/internal/identity/identitytest"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

// The password-reset path, which is the one place a credential is accepted from
// the browser's URL fragment rather than from a cookie. Everything here is
// about what makes such a token trustworthy, and what a reset must destroy.

const (
	learnerEmail = "learner@example.com"
	oldPassword  = "correct horse battery"
	newPassword  = "a much better passphrase"
)

type resetHarness struct {
	auth      *identity.Authenticator
	provider  *identitytest.Provider
	sessions  *identitytest.Sessions
	directory *identitytest.Directory
	recovery  *identitytest.Recovery
}

func newResetHarness(t *testing.T) resetHarness {
	t.Helper()
	rec := identitytest.NewRecovery(testIssuer)
	t.Cleanup(rec.Close)

	p := identitytest.NewProvider()
	s := identitytest.NewSessions()
	d := identitytest.NewDirectory()
	verifier := identity.NewJWTVerifier(identity.NewKeySet(rec.JWKSURL(), nil), testIssuer)
	return resetHarness{
		auth: identity.NewAuthenticator(verifier, p, d, s, identity.Options{
			MCPAudience:   testResource,
			SessionTTL:    time.Hour,
			RefreshLeeway: time.Minute,
		}),
		provider: p, sessions: s, directory: d, recovery: rec,
	}
}

// signUp registers the account and opens one browser session, as a Learner who
// is about to forget their password would have.
func (h resetHarness) signUp(t *testing.T) identity.SignedIn {
	t.Helper()
	out, err := h.auth.SignUp(context.Background(), learnerEmail, oldPassword, "test-agent")
	if err != nil {
		t.Fatalf("signing up: %v", err)
	}
	return out
}

func (h resetHarness) logIn(t *testing.T) identity.SignedIn {
	t.Helper()
	out, err := h.auth.LogIn(context.Background(), learnerEmail, oldPassword, "another-device")
	if err != nil {
		t.Fatalf("logging in: %v", err)
	}
	return out
}

// TestResettingThePasswordRevokesEveryExistingSession is the whole point of the
// endpoint. A password is reset because someone else may have the old one, so a
// reset that left the sessions opened with it alive would have changed nothing
// that mattered.
func TestResettingThePasswordRevokesEveryExistingSession(t *testing.T) {
	t.Parallel()

	h := newResetHarness(t)
	ctx := context.Background()
	first := h.signUp(t)
	second := h.logIn(t)
	learnerID := first.Caller.Learner.ID
	if second.Caller.Learner.ID != learnerID {
		t.Fatalf("the two sessions should belong to one Learner, got %s and %s", learnerID, second.Caller.Learner.ID)
	}

	token := h.recovery.Token(h.provider, learnerEmail)
	result, err := h.auth.ResetPassword(ctx, token, newPassword, "reset-device")
	if err != nil {
		t.Fatalf("resetting the password: %v", err)
	}

	if result.RevokedSessions != 2 {
		t.Errorf("both existing sessions should have been revoked, got %d", result.RevokedSessions)
	}
	for name, old := range map[string]identity.SignedIn{"the signup session": first, "the login session": second} {
		if _, err := h.auth.AuthenticateSession(ctx, old.CookieToken); err == nil {
			t.Errorf("%s still authenticates after a password reset", name)
		}
	}

	// The provider's own sessions go too: the refresh token behind the reset
	// link travelled through the browser's URL fragment.
	if len(h.provider.SignedOutEverywhere) != 1 {
		t.Errorf("the provider should have been asked to sign the account out everywhere, got %v", h.provider.SignedOutEverywhere)
	}

	// And the Learner is left signed in on the device that did the reset,
	// holding exactly one live session.
	if !result.SessionStarted || result.CookieToken == "" {
		t.Fatal("the reset should have opened a fresh session")
	}
	caller, err := h.auth.AuthenticateSession(ctx, result.CookieToken)
	if err != nil {
		t.Fatalf("the session minted by the reset does not authenticate: %v", err)
	}
	if caller.Learner.ID != learnerID {
		t.Errorf("the new session belongs to %s, want %s", caller.Learner.ID, learnerID)
	}
	if live := h.sessions.LiveFor(learnerID); live != 1 {
		t.Errorf("expected exactly one live session after the reset, got %d", live)
	}

	// The password really did change.
	if _, err := h.auth.LogIn(ctx, learnerEmail, oldPassword, ""); err == nil {
		t.Error("the old password still signs in")
	}
	if _, err := h.auth.LogIn(ctx, learnerEmail, newPassword, ""); err != nil {
		t.Errorf("the new password should sign in, got %v", err)
	}
}

// TestARegularLoginTokenCannotResetAPassword is the `amr` check. A token from
// an ordinary password sign-in carries the same issuer, the same audience and
// the same subject as a recovery token; the only thing that says it did not
// come out of an email is `amr`. Without this check, anyone holding a live
// session token could set a new password without knowing the old one.
func TestARegularLoginTokenCannotResetAPassword(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		amr  any
	}{
		{"a password sign-in", []any{map[string]any{"method": "password", "timestamp": time.Now().Unix()}}},
		{"a password sign-in with MFA", []any{
			map[string]any{"method": "password", "timestamp": time.Now().Unix()},
			map[string]any{"method": "mfa/totp", "timestamp": time.Now().Unix()},
		}},
		{"no amr claim at all", nil},
		{"an amr that is not a list", "otp"},
		{"an amr of empty objects", []any{map[string]any{}}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newResetHarness(t)
			h.signUp(t)

			claims := h.recovery.Claims(learnerEmail)
			if tc.amr == nil {
				delete(claims, "amr")
			} else {
				claims["amr"] = tc.amr
			}
			token := h.recovery.Sign(claims)
			h.provider.IssueRecoveryToken(token, learnerEmail)

			_, err := h.auth.ResetPassword(context.Background(), token, newPassword, "")
			if err == nil {
				t.Fatal("expected the token to be refused")
			}
			if got := apierr.From(err); got.Status != http.StatusUnauthorized {
				t.Fatalf("expected 401, got %d (%s)", got.Status, got.Message)
			}
			if len(h.provider.PasswordsSet) != 0 {
				t.Errorf("the password must not have been touched, got %v", h.provider.PasswordsSet)
			}
		})
	}
}

// TestAnAgentTokenCannotResetAPassword is the `aud` check. An Agent's OAuth
// token is genuine, signed by the same key, and would be accepted anywhere on
// /mcp — the audience is what keeps it out of the Learner's password.
func TestAnAgentTokenCannotResetAPassword(t *testing.T) {
	t.Parallel()

	h := newResetHarness(t)
	h.signUp(t)

	claims := h.recovery.Claims(learnerEmail)
	claims["aud"] = testResource
	claims["client_id"] = "agent-client"
	// Even with the recovery `amr` left in place: one wrong claim is enough.
	token := h.recovery.Sign(claims)
	h.provider.IssueRecoveryToken(token, learnerEmail)

	_, err := h.auth.ResetPassword(context.Background(), token, newPassword, "")
	if err == nil {
		t.Fatal("expected an Agent's token to be refused by the reset path")
	}
	if got := apierr.From(err); got.Status != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d (%s)", got.Status, got.Message)
	}
	if len(h.provider.PasswordsSet) != 0 {
		t.Errorf("the password must not have been touched, got %v", h.provider.PasswordsSet)
	}

	// The token is a real one: it authenticates on the Agent path, which is what
	// makes refusing it here a decision rather than an accident.
	if _, err := h.auth.AuthenticateAgent(context.Background(), "Bearer "+token); err != nil {
		t.Fatalf("this token should be a valid Agent token, got %v", err)
	}
}

// TestAnExpiredRecoveryTokenIsRejected: a reset link is good for an hour, and
// an hour is measured by us, not by whoever kept the email.
func TestAnExpiredRecoveryTokenIsRejected(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mutate func(jwt.MapClaims)
	}{
		{"expired an hour ago", func(c jwt.MapClaims) {
			c["exp"] = time.Now().Add(-time.Hour).Unix()
			c["iat"] = time.Now().Add(-2 * time.Hour).Unix()
		}},
		{"no expiry at all", func(c jwt.MapClaims) { delete(c, "exp") }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newResetHarness(t)
			h.signUp(t)

			claims := h.recovery.Claims(learnerEmail)
			tc.mutate(claims)
			token := h.recovery.Sign(claims)
			// The provider would still honour it; the expiry is caught here first.
			h.provider.IssueRecoveryToken(token, learnerEmail)

			_, err := h.auth.ResetPassword(context.Background(), token, newPassword, "")
			if err == nil {
				t.Fatal("expected the token to be refused")
			}
			if got := apierr.From(err); got.Status != http.StatusUnauthorized {
				t.Fatalf("expected 401, got %d (%s)", got.Status, got.Message)
			}
			if len(h.provider.PasswordsSet) != 0 {
				t.Errorf("the password must not have been touched, got %v", h.provider.PasswordsSet)
			}
		})
	}
}

// TestAWeakNewPasswordIsRejectedBeforeTheProviderIsCalled: the rule is the one
// signup and login already enforce, and it is applied before the account is
// touched — a password refused after the provider has been reached would leave
// the Learner guessing which of the two happened.
func TestAWeakNewPasswordIsRejectedBeforeTheProviderIsCalled(t *testing.T) {
	t.Parallel()

	for _, password := range []string{"", "short", "1234567"} {
		t.Run("password "+password, func(t *testing.T) {
			t.Parallel()
			h := newResetHarness(t)
			h.signUp(t)
			token := h.recovery.Token(h.provider, learnerEmail)

			_, err := h.auth.ResetPassword(context.Background(), token, password, "")
			if err == nil {
				t.Fatal("expected the password to be refused")
			}
			if got := apierr.From(err); got.Status != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d (%s)", got.Status, got.Message)
			}
			if len(h.provider.UserReads) != 0 || len(h.provider.PasswordsSet) != 0 {
				t.Errorf("the provider should not have been called at all: reads=%v sets=%v",
					h.provider.UserReads, h.provider.PasswordsSet)
			}
			if len(h.sessions.Revoked) != 0 {
				t.Error("a refused password must not end the Learner's sessions")
			}
		})
	}
}

// TestASupersededRecoveryLinkIsRefused is why the provider is asked before
// anything is changed: a token stays validly signed for its whole hour, and a
// signature cannot tell that a newer reset email has since replaced this one.
func TestASupersededRecoveryLinkIsRefused(t *testing.T) {
	t.Parallel()

	h := newResetHarness(t)
	h.signUp(t)
	token := h.recovery.Token(h.provider, learnerEmail)
	h.provider.SupersedeRecoveryToken(token)

	_, err := h.auth.ResetPassword(context.Background(), token, newPassword, "")
	if err == nil {
		t.Fatal("expected a superseded link to be refused")
	}
	if got := apierr.From(err); got.Status != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d (%s)", got.Status, got.Message)
	}
	if len(h.provider.PasswordsSet) != 0 {
		t.Errorf("the password must not have been touched, got %v", h.provider.PasswordsSet)
	}
	if len(h.sessions.Revoked) != 0 {
		t.Error("a refused reset must not end the Learner's sessions")
	}
}

// TestTheSessionAResetOpensCarriesItsOwnProviderTokens pins the ordering
// decision behind step 7. The global sign-out kills every provider session the
// account has, so the new session cannot be built from the recovery token: it
// is opened by signing in with the password just chosen, after the sign-out,
// and therefore owns a refresh token that outlives it.
func TestTheSessionAResetOpensCarriesItsOwnProviderTokens(t *testing.T) {
	t.Parallel()

	h := newResetHarness(t)
	signedIn := h.signUp(t)
	token := h.recovery.Token(h.provider, learnerEmail)

	result, err := h.auth.ResetPassword(context.Background(), token, newPassword, "reset-device")
	if err != nil {
		t.Fatalf("resetting the password: %v", err)
	}
	if !result.SessionStarted {
		t.Fatal("the reset should have opened a session")
	}

	var fresh store.WebSession
	for _, row := range h.sessions.Rows() {
		if row.ID != signedIn.Caller.SessionID {
			fresh = row
		}
	}
	if fresh.ID == "" {
		t.Fatal("no new session row was written")
	}
	if fresh.ProviderAccessToken == token {
		t.Error("the new session stores the recovery token, which the global sign-out has already killed")
	}
	if fresh.ProviderRefreshToken == "" {
		t.Error("the new session has no refresh token, so it cannot survive the provider's expiry")
	}
	// It is the transparent refresh that would break first, so prove it works.
	h.sessions.SetProviderExpiry(fresh.ID, time.Now())
	if _, err := h.auth.AuthenticateSession(context.Background(), result.CookieToken); err != nil {
		t.Errorf("the reset's session could not be refreshed: %v", err)
	}
}

// TestAPasswordThatChangedIsNotReportedAsAFailure: once the provider has
// accepted the new password there is no going back, and a provider that will
// not then sign the Learner in — rate limiting, a project demanding a confirmed
// email — must not be turned into "the reset did not work". The link is spent
// by that point, so telling them to use it again would be a dead end.
func TestAPasswordThatChangedIsNotReportedAsAFailure(t *testing.T) {
	t.Parallel()

	h := newResetHarness(t)
	old := h.signUp(t)
	token := h.recovery.Token(h.provider, learnerEmail)
	h.provider.SignInFails = true

	result, err := h.auth.ResetPassword(context.Background(), token, newPassword, "")
	if err != nil {
		t.Fatalf("a reset the provider accepted must not be reported as an error: %v", err)
	}
	if result.SessionStarted || result.CookieToken != "" {
		t.Error("no session could be opened, and none should be claimed")
	}
	if result.Learner.ID == "" {
		t.Error("the reset should still name the Learner")
	}
	if len(h.provider.PasswordsSet) != 1 || h.provider.PasswordsSet[0].Password != newPassword {
		t.Errorf("the password should have been set once, got %v", h.provider.PasswordsSet)
	}
	if result.RevokedSessions != 1 {
		t.Errorf("the existing session should still have been revoked, got %d", result.RevokedSessions)
	}
	if _, err := h.auth.AuthenticateSession(context.Background(), old.CookieToken); err == nil {
		t.Error("the old session survived a reset that changed the password")
	}
}
