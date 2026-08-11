// Package identity turns a credential into a Learner id.
//
// Three credentials reach this platform and they arrive by different doors:
//
//   - the browser sends an opaque `lp_session` cookie this backend minted, and
//     the identity provider's tokens for that session stay in web_sessions;
//   - an Agent sends an OAuth 2.1 access token Supabase minted, validated
//     against JWKS with its `aud` checked;
//   - a browser resetting a password sends the recovery token out of the URL
//     fragment the provider's reset link redirects to, validated against the
//     same JWKS with a different `aud` and an `amr` that proves it came from an
//     email (ResetPassword).
//
// Both funnel through this package and nowhere else. Supabase's OAuth server
// is in beta (ADR-0004, phase-0-findings), so the exit path has to stay short:
// replacing the authorization server means replacing this package's Provider
// and TokenVerifier, and nothing else. No other package reads a JWT, mints a
// session token, or looks up learners.auth_subject.
package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

// A LearnerDirectory maps an identity-provider subject onto a Learner,
// creating the Learner on first sight.
type LearnerDirectory interface {
	EnsureLearner(ctx context.Context, authSubject, email string) (domain.Learner, error)
	GetLearner(ctx context.Context, learnerID string) (domain.Learner, error)
	// TouchAgent records that the Learner's Agent was seen, and under what
	// client name if the Agent announced one.
	TouchAgent(ctx context.Context, learnerID, clientName string) error
}

// A SessionStore persists browser sessions.
type SessionStore interface {
	CreateWebSession(ctx context.Context, learnerID string, tokenHash []byte, access, refresh string, providerExpiresAt, expiresAt time.Time, userAgent string) (store.WebSession, error)
	WebSessionByTokenHash(ctx context.Context, tokenHash []byte) (store.WebSession, error)
	UpdateProviderTokens(ctx context.Context, sessionID, access, refresh string, providerExpiresAt time.Time) error
	TouchWebSession(ctx context.Context, sessionID string) error
	RevokeWebSession(ctx context.Context, sessionID string) error
	// RevokeAllForLearner ends every live session a Learner has and reports how
	// many it ended. A password reset uses it: the point of resetting a password
	// is that the sessions opened with the old one stop working.
	RevokeAllForLearner(ctx context.Context, learnerID string) (int, error)
}

// Caller is an authenticated Learner plus how they arrived.
type Caller struct {
	Learner domain.Learner
	// ViaAgent is true when the credential was an Agent's OAuth access token
	// rather than a browser session.
	ViaAgent bool
	// SessionID is the web_sessions row backing a browser call. Empty for an
	// Agent.
	SessionID string
	// ProviderAccessToken is the identity provider's token for this browser
	// session, already refreshed if it was close to expiring. It is here so
	// that a handler acting *as the Learner* against the provider — only the
	// consent screen does — cannot end up sending an expired one.
	//
	// It never leaves the server (ADR-0004, amended): nothing that serialises a
	// response reads this field.
	ProviderAccessToken string
}

// An Authenticator owns every path from a credential to a Learner.
type Authenticator struct {
	verifier      TokenVerifier
	provider      Provider
	directory     LearnerDirectory
	sessions      SessionStore
	mcpAudience   string
	sessionTTL    time.Duration
	refreshLeeway time.Duration
}

// Options configures an Authenticator.
type Options struct {
	// MCPAudience is the `aud` an Agent's token must carry: the MCP endpoint
	// URL, stamped by a Custom Access Token Hook (phase-0-findings, spike 1).
	// Empty skips the check, which is only appropriate before there is a live
	// project.
	MCPAudience string
	// SessionTTL is how long a browser session lives before the Learner must
	// sign in again.
	SessionTTL time.Duration
	// RefreshLeeway is how close to provider_expires_at the middleware
	// refreshes the identity provider's tokens.
	RefreshLeeway time.Duration
}

