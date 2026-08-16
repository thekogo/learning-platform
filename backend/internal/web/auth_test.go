package web_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/thekogo/learning-platform/backend/internal/identity"
	"github.com/thekogo/learning-platform/backend/internal/identity/identitytest"
	"github.com/thekogo/learning-platform/backend/internal/web"
)

func init() { gin.SetMode(gin.TestMode) }

type authHarness struct {
	router   *gin.Engine
	provider *identitytest.Provider
	sessions *identitytest.Sessions
}

func newAuthHarness(t *testing.T) authHarness {
	t.Helper()
	p := identitytest.NewProvider()
	s := identitytest.NewSessions()
	d := identitytest.NewDirectory()
	auth := identity.NewAuthenticator(nil, p, d, s, identity.Options{
		SessionTTL:    time.Hour,
		RefreshLeeway: time.Minute,
	})
	// The auth endpoints never touch the service, so it may be nil here: this
	// suite is about the channel, not the content.
	api := web.NewAPI(nil, auth, web.CookieOptions{Name: "lp_session", Secure: true, MaxAge: time.Hour})

	r := gin.New()
	api.Mount(r)
	return authHarness{router: r, provider: p, sessions: s}
}

func (h authHarness) post(t *testing.T, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

func (h authHarness) get(t *testing.T, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range (&http.Response{Header: rec.Header()}).Cookies() {
		if c.Name == "lp_session" {
			return c
		}
	}
	t.Fatalf("no lp_session cookie in the response: %v", rec.Header().Values("Set-Cookie"))
	return nil
}

const goodCredentials = `{"email":"learner@example.com","password":"correct horse battery"}`

// TestSessionCookieAttributes: the cookie is the whole credential, so its
// flags are the whole of its protection.
func TestSessionCookieAttributes(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"/api/auth/signup", "/api/auth/login"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			h := newAuthHarness(t)
			if path == "/api/auth/login" {
				h.post(t, "/api/auth/signup", goodCredentials)
			}

			rec := h.post(t, path, goodCredentials)
			if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}

			c := sessionCookie(t, rec)
			if !c.HttpOnly {
				t.Error("the session cookie must be HttpOnly: script must never read it")
			}
			if !c.Secure {
				t.Error("the session cookie must be Secure")
			}
			// Lax unless a deployment explicitly opts out — see the SameSite=None
			// test below, and api-contract.md prerequisite 1 for what each costs.
			if c.SameSite != http.SameSiteLaxMode {
				t.Errorf("SameSite = %v, want Lax", c.SameSite)
			}
			if c.Path != "/" {
				t.Errorf("Path = %q, want /", c.Path)
			}
			if c.Value == "" {
				t.Error("the cookie carries the session token and cannot be empty")
			}
		})
	}
}

// TestAuthResponsesCarryNoProviderTokens is the amended ADR-0004 held to at
// the wire: the browser gets an opaque id and nothing else.
func TestAuthResponsesCarryNoProviderTokens(t *testing.T) {
	t.Parallel()

	h := newAuthHarness(t)
	signup := h.post(t, "/api/auth/signup", goodCredentials)
	login := h.post(t, "/api/auth/login", goodCredentials)

	rows := h.sessions.Rows()
	if len(rows) != 2 {
		t.Fatalf("expected two sessions, got %d", len(rows))
	}

	for name, rec := range map[string]*httptest.ResponseRecorder{"signup": signup, "login": login} {
		body := rec.Body.String()
		for _, needle := range []string{"access_token", "refresh_token", "provider_access_token", "provider_refresh_token"} {
			if strings.Contains(body, needle) {
				t.Errorf("%s response mentions %q:\n%s", name, needle, body)
			}
		}
		for _, row := range rows {
			if strings.Contains(body, row.ProviderAccessToken) || strings.Contains(body, row.ProviderRefreshToken) {
				t.Errorf("%s response leaked a provider token:\n%s", name, body)
			}
		}
		// The cookie must not be a provider token either.
		c := sessionCookie(t, rec)
		for _, row := range rows {
			if c.Value == row.ProviderAccessToken || c.Value == row.ProviderRefreshToken {
				t.Errorf("%s put a provider token in the cookie", name)
			}
		}
	}
}

