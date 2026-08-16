# Delivery phases

What ships when, and why the line is drawn there. Terms used here are defined in
[CONTEXT.md](../CONTEXT.md).

The bet this project is making is that **a Learner will install an MCP server and keep
coming back**. Nothing before that is proven is worth building twice, so Phase 1 contains
only what tests that bet.

## Phase 0 — spikes — **done 2026-08-10**

Two unknowns could have invalidated decisions already made. Neither did. Full write-up:
[phase-0-findings.md](./phase-0-findings.md).

1. **Token audience binding.** Supabase does not support RFC 8707, but a Custom Access Token
   Hook can set `aud` to our MCP endpoint, which satisfies the spec's intent for a
   single-resource project. Two knock-on facts: scopes do not exist yet in Supabase's OAuth
   server (so RLS carries the authorization load), and the feature is still in beta.
2. **Client protocol revisions.** Claude Code 2.1.226 speaks `2025-11-25`. A pure
   `2026-07-28` server fails hard with no fallback, so the `initialize` handshake is
   mandatory — but sessions, the GET stream, and resumability are all skippable with no
   observable cost. [ADR-0003](./adr/0003-stateless-mcp-server-without-sse.md) stands.
   Claude Desktop and Cursor are still untested.

Carried out of Phase 0: **the Go toolchain must be upgraded to 1.25**, which
`modelcontextprotocol/go-sdk` requires.

## Phase 1 — one Learner, one Agent, private only

No sharing, no publishing, no versions, no forks. A Roadmap has one owner who edits it
freely and forever.

- Remote MCP server on Cloud Run: stateless, POST-only, no SSE
- OAuth 2.1 via Supabase, single all-or-nothing scope, plus our own consent page and
  `/.well-known/oauth-protected-resource`
- Tools: bulk `create_roadmap`, fine-grained edits, `get_progress` summary,
  `get_attempt_detail`, all with idempotency keys and a content-based duplicate guard
- Server-side validation, including a required Reference per Milestone, with every rejection
  logged
- Web: read Milestones, mark completion, rate Confidence, take Quizzes with immediate marks
- Onboarding page: per-client connection instructions and a live connection indicator

The schema carries `owner_id` and `forked_from` from the first migration even though nothing
reads them yet. Designing them in is cheap; retrofitting them is not. A `revision` counter
for optimistic locking is not part of this: it arrives later, on `milestones` and `quizzes`
only, per [ADR-0005](./adr/0005-optimistic-revision-alongside-pessimistic-locking.md).

## Phase 1.5 — sharing, as one indivisible piece

Draft/Published split, Published Versions as full snapshots, Enrollments pinned to a
version, automatic copy-on-write forking, and link-only sharing. These cannot ship
separately — pinning is meaningless without versions, and versions are meaningless without
a publish step. See [ADR-0002](./adr/0002-copy-on-write-fork-for-shared-roadmaps.md).

Roughly 40% of total complexity, and worth nothing until more than one Learner wants to
share with another.

## Deferred

Held back deliberately, each with a stated reason:

| Item | Why not yet |
| --- | --- |
| Seeded starter Roadmaps | Needs Phase 1.5's sharing model to exist first |
| A public gallery | Unreviewed AI-authored content on a public index damages trust faster than it drives growth |
| Open-ended Quiz questions marked by the Agent | Loses immediate feedback, which is what makes a Quiz worth taking |
| Spaced repetition | Depends on Attempt and Confidence history existing at volume |
| Email notifications | Deliverability, templates, and unsubscribe handling cost more than the reach is worth |
| Self-service password reset | Needs a sending domain and custom SMTP first — the built-in mailer is capped at 2 messages an hour project-wide. The owner triggers recovery from the Supabase dashboard until then |
| Per-resource OAuth scopes | A read-only Agent cannot author, which is the Agent's whole job |
| Time-spent tracking | Vanity data; nothing consumes it |