// NewAuthenticator wires the pieces together.
func NewAuthenticator(v TokenVerifier, p Provider, d LearnerDirectory, s SessionStore, opts Options) *Authenticator {
	if opts.SessionTTL <= 0 {
		opts.SessionTTL = 30 * 24 * time.Hour
	}
	if opts.RefreshLeeway <= 0 {
		opts.RefreshLeeway = 2 * time.Minute
	}
	return &Authenticator{
		verifier: v, provider: p, directory: d, sessions: s,
		mcpAudience:   opts.MCPAudience,
		sessionTTL:    opts.SessionTTL,
		refreshLeeway: opts.RefreshLeeway,
	}
}

// ---------------------------------------------------------------- browser

// SignedIn is the result of a signup or login: the Learner, and the opaque
// token to put in the cookie.
type SignedIn struct {
	Caller Caller
	// CookieToken is the value the browser holds. It is returned exactly once,
	// here — only its SHA-256 is stored.
	CookieToken string
	// SessionStarted is false when the provider registered the account but
	// issued no session, which happens when the project requires email
	// confirmation. Phase 1 assumes it does not.
	SessionStarted bool
}

// SignUp registers a person with the identity provider and creates their
// Learner row. When the provider issues a session, the person is signed in
// immediately.
func (a *Authenticator) SignUp(ctx context.Context, email, password, userAgent string) (SignedIn, error) {
	if err := checkCredentials(email, password); err != nil {
		return SignedIn{}, err
	}
	session, err := a.provider.SignUp(ctx, email, password)
	if err != nil {
		return SignedIn{}, err
	}
	if session.User.ID == "" {
		return SignedIn{}, apierr.Unavailable("The identity provider accepted the signup but returned no account id.")
	}

	learner, err := a.directory.EnsureLearner(ctx, session.User.ID, orEmail(session.User.Email, email))
	if err != nil {
		return SignedIn{}, err
	}
	if session.AccessToken == "" {
		return SignedIn{Caller: Caller{Learner: learner}}, nil
	}
	return a.startSession(ctx, learner, session, userAgent)
}

// LogIn exchanges an email and password for a browser session.
func (a *Authenticator) LogIn(ctx context.Context, email, password, userAgent string) (SignedIn, error) {
	if err := checkCredentials(email, password); err != nil {
		return SignedIn{}, err
	}
	session, err := a.provider.SignIn(ctx, email, password)
	if err != nil {
		return SignedIn{}, err
	}
	if session.AccessToken == "" || session.User.ID == "" {
		return SignedIn{}, apierr.Unauthenticated("That email and password did not match an account.")
	}
	learner, err := a.directory.EnsureLearner(ctx, session.User.ID, orEmail(session.User.Email, email))
	if err != nil {
		return SignedIn{}, err
	}
	return a.startSession(ctx, learner, session, userAgent)
}

func (a *Authenticator) startSession(ctx context.Context, learner domain.Learner, session ProviderSession, userAgent string) (SignedIn, error) {
	token, hash, err := newSessionToken()
	if err != nil {
		return SignedIn{}, apierr.Internal(err)
	}
	providerExpiry := session.ExpiresAt
	if providerExpiry.IsZero() {
		providerExpiry = time.Now().Add(time.Hour)
	}
	ws, err := a.sessions.CreateWebSession(ctx, learner.ID, hash,
		session.AccessToken, session.RefreshToken, providerExpiry,
		time.Now().Add(a.sessionTTL), userAgent)
	if err != nil {
		return SignedIn{}, err
	}
	return SignedIn{
		Caller: Caller{
			Learner:             learner,
			SessionID:           ws.ID,
			ProviderAccessToken: ws.ProviderAccessToken,
		},
		CookieToken:    token,
		SessionStarted: true,
	}, nil
}

// LogOut revokes a browser session, and the provider's session behind it.
// An unknown token is not an error: logging out twice is not a failure.
func (a *Authenticator) LogOut(ctx context.Context, cookieToken string) error {
	if cookieToken == "" {
		return nil
	}
	ws, err := a.sessions.WebSessionByTokenHash(ctx, hashToken(cookieToken))
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := a.sessions.RevokeWebSession(ctx, ws.ID); err != nil {
		return err
	}
	// Best effort: our session is already gone, and a provider that is down
	// must not keep the Learner signed in here.
	_ = a.provider.SignOut(ctx, ws.ProviderAccessToken)
	return nil
}