func TestSignupThenSessionRoundTrip(t *testing.T) {
	t.Parallel()

	h := newAuthHarness(t)
	rec := h.post(t, "/api/auth/signup", goodCredentials)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup status %d: %s", rec.Code, rec.Body.String())
	}
	cookie := sessionCookie(t, rec)

	got := h.get(t, "/api/auth/session", cookie)
	if got.Code != http.StatusOK {
		t.Fatalf("session status %d: %s", got.Code, got.Body.String())
	}
	var view struct {
		ID        string  `json:"id"`
		Email     *string `json:"email"`
		CreatedAt string  `json:"created_at"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.ID == "" {
		t.Error("the session response should name the Learner")
	}
	if view.Email == nil || *view.Email != "learner@example.com" {
		t.Errorf("email = %v", view.Email)
	}

	// The contract fixes `Learner { id, email?, created_at }`, and nothing else.
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(got.Body.Bytes(), &keys); err != nil {
		t.Fatal(err)
	}
	for k := range keys {
		switch k {
		case "id", "email", "created_at":
		default:
			t.Errorf("the Learner body carries %q, which the contract does not list", k)
		}
	}
}

// TestSignupResultShape: the contract fixes `SignupResult { learner, signed_in }`.
func TestSignupResultShape(t *testing.T) {
	t.Parallel()

	h := newAuthHarness(t)
	rec := h.post(t, "/api/auth/signup", goodCredentials)

	var got struct {
		Learner  map[string]json.RawMessage `json:"learner"`
		SignedIn *bool                      `json:"signed_in"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.SignedIn == nil {
		t.Fatal("signup must report signed_in")
	}
	if !*got.SignedIn {
		t.Error("the fake provider issues a session, so signed_in should be true")
	}
	if _, ok := got.Learner["id"]; !ok {
		t.Errorf("signup should return the Learner, got %v", got.Learner)
	}
}

// TestMeEndpointIsGone: /api/me overlapped /api/auth/session and was removed
// from the contract.
func TestMeEndpointIsGone(t *testing.T) {
	t.Parallel()

	h := newAuthHarness(t)
	cookie := sessionCookie(t, h.post(t, "/api/auth/signup", goodCredentials))
	if rec := h.get(t, "/api/me", cookie); rec.Code != http.StatusNotFound {
		t.Fatalf("GET /api/me answered %d; it should not exist", rec.Code)
	}
}

func TestSessionEndpointRefusesWithoutACookie(t *testing.T) {
	t.Parallel()

	h := newAuthHarness(t)
	rec := h.get(t, "/api/auth/session")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401: %s", rec.Code, rec.Body.String())
	}
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Error.Code != "unauthenticated" {
		t.Errorf("error code = %q, want unauthenticated", envelope.Error.Code)
	}
}

func TestLogoutClearsTheCookieAndTheSession(t *testing.T) {
	t.Parallel()

	h := newAuthHarness(t)
	cookie := sessionCookie(t, h.post(t, "/api/auth/signup", goodCredentials))

	rec := h.post(t, "/api/auth/logout", "", cookie)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status %d: %s", rec.Code, rec.Body.String())
	}
	cleared := sessionCookie(t, rec)
	if cleared.Value != "" || cleared.MaxAge >= 0 {
		t.Errorf("logout should clear the cookie, got value=%q maxage=%d", cleared.Value, cleared.MaxAge)
	}
	if !cleared.HttpOnly || !cleared.Secure {
		t.Error("the clearing cookie must carry the same flags, or a proxy may not replace the original")
	}

	if got := h.get(t, "/api/auth/session", cookie); got.Code != http.StatusUnauthorized {
		t.Fatalf("a revoked session must be refused, got %d", got.Code)
	}
}

func TestExpiredSessionIsRefusedAndTheCookieIsCleared(t *testing.T) {
	t.Parallel()

	h := newAuthHarness(t)
	cookie := sessionCookie(t, h.post(t, "/api/auth/signup", goodCredentials))
	h.sessions.Expire(h.sessions.Rows()[0].ID)

	rec := h.get(t, "/api/auth/session", cookie)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", rec.Code)
	}
	cleared := sessionCookie(t, rec)
	if cleared.Value != "" {
		t.Error("a dead session's cookie should be cleared so the browser stops sending it")
	}
}

