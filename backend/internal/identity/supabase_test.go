package identity_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/identity"
)

// The OAuth consent endpoints, read defensively. Neither the details response
// nor the /consent request body has been observed against a live authorization
// request (phase-0-findings), so these tests pin what we do when the shape is
// not what the JavaScript client implied — and, above all, that we never hand
// the consent screen a field we did not find.

const (
	learnerToken        = "the-learners-provider-access-token"
	anonKey             = "sb_publishable_key"
	testAuthorizationID = "11111111-1111-4111-8111-111111111111"
)

// stubProvider serves one canned reply, and records the request that asked
// for it.
type stubProvider struct {
	status int
	body   string

	method string
	path   string
	query  string
	auth   string
	apikey string
	sent   string
}

func newStub(t *testing.T, s *stubProvider) *identity.SupabaseAuth {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.method, s.path, s.query = r.Method, r.URL.Path, r.URL.RawQuery
		s.auth = r.Header.Get("Authorization")
		s.apikey = r.Header.Get("apikey")
		raw, _ := io.ReadAll(r.Body)
		s.sent = string(raw)

		w.Header().Set("Content-Type", "application/json")
		status := s.status
		if status == 0 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, s.body)
	}))
	t.Cleanup(srv.Close)
	return identity.NewSupabaseAuth(srv.URL, anonKey, srv.Client())
}

// TestAuthorizationDetailsAreReadUnderEitherSpelling: the details response was
// inferred, so the fields the screen needs are looked for in more than one
// place before anything is given up on.
func TestAuthorizationDetailsAreReadUnderEitherSpelling(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		body       string
		wantName   string
		wantURI    string
		wantScopes []string
	}{
		{
			name:       "flat fields",
			body:       `{"authorization_id":"` + testAuthorizationID + `","client_name":"Claude Code","redirect_uri":"https://agent.example.com/cb","scope":"openid email"}`,
			wantName:   "Claude Code",
			wantURI:    "https://agent.example.com/cb",
			wantScopes: []string{"openid", "email"},
		},
		{
			name:       "a nested client object",
			body:       `{"id":"` + testAuthorizationID + `","client":{"name":"Claude Code","redirect_uris":["https://agent.example.com/cb"]},"scope":"openid"}`,
			wantName:   "Claude Code",
			wantURI:    "https://agent.example.com/cb",
			wantScopes: []string{"openid"},
		},
		{
			name:       "scope as a list, and fields we have never heard of",
			body:       `{"authorization_id":"` + testAuthorizationID + `","client_name":"Claude Code","redirect_uri":"https://agent.example.com/cb","scopes":["openid","email"],"expires_at":"2026-08-10T00:00:00Z","nonce":"x"}`,
			wantName:   "Claude Code",
			wantURI:    "https://agent.example.com/cb",
			wantScopes: []string{"openid", "email"},
		},
		{
			name:       "a list of redirect uris rather than one",
			body:       `{"authorization_id":"` + testAuthorizationID + `","client_name":"Claude Code","redirect_uris":["https://agent.example.com/cb","https://agent.example.com/other"],"scope":""}`,
			wantName:   "Claude Code",
			wantURI:    "https://agent.example.com/cb",
			wantScopes: []string{},
		},
		{
			name:       "no scope at all, which is the normal case today",
			body:       `{"authorization_id":"` + testAuthorizationID + `","client_name":"Claude Code","redirect_uri":"https://agent.example.com/cb"}`,
			wantName:   "Claude Code",
			wantURI:    "https://agent.example.com/cb",
			wantScopes: []string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			stub := &stubProvider{body: tc.body}
			provider := newStub(t, stub)

			got, err := provider.AuthorizationDetails(context.Background(), learnerToken, testAuthorizationID)
			if err != nil {
				t.Fatalf("reading the authorization request: %v", err)
			}
			if got.AuthorizationID != testAuthorizationID {
				t.Errorf("authorization id = %q", got.AuthorizationID)
			}
			if got.ClientName != tc.wantName {
				t.Errorf("client name = %q, want %q", got.ClientName, tc.wantName)
			}
			if got.RedirectURI != tc.wantURI {
				t.Errorf("redirect uri = %q, want %q", got.RedirectURI, tc.wantURI)
			}
			if got.Scopes == nil {
				t.Error("scopes must never be nil: the contract puts [] on the wire")
			}
			if strings.Join(got.Scopes, " ") != strings.Join(tc.wantScopes, " ") {
				t.Errorf("scopes = %v, want %v", got.Scopes, tc.wantScopes)
			}
			if got.AlreadyApproved {
				t.Error("a pending request has not been approved")
			}

			if stub.method != http.MethodGet {
				t.Errorf("method = %s, want GET", stub.method)
			}
			if stub.path != "/auth/v1/oauth/authorizations/"+testAuthorizationID {
				t.Errorf("path = %s", stub.path)
			}
			// The endpoint refuses the anon key: it wants the Learner.
			if stub.auth != "Bearer "+learnerToken {
				t.Errorf("Authorization = %q, want the Learner's token", stub.auth)
			}
			if stub.apikey != anonKey {
				t.Errorf("apikey = %q, want it sent alongside", stub.apikey)
			}
		})
	}
}