// AuthenticateSession resolves the browser's opaque cookie token.
//
// The identity provider's tokens are refreshed here when they are close to
// expiring, transparently: the frontend never sees a refresh and there is no
// refresh endpoint.
func (a *Authenticator) AuthenticateSession(ctx context.Context, cookieToken string) (Caller, error) {
	if strings.TrimSpace(cookieToken) == "" {
		return Caller{}, apierr.Unauthenticated("Not signed in.")
	}
	ws, err := a.sessions.WebSessionByTokenHash(ctx, hashToken(cookieToken))
	if errors.Is(err, store.ErrNotFound) {
		return Caller{}, apierr.Unauthenticated("That session has expired or been signed out. Sign in again.")
	}
	if err != nil {
		return Caller{}, err
	}

	if time.Until(ws.ProviderExpiresAt) <= a.refreshLeeway {
		refreshed, rerr := a.provider.Refresh(ctx, ws.ProviderRefreshToken)
		if rerr != nil || refreshed.AccessToken == "" {
			// The provider will not renew this session, so neither will we.
			_ = a.sessions.RevokeWebSession(ctx, ws.ID)
			return Caller{}, apierr.Unauthenticated("That session could not be renewed. Sign in again.")
		}
		expiry := refreshed.ExpiresAt
		if expiry.IsZero() {
			expiry = time.Now().Add(time.Hour)
		}
		if err := a.sessions.UpdateProviderTokens(ctx, ws.ID, refreshed.AccessToken, refreshed.RefreshToken, expiry); err != nil {
			return Caller{}, err
		}
		// The row in hand is now stale, and it is what the Caller carries: a
		// consent call made with the token we just replaced would fail at the
		// provider for no reason the Learner could act on.
		ws.ProviderAccessToken = refreshed.AccessToken
	}

	if err := a.sessions.TouchWebSession(ctx, ws.ID); err != nil {
		return Caller{}, err
	}

	// The session already names the Learner, so this is a read, not an upsert.
	learner, err := a.directory.GetLearner(ctx, ws.LearnerID)
	if errors.Is(err, store.ErrNotFound) {
		return Caller{}, apierr.Unauthenticated("That session belongs to a Learner that no longer exists.")
	}
	if err != nil {
		return Caller{}, err
	}
	return Caller{
		Learner:             learner,
		SessionID:           ws.ID,
		ProviderAccessToken: ws.ProviderAccessToken,
	}, nil
}

// ------------------------------------------------------- password recovery

// A PasswordReset is the outcome of spending a recovery link.
//
// The password is changed by the time any of this is filled in, so a reset that
// could not re-open a session is still a reset: SessionStarted says which
// happened, and the field the caller must not confuse with success.
type PasswordReset struct {
	Learner domain.Learner
	// CookieToken is the fresh `lp_session` value, empty when no new session was
	// opened.
	CookieToken    string
	SessionStarted bool
	// RevokedSessions is how many browser sessions the reset ended. It is
	// logged, not serialised.
	RevokedSessions int
	// ProviderSignOutFailed records that the provider would not revoke its own
	// sessions. The reset stands; the refresh token that travelled through the
	// browser may not have died with it, which is worth a log line.
	ProviderSignOutFailed bool
}