func TestBadCredentialsAreRefused(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		want int
	}{
		{"no body", "", http.StatusBadRequest},
		{"no email", `{"password":"correct horse battery"}`, http.StatusBadRequest},
		{"short password", `{"email":"learner@example.com","password":"short"}`, http.StatusBadRequest},
		{"unknown account", `{"email":"nobody@example.com","password":"correct horse battery"}`, http.StatusInternalServerError},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newAuthHarness(t)
			rec := h.post(t, "/api/auth/login", tc.body)
			if rec.Code != tc.want {
				t.Fatalf("status %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
			if len(h.sessions.Rows()) != 0 {
				t.Error("a refused sign-in must not create a session")
			}
		})
	}
}

// ----------------------------------------------------------- password reset

const resetIssuer = "https://project.supabase.co/auth/v1"

// newResetHarness is newAuthHarness with a real token verifier behind it: the
// reset endpoint's credential is a JWT, so there is nothing to test without one.
func newResetHarness(t *testing.T) (authHarness, *identitytest.Recovery) {
	t.Helper()
	rec := identitytest.NewRecovery(resetIssuer)
	t.Cleanup(rec.Close)

	p := identitytest.NewProvider()
	s := identitytest.NewSessions()
	auth := identity.NewAuthenticator(
		identity.NewJWTVerifier(identity.NewKeySet(rec.JWKSURL(), nil), resetIssuer),
		p, identitytest.NewDirectory(), s,
		identity.Options{SessionTTL: time.Hour, RefreshLeeway: time.Minute})
	api := web.NewAPI(nil, auth, web.CookieOptions{Name: "lp_session", Secure: true, MaxAge: time.Hour})

	r := gin.New()
	api.Mount(r)
	return authHarness{router: r, provider: p, sessions: s}, rec
}