// TestAlreadyConsentedRequestNeedsNothingDescribed: the provider answers a
// repeat with somewhere to send the browser and no authorization to describe,
// so the fields the screen would need are not required.
func TestAlreadyConsentedRequestNeedsNothingDescribed(t *testing.T) {
	t.Parallel()

	stub := &stubProvider{body: `{"redirect_url":"https://agent.example.com/cb?code=abc"}`}
	provider := newStub(t, stub)

	got, err := provider.AuthorizationDetails(context.Background(), learnerToken, testAuthorizationID)
	if err != nil {
		t.Fatalf("reading the authorization request: %v", err)
	}
	if !got.AlreadyApproved {
		t.Error("a redirect_url with no authorization_id means there is nothing left to ask")
	}
	if got.RedirectURL == "" {
		t.Error("already approved with nowhere to go is not an answer")
	}
	if got.AuthorizationID != testAuthorizationID {
		t.Errorf("authorization id = %q; it should fall back to the one asked about", got.AuthorizationID)
	}
}

// TestAPendingRequestIsNeverTreatedAsAlreadyApproved: reading this the other
// way round would skip the consent screen and approve an Agent the Learner was
// never shown.
func TestAPendingRequestIsNeverTreatedAsAlreadyApproved(t *testing.T) {
	t.Parallel()

	stub := &stubProvider{body: `{"authorization_id":"` + testAuthorizationID +
		`","client_name":"Claude Code","redirect_uri":"https://agent.example.com/cb","redirect_url":"https://agent.example.com/cb?code=abc"}`}
	provider := newStub(t, stub)

	got, err := provider.AuthorizationDetails(context.Background(), learnerToken, testAuthorizationID)
	if err != nil {
		t.Fatalf("reading the authorization request: %v", err)
	}
	if got.AlreadyApproved {
		t.Fatal("an authorization the provider still names must be asked about, whatever else it carries")
	}
}

// TestAMissingFieldIsNamedRatherThanZeroed is the failure mode this whole
// endpoint is designed against: a consent screen inviting the Learner to grant
// an unnamed client access to their account.
func TestAMissingFieldIsNamedRatherThanZeroed(t *testing.T) {
	t.Parallel()

	tests := []struct{ name, body, mentions string }{
		{
			name:     "no client name anywhere",
			body:     `{"authorization_id":"` + testAuthorizationID + `","redirect_uri":"https://agent.example.com/cb","scope":"openid"}`,
			mentions: "client_name",
		},
		{
			name:     "no redirect uri anywhere",
			body:     `{"authorization_id":"` + testAuthorizationID + `","client":{"name":"Claude Code"},"scope":"openid"}`,
			mentions: "redirect_uri",
		},
		{
			name:     "an empty object",
			body:     `{}`,
			mentions: "client_name",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			provider := newStub(t, &stubProvider{body: tc.body})

			_, err := provider.AuthorizationDetails(context.Background(), learnerToken, testAuthorizationID)
			if err == nil {
				t.Fatal("an authorization request we cannot describe must not become a consent screen")
			}
			e := apierr.From(err)
			if e.Status != http.StatusServiceUnavailable {
				t.Errorf("status = %d, want 503: a provider answering something we cannot read is a provider failure", e.Status)
			}
			if !strings.Contains(e.Message, tc.mentions) {
				t.Errorf("the message must name the field it could not find (%s), got %q", tc.mentions, e.Message)
			}
		})
	}
}

