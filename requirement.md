# Learning platform

A store and tracker for self-directed learning. The Learner brings their own AI Agent; the
Agent authors study material into the platform and reads the Learner's progress back out to
decide what to author next. The platform never runs a model.

Terms in **bold** are defined in [CONTEXT.md](./CONTEXT.md) and mean exactly what is written
there.

## Why this exists

An Agent can already write a study plan into a markdown file for free. What a file cannot do
is remember. This platform is the **Agent**'s memory of one **Learner**: it keeps what was
studied, what was understood, and what was got wrong, so the next generation pass is informed
rather than blind. Marking **Quizzes** is the second thing a file cannot do.

The platform's value is being the tracker, not the generator. See
[ADR-0001](./docs/adr/0001-learners-bring-their-own-agent.md).

## Flow

1. The **Learner** signs up on the website and connects their AI client to our MCP server.
2. The client authorises over OAuth and is bound to the Learner's account.
3. The **Agent** authors a **Roadmap** — ordered **Milestones**, each citing at least one
   **Reference** and carrying at most one **Quiz**.
4. The Learner studies on the website: reads Milestones, marks completion, rates
   **Confidence**, takes Quizzes and gets marked immediately.
5. Next session, the Agent reads progress back — completion, Quiz **Attempts**, Confidence —
   and revises the Roadmap where the Learner is weak.

Milestone order is a suggestion. Nothing is locked; the Learner may study in any order.

## What the platform does not do

- **No inference.** No AI client means no content. Accepted, deliberately.
- **No public gallery.** Sharing is by link only.
- **No open-ended Quiz marking.** Questions have fixed answers so marks are immediate.

## MCP server

A remote MCP server is the product's real API — its tool descriptions matter more than the
web UI, because that is what the Agent reads.

**Transport.** Stateless, POST-only, one JSON object per response, no SSE.
See [ADR-0003](./docs/adr/0003-stateless-mcp-server-without-sse.md).

**Auth.** OAuth 2.1 via Supabase Auth, with a single all-or-nothing scope. We supply the
consent page and the `/.well-known/oauth-protected-resource` document ourselves; Supabase
supplies the authorization server.

**Tools.**

| Tool | Shape |
| --- | --- |
| `create_roadmap` | Whole Roadmap in one atomic call — the Agent already holds it all |
| `update_milestone` and friends | Fine-grained, so revising one Milestone costs one call |
| `get_progress` | Per-Milestone summary: status, latest mark, best mark, attempt count, Confidence |
| `get_attempt_detail` | Per-question answers for one Milestone, fetched only when needed |

Writes carry an idempotency key, backed by a content-based duplicate guard — an Agent that
times out *will* retry.

**Validation, server-side.** Milestone count, material length, Quiz question count, and
distractor count are bounded loosely. One rule is not loose: **every Milestone must cite a
Reference.** It is the only real defence against invented material. Every rejection is
logged from day one — that log is what reveals which rule was set wrong.

## Sharing

Not in the first release. When it lands it lands whole: **Draft**/**Published Version**
split, Enrollments pinned to a version, automatic copy-on-write **Fork** when a non-owner's
Agent edits, link-only distribution, and a deleted Roadmap still readable by anyone pinned
to it. See [ADR-0002](./docs/adr/0002-copy-on-write-fork-for-shared-roadmaps.md).

## Tech stack

Everything goes through Go. The browser never reaches the database, so there is one write
path and one place the content rules are enforced. See
[ADR-0004](./docs/adr/0004-supabase-is-postgres-plus-an-authorization-server.md).

```
Next.js ──REST──▶ Go ──SQL──▶ Postgres
Agent   ──MCP───▶ Go ──SQL──▶ Postgres
```

**Frontend** — React / Next.js, TanStack, Tailwind, exported statically to Firebase
Hosting. Talks only to the Go API.

**Backend** — Go 1.25 with Gin and the official
[`modelcontextprotocol/go-sdk`](https://github.com/modelcontextprotocol/go-sdk) (v1, API
stability guaranteed; requires Go 1.25). On Cloud Run — statelessness makes scale-to-zero
work.

**Database** — Postgres on Supabase, reached with plain SQL over `pgx`. No `supabase-js`, no
RLS as an authorization mechanism, no auto-generated REST: authorization is the Go backend's
job, which Supabase's missing scope support forces anyway. Keeping it this way is what makes
moving to another Postgres a dump-and-restore.

**Identity** — Supabase Auth as the OAuth 2.1 authorization server for Agents, plus a
Custom Access Token Hook to stamp the `aud` claim. Still in beta; the exit path above is
deliberate.

## Delivery

Phases, the two spikes that must precede them, and everything deliberately deferred:
[docs/delivery-phases.md](./docs/delivery-phases.md).
