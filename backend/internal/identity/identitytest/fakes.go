// Package identitytest provides in-memory stand-ins for the pieces
// internal/identity depends on, so that the credential-to-Learner path can be
// tested without a database or a live Supabase project.
package identitytest

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/identity"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

// Directory is an in-memory LearnerDirectory.
type Directory struct {
	mu        sync.Mutex
	bySubject map[string]domain.Learner
	byID      map[string]domain.Learner
	next      int
	// AgentSeen records the client names passed to TouchAgent.
	AgentSeen []string
}

// NewDirectory returns an empty Directory.
func NewDirectory() *Directory {
	return &Directory{bySubject: map[string]domain.Learner{}, byID: map[string]domain.Learner{}}
}

// EnsureLearner implements identity.LearnerDirectory.
func (d *Directory) EnsureLearner(_ context.Context, authSubject, email string) (domain.Learner, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if l, ok := d.bySubject[authSubject]; ok {
		if email != "" {
			l.Email = email
			d.bySubject[authSubject] = l
			d.byID[l.ID] = l
		}
		return l, nil
	}
	d.next++
	l := domain.Learner{
		ID:          fmt.Sprintf("00000000-0000-0000-0000-%012d", d.next),
		AuthSubject: authSubject,
		Email:       email,
		CreatedAt:   time.Now().UTC(),
	}
	d.bySubject[authSubject] = l
	d.byID[l.ID] = l
	return l, nil
}

// GetLearner implements identity.LearnerDirectory.
func (d *Directory) GetLearner(_ context.Context, learnerID string) (domain.Learner, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	l, ok := d.byID[learnerID]
	if !ok {
		return domain.Learner{}, store.ErrNotFound
	}
	return l, nil
}

// TouchAgent implements identity.LearnerDirectory.
func (d *Directory) TouchAgent(_ context.Context, learnerID, clientName string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.AgentSeen = append(d.AgentSeen, clientName)
	l := d.byID[learnerID]
	now := time.Now().UTC()
	l.AgentLastSeenAt = &now
	if clientName != "" {
		l.AgentClientName = clientName
	}
	d.byID[learnerID] = l
	d.bySubject[l.AuthSubject] = l
	return nil
}

// Sessions is an in-memory SessionStore. The map is keyed by the hex of the
// token hash, mirroring the real store's unique index on token_hash.
type Sessions struct {
	mu   sync.Mutex
	rows map[string]*store.WebSession
	next int
	// Revoked records which session ids were revoked, in order.
	Revoked []string
}

// NewSessions returns an empty Sessions.
func NewSessions() *Sessions {
	return &Sessions{rows: map[string]*store.WebSession{}}
}

// CreateWebSession implements identity.SessionStore.
func (s *Sessions) CreateWebSession(_ context.Context, learnerID string, tokenHash []byte, access, refresh string, providerExpiresAt, expiresAt time.Time, _ string) (store.WebSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	ws := &store.WebSession{
		ID:                   fmt.Sprintf("session-%d", s.next),
		LearnerID:            learnerID,
		ProviderAccessToken:  access,
		ProviderRefreshToken: refresh,
		ProviderExpiresAt:    providerExpiresAt,
		ExpiresAt:            expiresAt,
		LastSeenAt:           time.Now().UTC(),
	}
	s.rows[hex.EncodeToString(tokenHash)] = ws
	return *ws, nil
}

// WebSessionByTokenHash implements identity.SessionStore. Revoked and expired
// sessions are absent, exactly as the SQL makes them.
func (s *Sessions) WebSessionByTokenHash(_ context.Context, tokenHash []byte) (store.WebSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ws, ok := s.rows[hex.EncodeToString(tokenHash)]
	if !ok {
		return store.WebSession{}, store.ErrNotFound
	}
	if s.isRevoked(ws.ID) || !ws.ExpiresAt.After(time.Now()) {
		return store.WebSession{}, store.ErrNotFound
	}
	return *ws, nil
}

func (s *Sessions) isRevoked(id string) bool {
	for _, r := range s.Revoked {
		if r == id {
			return true
		}
	}
	return false
}

// UpdateProviderTokens implements identity.SessionStore.
func (s *Sessions) UpdateProviderTokens(_ context.Context, sessionID, access, refresh string, providerExpiresAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ws := range s.rows {
		if ws.ID == sessionID {
			ws.ProviderAccessToken = access
			ws.ProviderRefreshToken = refresh
			ws.ProviderExpiresAt = providerExpiresAt
			return nil
		}
	}
	return store.ErrNotFound
}

// TouchWebSession implements identity.SessionStore.
func (s *Sessions) TouchWebSession(_ context.Context, sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ws := range s.rows {
		if ws.ID == sessionID {
			ws.LastSeenAt = time.Now().UTC()
		}
	}
	return nil
}

// RevokeWebSession implements identity.SessionStore.
func (s *Sessions) RevokeWebSession(_ context.Context, sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Revoked = append(s.Revoked, sessionID)
	return nil
}

