-- Browser sessions for the website. The browser never holds an identity-provider
-- token: it holds an opaque id, and the provider's tokens stay server-side.
-- See ADR-0004.

begin;

create table web_sessions (
  id                  uuid primary key default gen_random_uuid(),
  learner_id          uuid        not null references learners (id) on delete cascade,
  -- Opaque value in the cookie, stored hashed so a database leak is not a
  -- session leak.
  token_hash          bytea       not null unique,
  -- Identity-provider tokens, never sent to the browser.
  provider_access_token  text     not null,
  provider_refresh_token text     not null,
  provider_expires_at    timestamptz not null,
  user_agent          text        not null default '',
  created_at          timestamptz not null default now(),
  last_seen_at        timestamptz not null default now(),
  expires_at          timestamptz not null,
  revoked_at          timestamptz
);

create index web_sessions_learner_idx on web_sessions (learner_id)
  where revoked_at is null;
create index web_sessions_expiry_idx on web_sessions (expires_at);

commit;