// TestConsentSendsTheDecisionToTheOneEndpointThereIs: `/approve` and `/deny`
// were probed and are 404 — there is only `/consent`, with the answer in the
// body (phase-0-findings).
func TestConsentSendsTheDecisionToTheOneEndpointThereIs(t *testing.T) {
	t.Parallel()

	for _, decision := range []identity.Decision{identity.DecisionApprove, identity.DecisionDeny} {
		t.Run(string(decision), func(t *testing.T) {
			t.Parallel()
			stub := &stubProvider{body: `{"redirect_url":"https://agent.example.com/cb?code=abc"}`}
			provider := newStub(t, stub)

			redirect, err := provider.DecideAuthorization(context.Background(), learnerToken, testAuthorizationID, decision)
			if err != nil {
				t.Fatalf("recording the decision: %v", err)
			}
			if redirect != "https://agent.example.com/cb?code=abc" {
				t.Errorf("redirect = %q", redirect)
			}
			if stub.method != http.MethodPost {
				t.Errorf("method = %s, want POST", stub.method)
			}
			if stub.path != "/auth/v1/oauth/authorizations/"+testAuthorizationID+"/consent" {
				t.Errorf("path = %s", stub.path)
			}
			if stub.auth != "Bearer "+learnerToken {
				t.Errorf("Authorization = %q, want the Learner's token", stub.auth)
			}

			var sent map[string]string
			if err := json.Unmarshal([]byte(stub.sent), &sent); err != nil {
				t.Fatalf("body sent was not JSON: %v (%s)", err, stub.sent)
			}
			if sent["action"] != string(decision) {
				t.Errorf(`body = %s, want {"action":%q}`, stub.sent, decision)
			}
		})
	}
}

// TestADecisionWithNowhereToGoFails: recording the answer and then leaving the
// Learner on the consent screen is worse than saying so.
func TestADecisionWithNowhereToGoFails(t *testing.T) {
	t.Parallel()

	provider := newStub(t, &stubProvider{body: `{"ok":true}`})

	_, err := provider.DecideAuthorization(context.Background(), learnerToken, testAuthorizationID, identity.DecisionApprove)
	if err == nil {
		t.Fatal("expected the missing redirect to be an error")
	}
	e := apierr.From(err)
	if e.Status != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", e.Status)
	}
	if !strings.Contains(e.Message, "redirect_url") {
		t.Errorf("the message must name the field it could not find, got %q", e.Message)
	}
}

// TestConsentErrorsAreMapped: the two statuses that mean something different
// here than they do on the password endpoints, and the rest.
func TestConsentErrorsAreMapped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		status   int
		body     string
		want     int
		wantCode string
	}{
		{"unknown or expired", http.StatusNotFound, `{"msg":"not found"}`, http.StatusNotFound, apierr.CodeNotFound},
		{"the Learner's token was refused", http.StatusUnauthorized, `{"error_code":"no_authorization"}`, http.StatusUnauthorized, apierr.CodeUnauthenticated},
		{"the OAuth server fell over", http.StatusInternalServerError, `{"msg":"boom"}`, http.StatusServiceUnavailable, apierr.CodeUnavailable},
		{"the OAuth server is down", http.StatusBadGateway, ``, http.StatusServiceUnavailable, apierr.CodeUnavailable},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			provider := newStub(t, &stubProvider{status: tc.status, body: tc.body})

			_, err := provider.AuthorizationDetails(context.Background(), learnerToken, testAuthorizationID)
			if err == nil {
				t.Fatal("expected a refusal")
			}
			e := apierr.From(err)
			if e.Status != tc.want || e.Code != tc.wantCode {
				t.Errorf("got %d/%s, want %d/%s (%s)", e.Status, e.Code, tc.want, tc.wantCode, e.Message)
			}

			_, err = provider.DecideAuthorization(context.Background(), learnerToken, testAuthorizationID, identity.DecisionApprove)
			if got := apierr.From(err); got == nil || got.Status != tc.want {
				t.Errorf("the decision maps the same way, got %v", err)
			}
		})
	}
}

// TestConsentIsUnconfiguredWithoutASupabaseProject keeps the same answer the
// password endpoints give when SUPABASE_URL is unset.
func TestConsentIsUnconfiguredWithoutASupabaseProject(t *testing.T) {
	t.Parallel()

	provider := identity.NewSupabaseAuth("", "", nil)
	if _, err := provider.AuthorizationDetails(context.Background(), learnerToken, testAuthorizationID); err != identity.ErrProviderUnconfigured {
		t.Errorf("got %v, want ErrProviderUnconfigured", err)
	}
	if _, err := provider.DecideAuthorization(context.Background(), learnerToken, testAuthorizationID, identity.DecisionDeny); err != identity.ErrProviderUnconfigured {
		t.Errorf("got %v, want ErrProviderUnconfigured", err)
	}
}

// TestDuplicateSignupIsAConflict pins a mapping that was measured rather than
// reasoned about: the live project answers a repeat signup with 422, not the
// 409 the status alone would suggest. A Learner who already has an account
// should be told that, and a client should be able to tell it apart from
// malformed details by status — which is the whole point of a stable mapping.
func TestDuplicateSignupIsAConflict(t *testing.T) {
	t.Parallel()

	stub := &stubProvider{
		status: http.StatusUnprocessableEntity,
		body:   `{"code":422,"error_code":"user_already_exists","msg":"User already registered"}`,
	}
	provider := newStub(t, stub)

	_, err := provider.SignUp(context.Background(), "taken@example.com", "correct horse battery staple")
	e := apierr.From(err)
	if e == nil {
		t.Fatal("expected a refusal")
	}
	if e.Status != http.StatusConflict || e.Code != apierr.CodeConflict {
		t.Errorf("got %d/%s, want %d/%s", e.Status, e.Code, http.StatusConflict, apierr.CodeConflict)
	}
	if !strings.Contains(e.Message, "already registered") {
		t.Errorf("message = %q; the provider's own wording is more use than ours", e.Message)
	}
}

