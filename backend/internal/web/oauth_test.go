package web_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/identity"
)

// The consent screen, over the wire. Everything the provider would decide is
// decided by the fake here; what is under test is the channel — the session
// the call is made on, the shape it answers with, and the fact that a denial
// is not an error.

const (
	// The shape the live project actually mints: 32 characters of lowercase
	// base32, not a UUID. Measured by running a real authorization request —
	// the first version of this code demanded a UUID and would have refused
	// every genuine consent link before it reached the provider.
	pendingAuthorizationID  = "bwtcylrnjulu27gyw67mpzvnkmyzfuqs"
	approvedAuthorizationID = "hs4mn3qd7kx2vbjf6ptzcygw5lae8r9u"
	unknownAuthorizationID  = "zzzz1111aaaa2222bbbb3333cccc4444"
	agentRedirectURI        = "https://agent.example.com/callback"
)

// newConsentHarness signs a Learner in and gives the provider one pending
// authorization request and one this Learner has already consented to.
func newConsentHarness(t *testing.T) (authHarness, *http.Cookie) {
	t.Helper()
	h := newAuthHarness(t)
	cookie := sessionCookie(t, h.post(t, "/api/auth/signup", goodCredentials))
	h.provider.Authorizations[pendingAuthorizationID] = identity.AuthorizationRequest{
		ClientName:  "Claude Code",
		RedirectURI: agentRedirectURI,
		Scopes:      []string{"openid", "email"},
	}
	h.provider.Authorizations[approvedAuthorizationID] = identity.AuthorizationRequest{
		AlreadyApproved: true,
		RedirectURL:     agentRedirectURI + "?code=already-consented",
	}
	return h, cookie
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	var out map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("not a JSON object: %v\n%s", err, rec.Body.String())
	}
	return out
}

// TestAuthorizationRequestShape holds the contract's `AuthorizationRequest`
// exactly: the frontend is built against these names while this is written.
func TestAuthorizationRequestShape(t *testing.T) {
	t.Parallel()

	h, cookie := newConsentHarness(t)
	rec := h.get(t, "/api/oauth/authorization?authorization_id="+pendingAuthorizationID, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	got := decodeBody(t, rec)
	want := []string{"authorization_id", "client_name", "redirect_uri", "scopes", "already_approved", "redirect_url"}
	expected := map[string]bool{}
	for _, k := range want {
		expected[k] = true
		if _, ok := got[k]; !ok {
			t.Errorf("AuthorizationRequest is missing %q", k)
		}
	}
	for k := range got {
		if !expected[k] {
			t.Errorf("AuthorizationRequest carries %q, which the contract does not list", k)
		}
	}

	var view struct {
		AuthorizationID string   `json:"authorization_id"`
		ClientName      string   `json:"client_name"`
		RedirectURI     string   `json:"redirect_uri"`
		Scopes          []string `json:"scopes"`
		AlreadyApproved bool     `json:"already_approved"`
		RedirectURL     *string  `json:"redirect_url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.AuthorizationID != pendingAuthorizationID {
		t.Errorf("authorization_id = %q", view.AuthorizationID)
	}
	if view.ClientName != "Claude Code" {
		t.Errorf("client_name = %q; the screen has to name what is asking", view.ClientName)
	}
	if view.RedirectURI != agentRedirectURI {
		t.Errorf("redirect_uri = %q", view.RedirectURI)
	}
	if len(view.Scopes) != 2 {
		t.Errorf("scopes = %v", view.Scopes)
	}
	if view.AlreadyApproved {
		t.Error("a pending request has not been approved")
	}
	if view.RedirectURL != nil {
		t.Errorf("redirect_url = %v; there is nowhere to send the browser until the Learner answers", *view.RedirectURL)
	}
}

// TestScopesSerialiseAsAnEmptyList: Supabase has no scope management yet, so
// the empty case is the normal one — and `null` would make the page render
// nothing where it should say "no scopes".
func TestScopesSerialiseAsAnEmptyList(t *testing.T) {
	t.Parallel()

	h, cookie := newConsentHarness(t)
	h.provider.Authorizations[pendingAuthorizationID] = identity.AuthorizationRequest{
		ClientName:  "Claude Code",
		RedirectURI: agentRedirectURI,
	}

	rec := h.get(t, "/api/oauth/authorization?authorization_id="+pendingAuthorizationID, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"scopes":[]`) {
		t.Errorf("scopes must serialise as [], not null:\n%s", rec.Body.String())
	}
}

// TestAlreadyApprovedSkipsTheScreen: there is nothing left to ask, so the page
// gets somewhere to send the browser instead of a client to describe.
func TestAlreadyApprovedSkipsTheScreen(t *testing.T) {
	t.Parallel()

	h, cookie := newConsentHarness(t)
	rec := h.get(t, "/api/oauth/authorization?authorization_id="+approvedAuthorizationID, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var view struct {
		AlreadyApproved bool    `json:"already_approved"`
		RedirectURL     *string `json:"redirect_url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if !view.AlreadyApproved {
		t.Error("already_approved should be true")
	}
	if view.RedirectURL == nil || *view.RedirectURL == "" {
		t.Fatal("already_approved without a redirect_url leaves the Learner with nowhere to go")
	}
}

// TestDecisionApproveAndDeny: denial is a normal outcome, not an error.
func TestDecisionApproveAndDeny(t *testing.T) {
	t.Parallel()

	tests := []struct {
		decision identity.Decision
		wantIn   string
	}{
		{identity.DecisionApprove, "code="},
		{identity.DecisionDeny, "error=access_denied"},
	}
	for _, tc := range tests {
		t.Run(string(tc.decision), func(t *testing.T) {
			t.Parallel()
			h, cookie := newConsentHarness(t)

			body := `{"authorization_id":"` + pendingAuthorizationID + `","decision":"` + string(tc.decision) + `"}`
			rec := h.post(t, "/api/oauth/authorization/decision", body, cookie)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d, want 200: %s", rec.Code, rec.Body.String())
			}

			got := decodeBody(t, rec)
			if len(got) != 1 {
				t.Errorf("the decision answers { redirect_url } and nothing else, got %v", got)
			}
			var view struct {
				RedirectURL string `json:"redirect_url"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(view.RedirectURL, tc.wantIn) {
				t.Errorf("redirect_url = %q, want it to carry %q", view.RedirectURL, tc.wantIn)
			}

			if len(h.provider.Decisions) != 1 {
				t.Fatalf("the provider should have recorded one decision, got %v", h.provider.Decisions)
			}
			if h.provider.Decisions[0].Decision != tc.decision {
				t.Errorf("recorded %q, want %q", h.provider.Decisions[0].Decision, tc.decision)
			}
		})
	}
}