// ResetPassword spends the token behind a password-reset email link.
//
// The token arrives from the browser, which got it out of the URL fragment the
// provider's recovery link redirects to. So it is treated as hostile until
// three separate things agree: it verifies against the provider's JWKS, it
// carries the marks of a token minted from an email link rather than from a
// password sign-in, and the provider still honours it.
//
// The last of those cannot be skipped. A recovery token verifies locally for a
// full hour after it was issued, and its signature stays good even after a
// newer reset link has superseded it — only the provider knows which link is
// the live one, so it is asked before anything is changed.
func (a *Authenticator) ResetPassword(ctx context.Context, recoveryToken, newPassword, userAgent string) (PasswordReset, error) {
	if a.verifier == nil {
		return PasswordReset{}, apierr.Unavailable(
			"Password reset is not configured on this server: JWKS_URL is unset, so a reset token cannot be validated.")
	}
	if strings.TrimSpace(recoveryToken) == "" {
		return PasswordReset{}, apierr.BadRequest(
			"This request needs the `access_token` the reset link put in the page's URL fragment.")
	}

	claims, err := a.verifier.VerifyRecovery(ctx, recoveryToken)
	if err != nil {
		return PasswordReset{}, err
	}
	if claims.Subject == "" {
		return PasswordReset{}, apierr.Unauthenticated(
			"That reset token carries no `sub` claim, so it cannot identify an account.")
	}
	// Before the provider hears about it: a password we would refuse anyway is
	// not worth a round trip, and rejecting it after the account has been
	// touched would be worse than rejecting it now.
	if err := checkPassword(newPassword); err != nil {
		return PasswordReset{}, err
	}

	user, err := a.provider.CurrentUser(ctx, recoveryToken)
	if err != nil {
		return PasswordReset{}, err
	}
	// The token said who it was for and so did the provider. They agreeing is
	// what lets the Learner be resolved from `sub` further down.
	if user.ID != claims.Subject {
		return PasswordReset{}, apierr.Unauthenticated(
			"That reset token does not match the account the identity provider says it belongs to.")
	}
	email := orEmail(user.Email, claims.Email)

	if err := a.provider.SetPassword(ctx, recoveryToken, newPassword); err != nil {
		return PasswordReset{}, err
	}

	// Past this line the password has changed and the link is spent, so what a
	// failure means changes with it. The two steps that finish the *reset* —
	// finding the Learner and ending their sessions — still fail loudly, because
	// a reset that left the old sessions running has not done the thing it is
	// for. Everything after them is about opening a new session, which is a
	// convenience, and is allowed to fail quietly.
	out := PasswordReset{}
	learner, err := a.directory.EnsureLearner(ctx, claims.Subject, email)
	if err != nil {
		return PasswordReset{}, err
	}
	out.Learner = learner

	revoked, err := a.sessions.RevokeAllForLearner(ctx, learner.ID)
	if err != nil {
		return PasswordReset{}, err
	}
	out.RevokedSessions = revoked

	// Best effort, and deliberately before the new session is opened: a global
	// sign-out kills every provider session this account has, so one opened
	// first would be killed along with the rest.
	if err := a.provider.SignOutEverywhere(ctx, recoveryToken); err != nil {
		out.ProviderSignOutFailed = true
	}

	// The new password is the credential now, so it is what the new session is
	// opened with. Signing in here rather than reusing the recovery token is
	// what makes the session an ordinary one: it owns a refresh token the
	// global sign-out did not revoke, and the transparent refresh in
	// AuthenticateSession keeps working.
	//
	// A provider that will not sign the Learner in — rate limiting, or a project
	// that demands a confirmed email — leaves them with a changed password and
	// no session, which is the truth and is said as such.
	session, err := a.provider.SignIn(ctx, email, newPassword)
	if err != nil || session.AccessToken == "" {
		return out, nil
	}
	signedIn, err := a.startSession(ctx, learner, session, userAgent)
	if err != nil {
		return out, nil
	}
	out.CookieToken = signedIn.CookieToken
	out.SessionStarted = true
	return out, nil
}

// ---------------------------------------------------------------- consent

// AuthorizationDetails describes the Agent authorization a Learner has been
// sent to the consent screen to answer.
//
// It lives in this package because the credential it needs is the session's,
// not the Learner's id: the provider binds an authorization request to
// whoever's bearer token asks about it, and that token exists only in the
// web_sessions row resolved above.
func (a *Authenticator) AuthorizationDetails(ctx context.Context, caller Caller, authorizationID string) (AuthorizationRequest, error) {
	token, id, err := consentCredential(caller, authorizationID)
	if err != nil {
		return AuthorizationRequest{}, err
	}
	return a.provider.AuthorizationDetails(ctx, token, id)
}

// DecideAuthorization records the Learner's answer and returns where the
// browser goes next. Denial returns a redirect just as approval does.
func (a *Authenticator) DecideAuthorization(ctx context.Context, caller Caller, authorizationID string, decision Decision) (string, error) {
	token, id, err := consentCredential(caller, authorizationID)
	if err != nil {
		return "", err
	}
	return a.provider.DecideAuthorization(ctx, token, id, decision)
}