// TestOtherUnprocessableSignupsStayBadRequest: 422 is not a conflict on its
// own. A weak password is the Learner's to fix, not an account that exists.
func TestOtherUnprocessableSignupsStayBadRequest(t *testing.T) {
	t.Parallel()

	stub := &stubProvider{
		status: http.StatusUnprocessableEntity,
		body:   `{"code":422,"error_code":"weak_password","msg":"Password is too short"}`,
	}
	provider := newStub(t, stub)

	_, err := provider.SignUp(context.Background(), "new@example.com", "short")
	if e := apierr.From(err); e == nil || e.Status != http.StatusBadRequest {
		t.Errorf("got %v, want 400", err)
	}
}

// TestTheRecoveryCallsSpendTheLearnersToken pins the three REST calls a
// password reset makes: which verb, which path, and — the part that would fail
// silently — that each one carries the recovery token as the bearer rather than
// the project's anon key. The anon key would identify no account at all, so
// `PUT /auth/v1/user` sent with it either fails or, worse, is not what anyone
// intended.
func TestTheRecoveryCallsSpendTheLearnersToken(t *testing.T) {
	t.Parallel()

	const recoveryToken = "the-recovery-access-token"

	tests := []struct {
		name     string
		body     string
		call     func(*identity.SupabaseAuth) error
		method   string
		path     string
		query    string
		sentBody string
	}{
		{
			name: "reading the account behind the token",
			body: `{"id":"11111111-1111-4111-8111-111111111111","email":"learner@example.com"}`,
			call: func(p *identity.SupabaseAuth) error {
				_, err := p.CurrentUser(context.Background(), recoveryToken)
				return err
			},
			method: http.MethodGet,
			path:   "/auth/v1/user",
		},
		{
			name: "setting the password",
			body: `{"id":"11111111-1111-4111-8111-111111111111"}`,
			call: func(p *identity.SupabaseAuth) error {
				return p.SetPassword(context.Background(), recoveryToken, "a much better passphrase")
			},
			method:   http.MethodPut,
			path:     "/auth/v1/user",
			sentBody: `{"password":"a much better passphrase"}`,
		},
		{
			name:   "signing out everywhere",
			body:   ``,
			call:   func(p *identity.SupabaseAuth) error { return p.SignOutEverywhere(context.Background(), recoveryToken) },
			method: http.MethodPost,
			path:   "/auth/v1/logout",
			query:  "scope=global",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			stub := &stubProvider{body: tc.body}
			provider := newStub(t, stub)

			if err := tc.call(provider); err != nil {
				t.Fatalf("call failed: %v", err)
			}
			if stub.method != tc.method || stub.path != tc.path || stub.query != tc.query {
				t.Errorf("sent %s %s?%s, want %s %s?%s", stub.method, stub.path, stub.query, tc.method, tc.path, tc.query)
			}
			if stub.auth != "Bearer "+recoveryToken {
				t.Errorf("Authorization = %q; the recovery token must be the bearer, not the anon key", stub.auth)
			}
			if stub.apikey != anonKey {
				t.Errorf("apikey = %q, want the project key", stub.apikey)
			}
			if tc.sentBody != "" && stub.sent != tc.sentBody {
				t.Errorf("body = %q, want %q", stub.sent, tc.sentBody)
			}
		})
	}
}

// TestASupersededResetLinkIsNotAWrongPassword: the recovery endpoints answer
// 401 for a link that has been used, replaced or expired, and the message a
// person reads has to send them for a new email rather than tell them their
// password was wrong.
func TestASupersededResetLinkIsNotAWrongPassword(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
		stub := &stubProvider{status: status, body: `{"msg":"invalid claim: missing sub claim"}`}
		provider := newStub(t, stub)

		_, err := provider.CurrentUser(context.Background(), "stale-token")
		e := apierr.From(err)
		if e == nil || e.Status != http.StatusUnauthorized {
			t.Fatalf("status %d mapped to %v, want 401", status, err)
		}
		if !strings.Contains(e.Message, "reset link") {
			t.Errorf("message = %q; it should say the link is the thing that is stale", e.Message)
		}
	}
}
