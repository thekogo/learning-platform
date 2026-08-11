package identity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
)

// ProviderUser is the identity-provider's record of a person.
type ProviderUser struct {
	ID    string
	Email string
}

// ProviderSession is a set of identity-provider tokens. They are stored in
// web_sessions and never sent to the browser.
type ProviderSession struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
	User         ProviderUser
}

// A Decision is the Learner's answer on the consent screen. The two values are
// what the contract puts on the wire and what goes upstream as `action`.
type Decision string

// The only two answers there are. Denial is a normal one, not an error.
const (
	DecisionApprove Decision = "approve"
	DecisionDeny    Decision = "deny"
)

// ParseDecision reads the contract's `decision` field. Anything else is a bad
// request rather than a silent deny: guessing which way a Learner meant to
// answer a consent screen is not a thing to do.
func ParseDecision(raw string) (Decision, error) {
	switch d := Decision(strings.TrimSpace(raw)); d {
	case DecisionApprove, DecisionDeny:
		return d, nil
	}
	return "", apierr.BadRequest(`"decision" must be "approve" or "deny".`)
}

// An AuthorizationRequest is what an Agent has asked to be allowed to do, as
// the provider's OAuth server describes it. It is the whole content of the
// consent screen — the one place a Learner decides whether an Agent may act as
// them — so every field on it is something they are being asked to trust.
type AuthorizationRequest struct {
	AuthorizationID string
	ClientName      string
	RedirectURI     string
	// Scopes is the provider's space-separated `scope` split on spaces. It is
	// often empty: Supabase's OAuth server has no scope management yet, so
	// tokens carry full user privileges (phase-0-findings). The screen says
	// that rather than implying it.
	Scopes []string
	// AlreadyApproved reports that this Learner has consented to this client
	// before, so there is nothing left to ask and RedirectURL is where the
	// browser goes.
	AlreadyApproved bool
	RedirectURL     string
}

// A Provider is the identity provider's REST surface, proxied server-side:
// the password endpoints, and the OAuth server's consent endpoints behind the
// screen the Learner approves an Agent on. Identity belongs to the provider —
// the Agent's OAuth consent flow authenticates against the same user store, so
// a Go-owned password table would produce two accounts for one person
// (ADR-0004, amended). Go owns the channel, not the identity.
type Provider interface {
	SignUp(ctx context.Context, email, password string) (ProviderSession, error)
	SignIn(ctx context.Context, email, password string) (ProviderSession, error)
	Refresh(ctx context.Context, refreshToken string) (ProviderSession, error)
	SignOut(ctx context.Context, accessToken string) error

	// The recovery trio acts as the person a recovery token names, so all three
	// take that token rather than the anon key.
	//
	// CurrentUser is not a convenience: a recovery token verifies locally for a
	// full hour, and a signature says nothing about whether the session behind
	// it has since been revoked — by a newer reset link, or by a sign-out. Only
	// the provider knows that, so it is asked.
	CurrentUser(ctx context.Context, accessToken string) (ProviderUser, error)
	SetPassword(ctx context.Context, accessToken, password string) error
	// SignOutEverywhere revokes every session the account has, not only the one
	// this token belongs to. A reset link travels through the browser's URL
	// fragment, so the refresh token it arrived with has to die with it.
	SignOutEverywhere(ctx context.Context, accessToken string) error

	// The consent pair takes the *Learner's* access token, never the anon key:
	// the provider binds an authorization request to whoever's bearer token
	// asks about it, and refuses the key outright (phase-0-findings).
	AuthorizationDetails(ctx context.Context, accessToken, authorizationID string) (AuthorizationRequest, error)
	DecideAuthorization(ctx context.Context, accessToken, authorizationID string, decision Decision) (string, error)
}

// SupabaseAuth talks to Supabase Auth's REST API by hand.
//
// Deliberately not a Supabase client library: ADR-0004 makes portability a
// standing constraint, and a handful of HTTP calls are a smaller hostage than a
// dependency. Replacing the provider means replacing this type.
type SupabaseAuth struct {
	baseURL string
	anonKey string
	client  *http.Client
}

// NewSupabaseAuth returns a Provider for the project at baseURL.
func NewSupabaseAuth(baseURL, anonKey string, client *http.Client) *SupabaseAuth {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &SupabaseAuth{baseURL: baseURL, anonKey: anonKey, client: client}
}

// ErrProviderUnconfigured reports a backend started without SUPABASE_URL.
var ErrProviderUnconfigured = apierr.Unavailable(
	"Sign-in is not configured on this server: SUPABASE_URL and SUPABASE_ANON_KEY are unset.")

