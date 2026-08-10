# Checkpoint — 2026-08-10

Where the project stands and what to pick up next. Design decisions are not repeated here;
they live in the documents linked below and those are authoritative.

## Read these first, in this order

| File | What it is |
| --- | --- |
| [CONTEXT.md](./CONTEXT.md) | The ubiquitous language. Use these words exactly. |
| [requirement.md](./requirement.md) | What the product is and what it deliberately is not |
| [docs/delivery-phases.md](./docs/delivery-phases.md) | Phase 0 / 1 / 1.5, and everything deferred with its reason |
| [docs/api-contract.md](./docs/api-contract.md) | The frontend/backend contract, plus 5 configuration prerequisites |
| [supabase/README.md](./supabase/README.md) | The Supabase-only SQL, and the dashboard settings no API can reach |
| [docs/adr/](./docs/adr/) | Four decisions and why. ADR-0004 carries the portability constraints. |
| [docs/phase-0-findings.md](./docs/phase-0-findings.md) | Measured facts about MCP clients and Supabase auth |
| [docs/backend-verification-checklist.md](./docs/backend-verification-checklist.md) | The curl runbook for first contact with a real Supabase project |

## Done

**Design.** 26 questions worked through and settled. Glossary written, four ADRs recorded,
phases and deferrals documented with reasons so nothing gets re-litigated.

**Phase 0 spikes — both answered, neither invalidated a decision.**
- Claude Code 2.1.226 speaks MCP `2025-11-25`. A pure `2026-07-28` server fails hard with no
  fallback, so the `initialize` handshake is mandatory; sessions, the GET stream, and
  resumability are all skippable at no observable cost. Measured with a raw-logging probe.
- Supabase does not implement RFC 8707, but a Custom Access Token Hook can stamp `aud`,
  which satisfies the spec for a single-resource project. Supabase has no scope management
  yet, so authorization is entirely the Go backend's job.

**Phase 1 code — written, self-consistent, and green.**
- `migrations/` — 4 migrations, verified to round-trip up → down → up.
- `backend/` — Go 1.25.0, Gin, pgx, official MCP go-sdk. Layered domain → store → service →
  web + mcpsrv. `go build`, `go vet`, and `go test ./...` all clean, including integration
  against a real Postgres 16 in Docker using the actual migration files.
- `frontend/` — Next.js 16, TanStack Query, Tailwind. Six screens, all states handled.
  `tsc`, `eslint`, and 55 tests clean; the static export builds.

Both were verified by running the commands directly, not by trusting the build reports.

**The Supabase project is configured** as far as SQL reaches — migrations applied, the Data
API taken away from `anon`/`authenticated`, the access-token hook created. Checklist steps 1
and 2 pass against it, and the Auth proxy's wire assumptions all held. What that first
contact taught is in [phase-0-findings](./docs/phase-0-findings.md); the Supabase-only SQL
and the dashboard settings are in [supabase/README.md](./supabase/README.md).

**The consent screen is built, both halves.** Supabase ships no consent UI and redirects the
Learner to a page we host — a Phase 1 requirement nobody knew about until the project
existed. Two backend endpoints proxying with the Learner's own token, one frontend screen,
no `supabase-js` anywhere.

**`types.ts` has been diffed against the Go structs** (was step 5). Two real mismatches, both
fixed: `enrollment/reset` returns the Enrollment bare and was typed as a wrapper, and
`question_id` is nullable in the contract but was flattened to `""` in Go and typed as
always-present in TypeScript — while being used as a React key in two places.

## Not done — and this is the important part

**Nothing has met anything real.** The frontend's only counterparty is still its MSW mock,
and nothing is deployed. The Auth proxy has now been checked against live Supabase, but
every route in `internal/web` still answers only to tests.

**Our own consent screen has never met a real authorization.** Every other party in the OAuth
flow now has — registration, authorize, approve, code exchange, refresh, and the `aud` the
hook stamps — but all of that was driven with curl. The screen itself, and the two endpoints
behind it, have only ever answered their tests.