// RevokeAllForLearner implements identity.SessionStore, counting only the rows
// it actually ended, exactly as the SQL does.
func (s *Sessions) RevokeAllForLearner(_ context.Context, learnerID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, ws := range s.rows {
		if ws.LearnerID != learnerID || s.isRevoked(ws.ID) || !ws.ExpiresAt.After(time.Now()) {
			continue
		}
		s.Revoked = append(s.Revoked, ws.ID)
		n++
	}
	return n, nil
}

// LiveFor reports how many of a Learner's sessions are still usable.
func (s *Sessions) LiveFor(learnerID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, ws := range s.rows {
		if ws.LearnerID == learnerID && !s.isRevoked(ws.ID) && ws.ExpiresAt.After(time.Now()) {
			n++
		}
	}
	return n
}

// StoredTokenHashes returns the hex of every stored token hash, so a test can
// prove the cookie value itself was never written.
func (s *Sessions) StoredTokenHashes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.rows))
	for k := range s.rows {
		out = append(out, k)
	}
	return out
}

// Rows returns a copy of every stored session.
func (s *Sessions) Rows() []store.WebSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]store.WebSession, 0, len(s.rows))
	for _, ws := range s.rows {
		out = append(out, *ws)
	}
	return out
}

// Expire moves a session's expiry into the past.
func (s *Sessions) Expire(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ws := range s.rows {
		if ws.ID == sessionID {
			ws.ExpiresAt = time.Now().Add(-time.Minute)
		}
	}
}

// SetProviderExpiry moves a session's provider token expiry, to exercise the
// transparent refresh.
func (s *Sessions) SetProviderExpiry(sessionID string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ws := range s.rows {
		if ws.ID == sessionID {
			ws.ProviderExpiresAt = at
		}
	}
}

// Provider is an in-memory identity provider.
type Provider struct {
	mu sync.Mutex
	// Accounts maps email to password.
	Accounts map[string]string
	// RefreshFails makes Refresh return an error, as a provider that has
	// revoked the session would.
	RefreshFails bool
	// Refreshes counts successful refreshes.
	Refreshes int
	// SignedOut records the access tokens passed to SignOut.
	SignedOut []string
	// SignInFails makes SignIn fail even with the right password, as a provider
	// rate-limiting the token endpoint does. It is how the reset path's "the
	// password changed but no session could be opened" branch is reached.
	SignInFails bool

	// RecoveryTokens maps a recovery access token onto the email it was issued
	// for. A token that is absent is one the provider no longer honours —
	// superseded by a newer reset link, or spent — which is the state a
	// signature check cannot see.
	RecoveryTokens map[string]string
	// UserReads records the tokens passed to CurrentUser, so a test can prove
	// the provider was not reached at all.
	UserReads []string
	// PasswordsSet records every SetPassword call, in order.
	PasswordsSet []RecordedPassword
	// SignedOutEverywhere records the tokens passed to SignOutEverywhere.
	SignedOutEverywhere []string
	// Authorizations is what the OAuth server will say about each pending
	// authorization id. An id that is absent is unknown, exactly as an expired
	// one is.
	Authorizations map[string]identity.AuthorizationRequest
	// ConsentUnavailable makes both consent calls fail the way an unreachable
	// provider does.
	ConsentUnavailable bool
	// ConsentTokens records the access token each consent call was made with,
	// so a test can prove it was the session's and not the anon key's.
	ConsentTokens []string
	// Decisions records every answer the fake was asked to record.
	Decisions []RecordedDecision
	next      int
}

// A RecordedDecision is one call to DecideAuthorization.
type RecordedDecision struct {
	AuthorizationID string
	Decision        identity.Decision
}

// A RecordedPassword is one call to SetPassword.
type RecordedPassword struct {
	Email    string
	Password string
}

// NewProvider returns a Provider with no accounts.
func NewProvider() *Provider {
	return &Provider{
		Accounts:       map[string]string{},
		Authorizations: map[string]identity.AuthorizationRequest{},
		RecoveryTokens: map[string]string{},
	}
}

// Subject is the account id this fake gives the holder of an email address. It
// is exported because a test that signs a recovery token has to put the same
// value in `sub`, or the token names an account the provider has never heard of.
func Subject(email string) string { return "provider-user-" + email }

// IssueRecoveryToken tells the fake to honour token as a live recovery token
// for email, the way mailing a reset link does.
func (p *Provider) IssueRecoveryToken(token, email string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.RecoveryTokens[token] = email
}

// SupersedeRecoveryToken makes the fake stop honouring a token whose signature
// is still perfectly good — a link the Learner asked to replace.
func (p *Provider) SupersedeRecoveryToken(token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.RecoveryTokens, token)
}

// ErrRejected is what the fake provider returns for bad credentials.
var ErrRejected = errors.New("invalid credentials")

// SignUp implements identity.Provider.
func (p *Provider) SignUp(_ context.Context, email, password string) (identity.ProviderSession, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, exists := p.Accounts[email]; exists {
		return identity.ProviderSession{}, ErrRejected
	}
	p.Accounts[email] = password
	return p.issue(email), nil
}

