package identity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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

// A Provider is the identity provider's password endpoints, proxied
// server-side. Identity belongs to the provider — the Agent's OAuth consent
// flow authenticates against the same user store, so a Go-owned password table
// would produce two accounts for one person (ADR-0004, amended). Go owns the
// channel, not the identity.
type Provider interface {
	SignUp(ctx context.Context, email, password string) (ProviderSession, error)
	SignIn(ctx context.Context, email, password string) (ProviderSession, error)
	Refresh(ctx context.Context, refreshToken string) (ProviderSession, error)
	SignOut(ctx context.Context, accessToken string) error
}

// SupabaseAuth talks to Supabase Auth's REST API by hand.
//
// Deliberately not a Supabase client library: ADR-0004 makes portability a
// standing constraint, and four HTTP calls are a smaller hostage than a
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

func (s *SupabaseAuth) post(ctx context.Context, path, bearer string, body any, out any) error {
	if s.baseURL == "" || s.anonKey == "" {
		return ErrProviderUnconfigured
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return apierr.Internal(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return apierr.Internal(err)
	}
	req.Header.Set("Content-Type", "application/json")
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
		return providerError(resp.StatusCode, raw)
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

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