## Next steps, in order

1. ~~**Commit.**~~ ~~**Create the Supabase project.**~~ ~~**Build the consent screen.**~~
   ~~**Diff `types.ts` against the Go structs.**~~ Done.
2. **One dashboard setting is left:** **Site URL and Authorization Path**
   (`/oauth/consent`), which need the domain below. It currently points at
   `http://localhost:3000`, which is the default and not a deliberate choice.

   Email confirmation off, the access-token hook, and dynamic client registration are all
   done and all verified against the live project. Turning confirmation off closed the
   orphan-Learner trap on its own — a duplicate signup answers 422 `user_already_exists`,
   which the proxy now maps to a conflict.

   **The whole OAuth flow has been run**, from a terminal, end to end: a client registered
   itself, an authorization was approved, the code was exchanged, and the token came back
   carrying the `aud` the hook stamped — and still carrying it after a refresh. The Agent and
   the website resolve to the same `sub`, which is what the product rests on. It also found
   that `authorization_id` is not a UUID and that both halves of our own code were refusing
   every real consent link; both are fixed. See
   [phase-0-findings](./docs/phase-0-findings.md).
3. **Register a domain and put both halves under one apex** — `app.` on Firebase Hosting,
   `api.` mapped to Cloud Run (prerequisite 1). Skip this and the session cookie is never
   sent and nobody can sign in, on any deployment. This is what everything else waits on.
4. **Deploy.** `npm run build` in `frontend/` writes `out/`; `firebase.json` is written and
   points at it. Then set the audience the hook stamps, which cannot be known until the API
   has a URL:
   ```sql
   insert into public.mcp_token_audience (audience)
   values ('https://api.example.com/mcp')
   on conflict (id) do update set audience = excluded.audience, updated_at = now();
   ```
5. **Work down [the verification checklist](./docs/backend-verification-checklist.md)** from
   step 3. Steps 1, 2 and 4 already pass, as do the parts of 5 that are Supabase's alone.
   Step 3.1 (transparent refresh — age `provider_expires_at` in SQL or you wait an hour to
   see it) is the next place it will break. The `sub` half of step 5.4 is settled; the other
   half is not, and two `learners` rows for one person still means stop everything.
6. **Switch the frontend to `NEXT_PUBLIC_API_MODE=live`** and drive it against the real
   backend. The types now match the Go structs by inspection; this is where that gets tested.
7. **Connect a real Claude Code to the real `/mcp`**, and deny once before approving. This is
   the first time our own consent screen meets a real authorization; every other party in the
   flow has now been exercised. Watch the scopes on it: our RFC 9728 document advertises
   `learning-platform`, which is not on the list Supabase advertises, and if a client asks
   for it the flow may fail with `invalid_scope` before the screen even renders.
8. **Also verify the `resource` parameter** while a real project exists: if the authorization
   server starts advertising RFC 8707 support, record it in phase-0-findings as a material
   change rather than acting on it mid-verification.

The dashboard settings in 2 and the domain in 3 are yours; the rest can be driven from here.

## Open risks

- **Supabase's OAuth 2.1 server is in beta** and free during it. Both facts can change. The
  portability constraints in ADR-0004 are what make that survivable — plain SQL, no Supabase
  client library in Go, no logic in RLS, one credential-to-LearnerID layer. Do not let them
  slip.
- **Claude Desktop and Cursor are still untested.** Only Claude Code was measured. The
  connect page says so rather than implying otherwise.
- **Toolchain.** `go.mod` must say `go 1.25.0`, not `go 1.25` — the machine has Go 1.22.2 and
  relies on automatic toolchain download, which fails on the bare `1.25` form.

## Deliberately not built

Phase 1.5 in full: publishing, versions, pinning, forking, sharing. Also deferred with
reasons in [delivery-phases.md](./docs/delivery-phases.md): a public gallery, Agent-marked
open-ended questions, spaced repetition, email notifications, per-resource OAuth scopes,
password reset, email verification, and social sign-in.
