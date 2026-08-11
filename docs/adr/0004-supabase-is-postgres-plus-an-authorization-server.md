# Every read and write goes through Go; Supabase is Postgres plus an authorization server

The browser never talks to the database. Next.js calls the Go backend, Go talks to Postgres,
and the same is true of the MCP endpoint — one code path, one place where the content rules
from the Agent tools are enforced. We therefore use almost none of Supabase: no RLS as an
authorization mechanism, no `supabase-js`, no auto-generated REST, no realtime. Supabase is
a managed Postgres and an OAuth 2.1 authorization server, and nothing else.

Letting the frontend reach Supabase directly would create a second write path that has to
re-implement the same rules in a second language — and forking, version pinning, and
idempotency are not expressible as RLS policies anyway. Two enforcement points drift apart
within a month.

## Considered options

- **Neon for data, a dedicated provider for auth.** Genuinely attractive: Neon Auth is only
  an end-user auth service and cannot act as an authorization server for third-party MCP
  clients, so this means Neon plus Auth0, WorkOS, Clerk, Logto, or Ory Hydra. Auth0's
  MCP support (GA May 2026) even offers a resource-parameter compatibility mode that fixes
  the RFC 8707 gap Supabase leaves us with (see [phase-0-findings](../phase-0-findings.md)).
  Rejected for now because it adds a third vendor and a bill to a product with no users,
  when Supabase's OAuth server is free and already verified.
- **Supabase with RLS, frontend talking straight to the database.** This is what Supabase is
  designed for, and rejecting it is the surprising part of this decision. Rejected for the
  two-write-paths reason above.

## Amended: the browser does not talk to Supabase either

Originally the frontend was to use Supabase's auth client to sign in. It does not. Go is a
backend-for-frontend: it calls Supabase Auth server-side, stores the provider tokens in
`web_sessions`, and gives the browser an opaque `HttpOnly` cookie. No `supabase-js` anywhere.

Identity still belongs to Supabase, and must — the Agent's OAuth consent flow authenticates
against the same user store, so a separate Go-owned password table would produce two
accounts for one person, with no way to link them. Go owns the channel, not the identity.

Worth it because a provider token never reaches browser storage, and because swapping the
identity provider becomes a backend-only change. The cost is that signup, login, logout,
session refresh, and eventually password reset all have to be proxied by hand.

## Amended: a recovery token reaches the browser, because Supabase puts it there

Password reset is the one flow where a provider token is visible to the browser, and this is
not a relaxation of the rule above. Supabase's recovery email links to Supabase, which verifies
the token itself and then redirects to our site root with an access token and a refresh token
in the URL fragment. Nothing we do decides that — by the time our code runs, the credential has
already arrived.

The frontend therefore does the only useful thing left: strips the fragment from the URL before
issuing any request, holds the access token in memory, and posts it to Go. Go verifies the JWT
against the same JWKS the Agent path uses, additionally requiring `aud: authenticated` and an
`amr` entry of `otp` so an ordinary login session cannot be replayed as a reset. It then sets
the password through Supabase, revokes every `web_sessions` row for that Learner, and calls
Supabase's global logout so the refresh token that travelled through the URL dies. The rule
holds: the frontend still never *calls* Supabase. It receives from a redirect and hands the
result to Go.

The considered alternative was to rewrite the recovery email template so the link points at Go
carrying `token_hash`, and no token touches the browser at all. It is the cleaner design and
Supabase documents it. Rejected for now because the template would then live in the Supabase
dashboard rather than in this repository — configuration outside version control, which fails
silently when it drifts. Revisit when self-service reset arrives and Go sends the mail itself,
at which point the template moves in here anyway.

## Consequences

- **Portability is a standing constraint, not an aspiration.** Plain SQL over `pgx` with
  migration files; no Supabase client library in the Go code; no logic that lives in RLS.
  Held to, moving to Neon is a `pg_dump`, and the only real work of leaving is replacing the
  authorization server.
- Authorization is entirely the Go backend's job. This is forced regardless: Supabase's
  OAuth server has no scope management yet, so tokens carry full user privileges.
- Supabase's OAuth server is still in beta and free during it. Both facts can change, and
  the exit path above is what makes that survivable.