// TestResetPasswordReplacesTheSessionCookie: the browser that resets arrives
// holding a cookie for a session the reset is about to revoke, and must leave
// holding one for a session it did not.
func TestResetPasswordReplacesTheSessionCookie(t *testing.T) {
	t.Parallel()

	h, rec := newResetHarness(t)
	old := sessionCookie(t, h.post(t, "/api/auth/signup", goodCredentials))
	token := rec.Token(h.provider, "learner@example.com")

	body := `{"access_token":"` + token + `","password":"a much better passphrase"}`
	res := h.post(t, "/api/auth/reset-password", body, old)
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body.String())
	}

	var view struct {
		Learner  map[string]json.RawMessage `json:"learner"`
		SignedIn *bool                      `json:"signed_in"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.SignedIn == nil || !*view.SignedIn {
		t.Errorf("the reset should have signed the Learner back in, got %v", view.SignedIn)
	}
	if _, ok := view.Learner["id"]; !ok {
		t.Errorf("the reset should name the Learner, got %v", view.Learner)
	}
	// The recovery token is a credential and must not come back out.
	if strings.Contains(res.Body.String(), token) || strings.Contains(res.Body.String(), "access_token") {
		t.Errorf("the response echoes the reset token:\n%s", res.Body.String())
	}

	fresh := sessionCookie(t, res)
	if fresh.Value == "" || fresh.Value == old.Value {
		t.Fatalf("expected a new session cookie, got %q", fresh.Value)
	}
	if !fresh.HttpOnly || !fresh.Secure {
		t.Error("the replacement cookie must carry the same flags as the original")
	}
	if got := h.get(t, "/api/auth/session", old); got.Code != http.StatusUnauthorized {
		t.Errorf("the pre-reset cookie still works: %d", got.Code)
	}
	if got := h.get(t, "/api/auth/session", fresh); got.Code != http.StatusOK {
		t.Errorf("the post-reset cookie does not work: %d %s", got.Code, got.Body.String())
	}
}

func TestResetPasswordRefusesAnUnusableRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body func(h authHarness, rec *identitytest.Recovery) string
		want int
	}{
		{"no body at all", func(authHarness, *identitytest.Recovery) string { return "" }, http.StatusBadRequest},
		{"no token", func(authHarness, *identitytest.Recovery) string {
			return `{"password":"a much better passphrase"}`
		}, http.StatusBadRequest},
		{"a token that is not a JWT", func(authHarness, *identitytest.Recovery) string {
			return `{"access_token":"not.a.jwt","password":"a much better passphrase"}`
		}, http.StatusUnauthorized},
		{"a weak password", func(h authHarness, rec *identitytest.Recovery) string {
			return `{"access_token":"` + rec.Token(h.provider, "learner@example.com") + `","password":"short"}`
		}, http.StatusBadRequest},
		{"an ordinary sign-in token", func(h authHarness, rec *identitytest.Recovery) string {
			claims := rec.Claims("learner@example.com")
			claims["amr"] = []any{map[string]any{"method": "password"}}
			token := rec.Sign(claims)
			h.provider.IssueRecoveryToken(token, "learner@example.com")
			return `{"access_token":"` + token + `","password":"a much better passphrase"}`
		}, http.StatusUnauthorized},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, rec := newResetHarness(t)
			cookie := sessionCookie(t, h.post(t, "/api/auth/signup", goodCredentials))

			res := h.post(t, "/api/auth/reset-password", tc.body(h, rec), cookie)
			if res.Code != tc.want {
				t.Fatalf("status %d, want %d: %s", res.Code, tc.want, res.Body.String())
			}
			var envelope struct {
				Error struct{ Code, Message string } `json:"error"`
			}
			if err := json.Unmarshal(res.Body.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope.Error.Code == "" || envelope.Error.Message == "" {
				t.Errorf("a refusal must carry the error envelope, got %s", res.Body.String())
			}
			// A refused reset changes nothing: the session the browser had still works.
			if got := h.get(t, "/api/auth/session", cookie); got.Code != http.StatusOK {
				t.Errorf("a refused reset ended a live session: %d", got.Code)
			}
			if len(h.provider.PasswordsSet) != 0 {
				t.Errorf("a refused reset changed the password: %v", h.provider.PasswordsSet)
			}
		})
	}
}

// TestSameSiteNoneIsOptInAndForcesSecure covers the split-origin deployment:
// a frontend and an API on different registrable domains, where a Lax cookie is
// simply never sent and nothing in the browser says so.
//
// The pairing with Secure is not a nicety. A `SameSite=None` cookie without it
// is dropped by every browser, which produces precisely the symptom the setting
// was chosen to avoid — so it is forced rather than trusted to configuration.
//
// Partitioned is forced for the same reason, and was learned the same way. A
// `SameSite=None` cookie is by definition third-party, and Chrome blocks those
// by user preference: it accepted the login, refused the `Set-Cookie`, and left
// the Learner staring at the sign-in form one navigation later, apparently
// having signed in. CHIPS is what makes the session survive that.
func TestSameSiteNoneIsOptInAndForcesSecure(t *testing.T) {
	t.Parallel()

	p := identitytest.NewProvider()
	auth := identity.NewAuthenticator(nil, p, identitytest.NewDirectory(), identitytest.NewSessions(),
		identity.Options{SessionTTL: time.Hour, RefreshLeeway: time.Minute})
	api := web.NewAPI(nil, auth, web.CookieOptions{
		Name:     "lp_session",
		Secure:   false, // as SESSION_COOKIE_INSECURE=true would leave it
		SameSite: http.SameSiteNoneMode,
		MaxAge:   time.Hour,
	})
	r := gin.New()
	api.Mount(r)
	h := authHarness{router: r, provider: p}

	// Signup rather than login: this fake only knows accounts it has created.
	rec := h.post(t, "/api/auth/signup", goodCredentials)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	c := sessionCookie(t, rec)
	if c.SameSite != http.SameSiteNoneMode {
		t.Errorf("SameSite = %v, want None", c.SameSite)
	}
	if !c.Secure {
		t.Error("SameSite=None without Secure is dropped by browsers; Secure must be forced on")
	}
	if !c.Partitioned {
		t.Error("SameSite=None without Partitioned is blocked wherever third-party cookies are; Partitioned must be forced on")
	}

	// A clear has to name the same jar as the cookie it is clearing, or signing
	// out leaves the session in place.
	out := h.post(t, "/api/auth/logout", "", c)
	if out.Code != http.StatusNoContent {
		t.Fatalf("logout status %d: %s", out.Code, out.Body.String())
	}
	cleared := sessionCookie(t, out)
	if cleared.Value != "" || cleared.MaxAge >= 0 {
		t.Fatalf("logout did not clear the cookie: %+v", cleared)
	}
	if !cleared.Partitioned || !cleared.Secure || cleared.SameSite != http.SameSiteNoneMode {
		t.Errorf("the clear must match the attributes that set it, got Partitioned=%v Secure=%v SameSite=%v",
			cleared.Partitioned, cleared.Secure, cleared.SameSite)
	}
}