// consentCredential checks both halves of a consent call before the provider
// is reached: the Learner's own access token, and an id that is an id.
//
// An Agent's token is refused here as well as at the route, because an Agent
// able to reach these two calls could approve itself.
func consentCredential(c Caller, authorizationID string) (token, id string, err error) {
	if c.ViaAgent || c.SessionID == "" || c.ProviderAccessToken == "" {
		return "", "", apierr.Unauthenticated("Not signed in.")
	}
	id = strings.TrimSpace(authorizationID)
	if id == "" {
		return "", "", apierr.BadRequest(
			"This page needs the `authorization_id` the identity provider put in the link that sent the Learner here.")
	}
	// A junk id would otherwise become a path segment in a URL built for the
	// provider, and come back as a puzzling error from somewhere else.
	//
	// Not a UUID check, which is what this was first written as. Supabase mints
	// these as 32 characters of lowercase base32 — measured against the live
	// project, by running an authorization request — so demanding a UUID
	// rejected every real request before it reached the provider. What is
	// actually needed is that the id cannot escape its path segment, so the
	// rule is the URL-unreserved set and a sane length, and nothing about shape.
	if !isOpaqueID(id) {
		return "", "", apierr.BadRequest(
			"`authorization_id` is not one the identity provider would have issued.")
	}
	return c.ProviderAccessToken, id, nil
}

// maxOpaqueIDLength is generous: the provider's ids are 32 characters, and the
// point of the bound is only to refuse something that was never an id.
const maxOpaqueIDLength = 128

// isOpaqueID reports whether s is safe to place in a URL path without meaning
// anything else — RFC 3986's unreserved set, which no provider id needs to
// exceed and which contains no separator, no `.` run, and no escape.
func isOpaqueID(s string) bool {
	if len(s) > maxOpaqueIDLength {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.', r == '~':
		default:
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------- agent

// AuthenticateAgent resolves an Agent's OAuth access token.
func (a *Authenticator) AuthenticateAgent(ctx context.Context, bearer string) (Caller, error) {
	token := strings.TrimSpace(bearer)
	if lower := strings.ToLower(token); strings.HasPrefix(lower, "bearer ") {
		token = strings.TrimSpace(token[len("bearer "):])
	}
	if token == "" {
		return Caller{}, apierr.Unauthenticated("No bearer token. Send `Authorization: Bearer <token>`.")
	}

	claims, err := a.verifier.Verify(ctx, token, a.mcpAudience)
	if err != nil {
		var apiErr *apierr.Error
		if errors.As(err, &apiErr) {
			return Caller{}, apiErr
		}
		return Caller{}, apierr.Unauthenticated("The bearer token could not be validated: " + err.Error())
	}
	if claims.Subject == "" {
		return Caller{}, apierr.Unauthenticated("The bearer token carries no `sub` claim, so it cannot identify a Learner.")
	}

	learner, err := a.directory.EnsureLearner(ctx, claims.Subject, claims.Email)
	if err != nil {
		return Caller{}, err
	}
	return Caller{Learner: learner, ViaAgent: true}, nil
}

// SeenAgent records an Agent connection against the Learner.
func (a *Authenticator) SeenAgent(ctx context.Context, learnerID, clientName string) error {
	return a.directory.TouchAgent(ctx, learnerID, clientName)
}

// ---------------------------------------------------------------- helpers

func checkCredentials(email, password string) error {
	email = strings.TrimSpace(email)
	if email == "" || !strings.Contains(email, "@") {
		return apierr.BadRequest("Enter an email address.")
	}
	return checkPassword(password)
}

// checkPassword is the half of checkCredentials a password reset can use: it
// has a token rather than an email, and the rule a new password must meet is
// the same rule a first one does.
func checkPassword(password string) error {
	if len(password) < 8 {
		return apierr.BadRequest("Choose a password of at least 8 characters.")
	}
	return nil
}

func orEmail(providerEmail, submitted string) string {
	if providerEmail != "" {
		return providerEmail
	}
	return strings.TrimSpace(submitted)
}

// newSessionToken mints the opaque value the browser holds, and the hash that
// is all the database ever sees.
func newSessionToken() (token string, hash []byte, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	return token, hashToken(token), nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
