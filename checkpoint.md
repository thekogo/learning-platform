# Checkpoint — 2026-08-10

Where the project stands and what to pick up next. Design decisions are not repeated here;
they live in the documents linked below and those are authoritative.

## Read these first, in this order

| File | What it is |
| --- | --- |
| [CONTEXT.md](./CONTEXT.md) | The ubiquitous language. Use these words exactly. |
| [requirement.md](./requirement.md) | What the product is and what it deliberately is not |
| [docs/delivery-phases.md](./docs/delivery-phases.md) | Phase 0 / 1 / 1.5, and everything deferred with its reason |
| [docs/api-contract.md](./docs/api-contract.md) | The frontend/backend contract, plus 4 configuration prerequisites |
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
  web + mcpsrv. `go build`, `go vet`, and `go test ./...` all clean; 185 tests including
  integration against a real Postgres 16 in Docker using the actual migration files.
- `frontend/` — Next.js 16, TanStack Query, Tailwind. Five screens, all states handled.
  `tsc`, `eslint`, and 39 tests clean; production build passes.

Both were verified by running the commands directly, not by trusting the build reports.

## Not done — and this is the important part

**Nothing has met anything real.** The frontend's only counterparty is its MSW mock; the
backend has never seen Supabase. The highest-risk code in the repo is
`backend/internal/identity/supabase.go`, whose wire details — headers, `grant_type`
placement, error body shapes — are exercised only through a fake.

**Nothing is committed.** `git log` is empty and every path is untracked. One `rm -rf` and
all of this is gone.

## Next steps, in order

1. ~~**Commit.**~~ Done — five commits, `main`.
2. **The Supabase project exists** (`haeppzmaywtotctudpeg`, `ap-southeast-1`, Postgres 17.6)
   and is configured as far as SQL reaches: all four migrations applied, the Data API taken
   away from `anon`/`authenticated`, and the access-token hook created. **Four dashboard
   settings are left, and none of them has an API** — email confirmation **off**, the hook
   enabled under Authentication → Hooks, dynamic client registration enabled, and Site URL
   plus Authorization Path (`/oauth/consent`) pointed at the frontend. See
   [supabase/README.md](./supabase/README.md).
3. **Register a domain and put both halves under one apex** — `app.` on Vercel, `api.`
   mapped to Cloud Run (prerequisite 1). Skip this and the session cookie is never sent and
   nobody can sign in, on any deployment.
4. **Work down [the verification checklist](./docs/backend-verification-checklist.md)** with
   curl. Steps 1 and 2 now pass against the live project — the Auth wire format matched the
   proxy on every point, and what was measured is in
   [phase-0-findings](./docs/phase-0-findings.md). That leaves step 3.1 (transparent refresh
   — age `provider_expires_at` in SQL or you wait an hour to see it) as the next place it
   will break. Step 5.4 is a stop-everything check: two `learners` rows for one person means
   the OAuth and password flows issue different subjects, which breaks the product's premise.
5. **Switch the frontend to `NEXT_PUBLIC_API_MODE=live`** and diff
   `frontend/src/lib/api/types.ts` against the Go structs. The frontend inferred several
   response bodies before they were canonical; they were written into the contract and the
   backend was told to match, but that has never been checked end to end.
6. **Connect a real Claude Code to the real `/mcp`.** Phase 0 proved the protocol shape only
   — the OAuth flow has never run. It needs the **consent screen**, which Phase 1 did not
   know about: Supabase ships none and redirects the Learner to a page we host. Two backend
   endpoints and one frontend page, contract in [api-contract.md](./docs/api-contract.md).
7. **Also verify the `resource` parameter** while a real project exists: if
   `/.well-known/oauth-authorization-server` now advertises RFC 8707 support, record it in
   phase-0-findings as a material change rather than acting on it mid-verification.

The dashboard toggles in 2 and the domain in 3 are yours; 4 through 7 can be driven from here.

8. **Fix the duplicate-signup trap.** With email confirmation on, Supabase answers a repeat
   signup with 200 and a *fabricated* account id, so the proxy writes an orphan Learner
   nobody can sign in as. Turning confirmation off is expected to replace it with a 422 —
   confirm that, then make `supabase.go` treat a session-less signup with an empty
   `identities` array as a conflict, so the trap cannot reopen later.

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
