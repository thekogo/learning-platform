package store

import (
	"context"
	"fmt"
	"time"
)

// A WebSession is one browser session. The cookie holds an opaque token; this
// row holds its hash and the identity provider's tokens, which never leave the
// server.
type WebSession struct {
	ID                   string
	LearnerID            string
	ProviderAccessToken  string
	ProviderRefreshToken string
	ProviderExpiresAt    time.Time
	ExpiresAt            time.Time
	LastSeenAt           time.Time
}

// CreateWebSession stores a new browser session. tokenHash is the SHA-256 of
// the value put in the cookie: a database leak must not be a session leak, so
// the token itself is never written.
func (s *Store) CreateWebSession(ctx context.Context, learnerID string, tokenHash []byte, access, refresh string, providerExpiresAt, expiresAt time.Time, userAgent string) (WebSession, error) {
	const q = `
insert into web_sessions (learner_id, token_hash, provider_access_token,
                          provider_refresh_token, provider_expires_at, user_agent, expires_at)
values ($1::uuid, $2, $3, $4, $5, $6, $7)
returning id::text, learner_id::text, provider_access_token, provider_refresh_token,
          provider_expires_at, expires_at, last_seen_at`

	var ws WebSession
	err := s.db.QueryRow(ctx, q, learnerID, tokenHash, access, refresh, providerExpiresAt, userAgent, expiresAt).
		Scan(&ws.ID, &ws.LearnerID, &ws.ProviderAccessToken, &ws.ProviderRefreshToken,
			&ws.ProviderExpiresAt, &ws.ExpiresAt, &ws.LastSeenAt)
	if err != nil {
		return WebSession{}, fmt.Errorf("creating web session: %w", err)
	}
	return ws, nil
}

// WebSessionByTokenHash looks up a live session. Revoked and expired sessions
// are simply absent.
func (s *Store) WebSessionByTokenHash(ctx context.Context, tokenHash []byte) (WebSession, error) {
	const q = `
select id::text, learner_id::text, provider_access_token, provider_refresh_token,
       provider_expires_at, expires_at, last_seen_at
  from web_sessions
 where token_hash = $1 and revoked_at is null and expires_at > now()`

	var ws WebSession
	err := s.db.QueryRow(ctx, q, tokenHash).Scan(
		&ws.ID, &ws.LearnerID, &ws.ProviderAccessToken, &ws.ProviderRefreshToken,
		&ws.ProviderExpiresAt, &ws.ExpiresAt, &ws.LastSeenAt)
	if noRows(err) {
		return WebSession{}, ErrNotFound
	}
	if err != nil {
		return WebSession{}, fmt.Errorf("reading web session: %w", err)
	}
	return ws, nil
}

// UpdateProviderTokens stores refreshed identity-provider tokens against a
// session. The cookie is untouched: a refresh is invisible to the browser.
func (s *Store) UpdateProviderTokens(ctx context.Context, sessionID, access, refresh string, providerExpiresAt time.Time) error {
	const q = `
update web_sessions
   set provider_access_token = $2, provider_refresh_token = $3, provider_expires_at = $4
 where id = $1::uuid and revoked_at is null`

	tag, err := s.db.Exec(ctx, q, sessionID, access, refresh, providerExpiresAt)
	if err != nil {
		return fmt.Errorf("updating provider tokens: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// TouchWebSession moves last_seen_at forward, at most once a minute so an
// active tab does not turn every read into a write.
func (s *Store) TouchWebSession(ctx context.Context, sessionID string) error {
	const q = `
update web_sessions set last_seen_at = now()
 where id = $1::uuid and last_seen_at < now() - interval '1 minute'`

	if _, err := s.db.Exec(ctx, q, sessionID); err != nil {
		return fmt.Errorf("touching web session: %w", err)
	}
	return nil
}

// RevokeWebSession ends one session. The row stays: it is the record that the
// session existed.
func (s *Store) RevokeWebSession(ctx context.Context, sessionID string) error {
	const q = `update web_sessions set revoked_at = now() where id = $1::uuid and revoked_at is null`
	if _, err := s.db.Exec(ctx, q, sessionID); err != nil {
		return fmt.Errorf("revoking web session: %w", err)
	}
	return nil
}

// RevokeAllForLearner ends every live session one Learner has, and reports how
// many there were. It is what a password reset means: whoever knew the old
// password is signed out everywhere, including on the device that was taken.
//
// Already-revoked and expired rows are left alone, so the count is the number
// of sessions this call actually ended.
func (s *Store) RevokeAllForLearner(ctx context.Context, learnerID string) (int, error) {
	const q = `
update web_sessions set revoked_at = now()
 where learner_id = $1::uuid and revoked_at is null and expires_at > now()`

	tag, err := s.db.Exec(ctx, q, learnerID)
	if err != nil {
		return 0, fmt.Errorf("revoking every web session for a learner: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
