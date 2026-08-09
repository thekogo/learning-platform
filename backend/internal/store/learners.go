package store

import (
	"context"
	"fmt"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// EnsureLearner maps an authorization-server subject onto a Learner, creating
// the row on first sight.
//
// The subject is copied in rather than referenced as a foreign key into
// Supabase's auth.users, so replacing the authorization server touches this
// column and nothing else.
func (s *Store) EnsureLearner(ctx context.Context, authSubject, email string) (domain.Learner, error) {
	const q = `
insert into learners (auth_subject, email)
values ($1, nullif($2, ''))
on conflict (auth_subject) do update
  set email = coalesce(nullif(excluded.email, ''), learners.email)
returning id::text, auth_subject, coalesce(email, ''), agent_last_seen_at,
          coalesce(agent_client_name, ''), created_at`

	var l domain.Learner
	err := s.db.QueryRow(ctx, q, authSubject, email).Scan(
		&l.ID, &l.AuthSubject, &l.Email, &l.AgentLastSeenAt, &l.AgentClientName, &l.CreatedAt)
	if err != nil {
		return domain.Learner{}, fmt.Errorf("ensuring learner: %w", err)
	}
	return l, nil
}

// GetLearner reads one Learner by id.
func (s *Store) GetLearner(ctx context.Context, learnerID string) (domain.Learner, error) {
	const q = `
select id::text, auth_subject, coalesce(email, ''), agent_last_seen_at,
       coalesce(agent_client_name, ''), created_at
from learners where id = $1::uuid`

	var l domain.Learner
	err := s.db.QueryRow(ctx, q, learnerID).Scan(
		&l.ID, &l.AuthSubject, &l.Email, &l.AgentLastSeenAt, &l.AgentClientName, &l.CreatedAt)
	if noRows(err) {
		return domain.Learner{}, ErrNotFound
	}
	if err != nil {
		return domain.Learner{}, fmt.Errorf("reading learner: %w", err)
	}
	return l, nil
}

// TouchAgent records that the Learner's Agent was seen just now. The client
// name is only overwritten when the Agent announced one, so a tool call that
// carries no clientInfo does not erase what `initialize` reported.
func (s *Store) TouchAgent(ctx context.Context, learnerID, clientName string) error {
	const q = `
update learners
   set agent_last_seen_at = now(),
       agent_client_name  = coalesce(nullif($2, ''), agent_client_name)
 where id = $1::uuid`

	if _, err := s.db.Exec(ctx, q, learnerID, clientName); err != nil {
		return fmt.Errorf("recording agent connection: %w", err)
	}
	return nil
}

// AgentConnection is what the onboarding page needs to know.
type AgentConnection struct {
	LastSeenAt *time.Time
	ClientName string
}

// AgentConnectionFor reads the Learner's Agent connection state.
func (s *Store) AgentConnectionFor(ctx context.Context, learnerID string) (AgentConnection, error) {
	const q = `select agent_last_seen_at, coalesce(agent_client_name, '') from learners where id = $1::uuid`

	var c AgentConnection
	err := s.db.QueryRow(ctx, q, learnerID).Scan(&c.LastSeenAt, &c.ClientName)
	if noRows(err) {
		return AgentConnection{}, ErrNotFound
	}
	if err != nil {
		return AgentConnection{}, fmt.Errorf("reading agent connection: %w", err)
	}
	return c, nil
}