type supabaseSession struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	ExpiresAt    int64  `json:"expires_at"`
	User         *struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"user"`
	// Present on the signup response when no session is issued, because the
	// project requires email confirmation.
	ID    string `json:"id"`
	Email string `json:"email"`
}

func (s supabaseSession) toProviderSession() ProviderSession {
	out := ProviderSession{AccessToken: s.AccessToken, RefreshToken: s.RefreshToken}
	switch {
	case s.ExpiresAt > 0:
		out.ExpiresAt = time.Unix(s.ExpiresAt, 0).UTC()
	case s.ExpiresIn > 0:
		out.ExpiresAt = time.Now().Add(time.Duration(s.ExpiresIn) * time.Second).UTC()
	}
	if s.User != nil {
		out.User = ProviderUser{ID: s.User.ID, Email: s.User.Email}
	} else if s.ID != "" {
		out.User = ProviderUser{ID: s.ID, Email: s.Email}
	}
	return out
}

// SignUp registers a new person with the identity provider.
func (s *SupabaseAuth) SignUp(ctx context.Context, email, password string) (ProviderSession, error) {
	var out supabaseSession
	if err := s.post(ctx, "/auth/v1/signup", "", map[string]string{"email": email, "password": password}, &out); err != nil {
		return ProviderSession{}, err
	}
	return out.toProviderSession(), nil
}

// SignIn exchanges an email and password for provider tokens.
func (s *SupabaseAuth) SignIn(ctx context.Context, email, password string) (ProviderSession, error) {
	var out supabaseSession
	if err := s.post(ctx, "/auth/v1/token?grant_type=password", "", map[string]string{"email": email, "password": password}, &out); err != nil {
		return ProviderSession{}, err
	}
	return out.toProviderSession(), nil
}

// Refresh exchanges a refresh token for a fresh pair.
func (s *SupabaseAuth) Refresh(ctx context.Context, refreshToken string) (ProviderSession, error) {
	var out supabaseSession
	if err := s.post(ctx, "/auth/v1/token?grant_type=refresh_token", "", map[string]string{"refresh_token": refreshToken}, &out); err != nil {
		return ProviderSession{}, err
	}
	return out.toProviderSession(), nil
}

// SignOut revokes the provider's own session for an access token.
func (s *SupabaseAuth) SignOut(ctx context.Context, accessToken string) error {
	return s.post(ctx, "/auth/v1/logout", accessToken, struct{}{}, nil)
}

// CurrentUser reads the account an access token belongs to, which is also the
// one question that says whether the provider still honours the token.
func (s *SupabaseAuth) CurrentUser(ctx context.Context, accessToken string) (ProviderUser, error) {
	var out struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := s.request(ctx, http.MethodGet, "/auth/v1/user", accessToken, nil, &out, recoveryError); err != nil {
		return ProviderUser{}, err
	}
	if out.ID == "" {
		return ProviderUser{}, apierr.Unavailable(
			"The identity provider accepted the reset token but returned no account id.")
	}
	return ProviderUser{ID: out.ID, Email: out.Email}, nil
}

// SetPassword changes the password of the account the access token names. It is
// the same endpoint the provider's own client uses, and it needs no old
// password: possession of a recovery token is the proof.
func (s *SupabaseAuth) SetPassword(ctx context.Context, accessToken, password string) error {
	return s.request(ctx, http.MethodPut, "/auth/v1/user", accessToken,
		map[string]string{"password": password}, nil, recoveryError)
}

// SignOutEverywhere revokes every session of the account behind accessToken.
//
// `scope=global` is the difference from SignOut: a reset that leaves the
// refresh token the recovery link travelled with alive has not locked anybody
// out of anything.
func (s *SupabaseAuth) SignOutEverywhere(ctx context.Context, accessToken string) error {
	return s.post(ctx, "/auth/v1/logout?scope=global", accessToken, struct{}{}, nil)
}

// AuthorizationDetails reads the pending authorization request the Learner has
// been sent here to answer.
func (s *SupabaseAuth) AuthorizationDetails(ctx context.Context, accessToken, authorizationID string) (AuthorizationRequest, error) {
	var out supabaseAuthorization
	path := "/auth/v1/oauth/authorizations/" + url.PathEscape(authorizationID)
	if err := s.request(ctx, http.MethodGet, path, accessToken, nil, &out, consentError); err != nil {
		return AuthorizationRequest{}, err
	}
	return out.toAuthorizationRequest(authorizationID)
}

// DecideAuthorization records the Learner's answer and returns where to send
// the browser. A denial is answered the same way an approval is — with a
// redirect back to the Agent — so it is not an error here either.
//
// There is one endpoint, `/consent`: `/approve` and `/deny` as separate paths
// were probed and are 404 (phase-0-findings).
func (s *SupabaseAuth) DecideAuthorization(ctx context.Context, accessToken, authorizationID string, decision Decision) (string, error) {
	var out supabaseDecision
	path := "/auth/v1/oauth/authorizations/" + url.PathEscape(authorizationID) + "/consent"
	// `action` is inferred from the JavaScript client's shape, not measured.
	body := map[string]string{"action": string(decision)}
	if err := s.request(ctx, http.MethodPost, path, accessToken, body, &out, consentError); err != nil {
		return "", err
	}
	redirect := firstNonEmpty(out.RedirectURL, out.RedirectTo, out.URL)
	if redirect == "" {
		// Better a visible failure than a consent screen that records the
		// decision and then leaves the Learner staring at it.
		return "", apierr.Unavailable(
			"The identity provider accepted the decision but did not say where to send the Learner: no `redirect_url` in its response.")
	}
	return redirect, nil
}

// supabaseAuthorization is the OAuth server's description of a pending
// authorization request.
//
// Every field here is inferred from the JavaScript client rather than
// measured: no live authorization request has been run against the project yet
// (phase-0-findings). So each thing we need is looked for under more than one
// spelling, unknown fields are ignored, and the fields whose *type* is a guess
// are held as raw JSON so that one surprise cannot fail the whole decode.
type supabaseAuthorization struct {
	AuthorizationID string `json:"authorization_id"`
	ID              string `json:"id"`

	ClientName   string          `json:"client_name"`
	RedirectURI  string          `json:"redirect_uri"`
	RedirectURIs json.RawMessage `json:"redirect_uris"`
	Client       json.RawMessage `json:"client"`

	Scope  json.RawMessage `json:"scope"`
	Scopes json.RawMessage `json:"scopes"`

	// Set, with no authorization to describe, when this Learner has consented
	// to this client before.
	RedirectURL string `json:"redirect_url"`
}

// supabaseClient is the nested object the details response may carry instead
// of flat fields.
type supabaseClient struct {
	Name         string   `json:"name"`
	ClientName   string   `json:"client_name"`
	RedirectURI  string   `json:"redirect_uri"`
	RedirectURIs []string `json:"redirect_uris"`
}

type supabaseDecision struct {
	RedirectURL string `json:"redirect_url"`
	RedirectTo  string `json:"redirect_to"`
	URL         string `json:"url"`
}

// toAuthorizationRequest turns the provider's answer into the consent screen,
// or fails naming the field it could not find. A zero value passed on here is
// a screen that asks the Learner to grant an unnamed client access to their
// account, which they would be right to approve out of confusion.
func (a supabaseAuthorization) toAuthorizationRequest(requested string) (AuthorizationRequest, error) {
	out := AuthorizationRequest{
		AuthorizationID: firstNonEmpty(a.AuthorizationID, a.ID, requested),
		RedirectURL:     a.RedirectURL,
		Scopes:          a.scopes(),
	}

	// Nothing left to ask: an already-consented request comes back as somewhere
	// to send the browser and no authorization to describe. The absent
	// `authorization_id` is required as well as the `redirect_url`, because
	// reading this wrong in the other direction skips the consent screen
	// entirely and approves an Agent nobody was asked about.
	if a.RedirectURL != "" && a.AuthorizationID == "" && a.ID == "" {
		out.AlreadyApproved = true
		return out, nil
	}

	client := a.client()
	out.ClientName = firstNonEmpty(a.ClientName, client.Name, client.ClientName)
	if out.ClientName == "" {
		return AuthorizationRequest{}, apierr.Unavailable(
			"The identity provider did not say which client is asking: no `client_name` in the authorization request.")
	}
	out.RedirectURI = firstNonEmpty(a.RedirectURI, client.RedirectURI, firstOf(a.RedirectURIs), first(client.RedirectURIs))
	if out.RedirectURI == "" {
		return AuthorizationRequest{}, apierr.Unavailable(
			"The identity provider did not say where the Agent would be sent back to: no `redirect_uri` in the authorization request.")
	}
	return out, nil
}

// client decodes the nested client object best-effort: if it turns out not to
// be an object, the flat spellings are still there to be used.
func (a supabaseAuthorization) client() supabaseClient {
	var c supabaseClient
	if len(a.Client) > 0 {
		_ = json.Unmarshal(a.Client, &c)
	}
	return c
}

// scopes reads the space-separated `scope` string, and an array under either
// key if that is what arrives instead. Never nil: the contract serialises an
// empty scope list as [], not null.
func (a supabaseAuthorization) scopes() []string {
	for _, raw := range []json.RawMessage{a.Scope, a.Scopes} {
		if len(raw) == 0 {
			continue
		}
		var text string
		if err := json.Unmarshal(raw, &text); err == nil {
			if fields := strings.Fields(text); len(fields) > 0 {
				return fields
			}
			continue
		}
		var list []string
		if err := json.Unmarshal(raw, &list); err == nil && len(list) > 0 {
			return list
		}
	}
	return []string{}
}

func (s *SupabaseAuth) post(ctx context.Context, path, bearer string, body any, out any) error {
	return s.request(ctx, http.MethodPost, path, bearer, body, out, providerError)
}

// request is the one place an HTTP call to the provider is made. onError maps
// a refusal onto our envelope, because what a 401 means depends on which
// endpoint said it.
func (s *SupabaseAuth) request(ctx context.Context, method, path, bearer string, body, out any, onError func(int, []byte) error) error {
	if s.baseURL == "" || s.anonKey == "" {
		return ErrProviderUnconfigured
	}
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return apierr.Internal(err)
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.baseURL+path, payload)
	if err != nil {
		return apierr.Internal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("apikey", s.anonKey)
	if bearer == "" {
		bearer = s.anonKey
	}
	req.Header.Set("Authorization", "Bearer "+bearer)

	resp, err := s.client.Do(req)
	if err != nil {
		return apierr.Unavailable("The identity provider could not be reached. Try again in a moment.")
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return apierr.Internal(err)
	}
	if resp.StatusCode >= 400 {
		return onError(resp.StatusCode, raw)
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return apierr.Internal(fmt.Errorf("decoding identity provider response: %w", err))
	}
	return nil
}

// providerError translates the provider's error onto our envelope. The
// provider's own message is passed through where it is safe and useful — "user
// already registered" is exactly what the person needs to read — but the
// status is ours.
func providerError(status int, raw []byte) error {
	var body struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
		Message          string `json:"message"`
		Msg              string `json:"msg"`
		Code             string `json:"error_code"`
	}
	_ = json.Unmarshal(raw, &body)

	message := firstNonEmpty(body.ErrorDescription, body.Message, body.Msg, body.Error)
	switch {
	// Measured against the live project: a duplicate signup is a 422, not the
	// 409 the status mapping would otherwise want. It is a conflict whatever
	// the provider calls it, and the client distinguishes "this email is taken"
	// from "these details are malformed" by status alone.
	case body.Code == "user_already_exists":
		return apierr.Conflict(firstNonEmpty(message, "An account with that email already exists."))
	case status == http.StatusBadRequest || status == http.StatusUnprocessableEntity:
		if message == "" {
			message = "The identity provider rejected those details."
		}
		return apierr.BadRequest(message)
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return apierr.Unauthenticated("That email and password did not match an account.")
	case status == http.StatusTooManyRequests:
		return apierr.New(http.StatusTooManyRequests, apierr.CodeUnavailable,
			"Too many attempts. Wait a moment and try again.")
	case status == http.StatusConflict:
		return apierr.Conflict(firstNonEmpty(message, "An account with that email already exists."))
	default:
		return apierr.Unavailable("The identity provider returned an unexpected error.")
	}
}

// consentError translates a refusal from the OAuth consent endpoints. Two
// statuses mean something different there than they do on the password
// endpoints, and the rest follow the same conventions.
func consentError(status int, raw []byte) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		// Not a wrong password: the Learner's provider token was refused, so
		// our session is live but the credential behind it is not.
		return apierr.Unauthenticated(
			"That sign-in is no longer valid. Sign in again, then reopen the link the Agent sent you.")
	case http.StatusNotFound, http.StatusGone:
		// An authorization request that belongs to someone else is a 404 too,
		// and deliberately indistinguishable from an expired one.
		return apierr.NotFound(
			"That authorization request is unknown or has expired. Start connecting the Agent again.")
	default:
		return providerError(status, raw)
	}
}

// recoveryError translates a refusal from the endpoints a recovery token is
// spent on. A 401 there is not a wrong password and not a dead browser session:
// it is a reset link that has already been used, been superseded by a newer
// one, or expired — and the only thing the person can do about it is ask for
// another.
func recoveryError(status int, raw []byte) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return apierr.Unauthenticated(
			"That password-reset link is no longer valid. Ask for a new one and use the newest email.")
	default:
		return providerError(status, raw)
	}
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// firstOf reads a list we only think is a list of strings. Anything else is
// not an error, just nothing found: another spelling may still have it.
func firstOf(raw json.RawMessage) string {
	var values []string
	if len(raw) == 0 || json.Unmarshal(raw, &values) != nil {
		return ""
	}
	return first(values)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