// TestConsentRoutesRefuseWithoutASession: these are website routes. An Agent's
// bearer token is not a way in — an Agent that could reach them could approve
// itself.
func TestConsentRoutesRefuseWithoutASession(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		call   func(h authHarness) *httptest.ResponseRecorder
		expect int
	}{
		{"GET with no cookie", func(h authHarness) *httptest.ResponseRecorder {
			return h.get(t, "/api/oauth/authorization?authorization_id="+pendingAuthorizationID)
		}, http.StatusUnauthorized},
		{"POST with no cookie", func(h authHarness) *httptest.ResponseRecorder {
			return h.post(t, "/api/oauth/authorization/decision",
				`{"authorization_id":"`+pendingAuthorizationID+`","decision":"approve"}`)
		}, http.StatusUnauthorized},
		{"GET with an Agent bearer token", func(h authHarness) *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodGet,
				"/api/oauth/authorization?authorization_id="+pendingAuthorizationID, nil)
			req.Header.Set("Authorization", "Bearer an-agents-oauth-access-token")
			rec := httptest.NewRecorder()
			h.router.ServeHTTP(rec, req)
			return rec
		}, http.StatusUnauthorized},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, _ := newConsentHarness(t)
			rec := tc.call(h)
			if rec.Code != tc.expect {
				t.Fatalf("status %d, want %d: %s", rec.Code, tc.expect, rec.Body.String())
			}
			if len(h.provider.Decisions) != 0 || len(h.provider.ConsentTokens) != 0 {
				t.Error("the provider must not be reached without a session")
			}
		})
	}
}

func TestConsentRejectsBadInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		call func(h authHarness, cookie *http.Cookie) *httptest.ResponseRecorder
		want int
	}{
		{"no authorization_id", func(h authHarness, c *http.Cookie) *httptest.ResponseRecorder {
			return h.get(t, "/api/oauth/authorization", c)
		}, http.StatusBadRequest},
		{"authorization_id could escape its path segment", func(h authHarness, c *http.Cookie) *httptest.ResponseRecorder {
			return h.get(t, "/api/oauth/authorization?authorization_id=../../logout", c)
		}, http.StatusBadRequest},
		{"unknown authorization_id", func(h authHarness, c *http.Cookie) *httptest.ResponseRecorder {
			return h.get(t, "/api/oauth/authorization?authorization_id="+unknownAuthorizationID, c)
		}, http.StatusNotFound},
		{"decision with no body", func(h authHarness, c *http.Cookie) *httptest.ResponseRecorder {
			return h.post(t, "/api/oauth/authorization/decision", "", c)
		}, http.StatusBadRequest},
		{"decision with no authorization_id", func(h authHarness, c *http.Cookie) *httptest.ResponseRecorder {
			return h.post(t, "/api/oauth/authorization/decision", `{"decision":"approve"}`, c)
		}, http.StatusBadRequest},
		{"decision is neither approve nor deny", func(h authHarness, c *http.Cookie) *httptest.ResponseRecorder {
			return h.post(t, "/api/oauth/authorization/decision",
				`{"authorization_id":"`+pendingAuthorizationID+`","decision":"maybe"}`, c)
		}, http.StatusBadRequest},
		{"decision on an unknown authorization_id", func(h authHarness, c *http.Cookie) *httptest.ResponseRecorder {
			return h.post(t, "/api/oauth/authorization/decision",
				`{"authorization_id":"`+unknownAuthorizationID+`","decision":"approve"}`, c)
		}, http.StatusNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, cookie := newConsentHarness(t)
			rec := tc.call(h, cookie)
			if rec.Code != tc.want {
				t.Fatalf("status %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
			var envelope struct {
				Error struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope.Error.Code == "" || envelope.Error.Message == "" {
				t.Errorf("every refusal carries the envelope, got %s", rec.Body.String())
			}
		})
	}
}

// TestConsentIsUnavailableWhenTheProviderIs: the OAuth server is in beta
// (ADR-0004), so its being down is a case, not a surprise.
func TestConsentIsUnavailableWhenTheProviderIs(t *testing.T) {
	t.Parallel()

	h, cookie := newConsentHarness(t)
	h.provider.ConsentUnavailable = true

	get := h.get(t, "/api/oauth/authorization?authorization_id="+pendingAuthorizationID, cookie)
	if get.Code != http.StatusServiceUnavailable {
		t.Errorf("GET status %d, want 503: %s", get.Code, get.Body.String())
	}
	post := h.post(t, "/api/oauth/authorization/decision",
		`{"authorization_id":"`+pendingAuthorizationID+`","decision":"approve"}`, cookie)
	if post.Code != http.StatusServiceUnavailable {
		t.Errorf("POST status %d, want 503: %s", post.Code, post.Body.String())
	}
}

// TestConsentUsesTheSessionsProviderToken: the call is made as the Learner, and
// with the token the middleware just refreshed. A consent that failed because
// the backend sent a token it had already replaced is not something a Learner
// could act on.
func TestConsentUsesTheSessionsProviderToken(t *testing.T) {
	t.Parallel()

	h, cookie := newConsentHarness(t)
	before := h.sessions.Rows()[0].ProviderAccessToken
	h.sessions.SetProviderExpiry(h.sessions.Rows()[0].ID, time.Now().Add(10*time.Second))

	rec := h.get(t, "/api/oauth/authorization?authorization_id="+pendingAuthorizationID, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if h.provider.Refreshes != 1 {
		t.Fatalf("expected the transparent refresh to have happened, refreshes=%d", h.provider.Refreshes)
	}
	if len(h.provider.ConsentTokens) != 1 {
		t.Fatalf("expected one consent call, got %v", h.provider.ConsentTokens)
	}
	used := h.provider.ConsentTokens[0]
	if used == before {
		t.Error("consent was made with the token that had just been replaced")
	}
	if used != h.sessions.Rows()[0].ProviderAccessToken {
		t.Errorf("consent used %q, want the session's current provider token %q",
			used, h.sessions.Rows()[0].ProviderAccessToken)
	}
}

// TestConsentResponsesCarryNoProviderTokens is the amended ADR-0004 again: the
// consent screen is the one page that makes the backend act as the Learner
// against the provider, and it still tells the browser nothing about it.
func TestConsentResponsesCarryNoProviderTokens(t *testing.T) {
	t.Parallel()

	h, cookie := newConsentHarness(t)
	details := h.get(t, "/api/oauth/authorization?authorization_id="+pendingAuthorizationID, cookie)
	decision := h.post(t, "/api/oauth/authorization/decision",
		`{"authorization_id":"`+pendingAuthorizationID+`","decision":"approve"}`, cookie)

	rows := h.sessions.Rows()
	if len(rows) != 1 || rows[0].ProviderAccessToken == "" {
		t.Fatalf("expected one session holding a provider token, got %+v", rows)
	}

	for name, rec := range map[string]*httptest.ResponseRecorder{"details": details, "decision": decision} {
		body := rec.Body.String()
		for _, needle := range []string{"access_token", "refresh_token", "provider_access_token", "provider_refresh_token"} {
			if strings.Contains(body, needle) {
				t.Errorf("%s response mentions %q:\n%s", name, needle, body)
			}
		}
		if strings.Contains(body, rows[0].ProviderAccessToken) || strings.Contains(body, rows[0].ProviderRefreshToken) {
			t.Errorf("%s response leaked a provider token:\n%s", name, body)
		}
	}
}