// SignIn implements identity.Provider.
func (p *Provider) SignIn(_ context.Context, email, password string) (identity.ProviderSession, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.SignInFails {
		return identity.ProviderSession{}, ErrRejected
	}
	if stored, ok := p.Accounts[email]; !ok || stored != password {
		return identity.ProviderSession{}, ErrRejected
	}
	return p.issue(email), nil
}

// CurrentUser implements identity.Provider. A token the fake no longer holds is
// refused exactly as a superseded reset link is.
func (p *Provider) CurrentUser(_ context.Context, accessToken string) (identity.ProviderUser, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.UserReads = append(p.UserReads, accessToken)
	email, ok := p.RecoveryTokens[accessToken]
	if !ok {
		return identity.ProviderUser{}, apierr.Unauthenticated(
			"That password-reset link is no longer valid. Ask for a new one and use the newest email.")
	}
	return identity.ProviderUser{ID: Subject(email), Email: email}, nil
}

// SetPassword implements identity.Provider.
func (p *Provider) SetPassword(_ context.Context, accessToken, password string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	email, ok := p.RecoveryTokens[accessToken]
	if !ok {
		return apierr.Unauthenticated(
			"That password-reset link is no longer valid. Ask for a new one and use the newest email.")
	}
	p.Accounts[email] = password
	p.PasswordsSet = append(p.PasswordsSet, RecordedPassword{Email: email, Password: password})
	return nil
}

// SignOutEverywhere implements identity.Provider. Every recovery token for the
// account stops being honoured, which is what a global sign-out does to the
// sessions those tokens belong to.
func (p *Provider) SignOutEverywhere(_ context.Context, accessToken string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.SignedOutEverywhere = append(p.SignedOutEverywhere, accessToken)
	if email, ok := p.RecoveryTokens[accessToken]; ok {
		for token, owner := range p.RecoveryTokens {
			if owner == email {
				delete(p.RecoveryTokens, token)
			}
		}
	}
	return nil
}

// Refresh implements identity.Provider.
func (p *Provider) Refresh(_ context.Context, refreshToken string) (identity.ProviderSession, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.RefreshFails {
		return identity.ProviderSession{}, ErrRejected
	}
	p.Refreshes++
	p.next++
	return identity.ProviderSession{
		AccessToken:  fmt.Sprintf("provider-access-%d", p.next),
		RefreshToken: refreshToken + "-next",
		ExpiresAt:    time.Now().Add(time.Hour),
		User:         identity.ProviderUser{ID: "provider-user", Email: "learner@example.com"},
	}, nil
}

// SignOut implements identity.Provider.
func (p *Provider) SignOut(_ context.Context, accessToken string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.SignedOut = append(p.SignedOut, accessToken)
	return nil
}

// AuthorizationDetails implements identity.Provider.
func (p *Provider) AuthorizationDetails(_ context.Context, accessToken, authorizationID string) (identity.AuthorizationRequest, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	request, err := p.authorization(accessToken, authorizationID)
	if err != nil {
		return identity.AuthorizationRequest{}, err
	}
	return request, nil
}

// DecideAuthorization implements identity.Provider. The redirect it returns is
// shaped like the provider's: the same target either way, telling the Agent
// what happened.
func (p *Provider) DecideAuthorization(_ context.Context, accessToken, authorizationID string, decision identity.Decision) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	request, err := p.authorization(accessToken, authorizationID)
	if err != nil {
		return "", err
	}
	p.Decisions = append(p.Decisions, RecordedDecision{AuthorizationID: authorizationID, Decision: decision})
	if decision == identity.DecisionDeny {
		return request.RedirectURI + "?error=access_denied", nil
	}
	return request.RedirectURI + "?code=fake-authorization-code", nil
}

func (p *Provider) authorization(accessToken, authorizationID string) (identity.AuthorizationRequest, error) {
	if p.ConsentUnavailable {
		return identity.AuthorizationRequest{}, apierr.Unavailable("The identity provider could not be reached.")
	}
	p.ConsentTokens = append(p.ConsentTokens, accessToken)
	request, ok := p.Authorizations[authorizationID]
	if !ok {
		return identity.AuthorizationRequest{}, apierr.NotFound(
			"That authorization request is unknown or has expired. Start connecting the Agent again.")
	}
	if request.AuthorizationID == "" {
		request.AuthorizationID = authorizationID
	}
	if request.Scopes == nil {
		request.Scopes = []string{}
	}
	return request, nil
}

func (p *Provider) issue(email string) identity.ProviderSession {
	p.next++
	return identity.ProviderSession{
		AccessToken:  fmt.Sprintf("provider-access-%d", p.next),
		RefreshToken: fmt.Sprintf("provider-refresh-%d", p.next),
		ExpiresAt:    time.Now().Add(time.Hour),
		User:         identity.ProviderUser{ID: "provider-user-" + email, Email: email},
	}
}
