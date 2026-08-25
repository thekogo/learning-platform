# API contract — Phase 1 and Phase 1.5

The coordination point between the Go backend and the Next.js frontend. Both sides build
against this; neither invents its own shape. Terms are as defined in [CONTEXT.md](../CONTEXT.md).

Per [ADR-0004](./adr/0004-supabase-is-postgres-plus-an-authorization-server.md) the browser
talks to the Go API and to nothing else — not Postgres, and **not Supabase**. There is no
`supabase-js` in the frontend. Go is a backend-for-frontend: it calls Supabase Auth
server-side and hands the browser an opaque session cookie.

## Conventions

- Base path `/api`. JSON in, JSON out. `snake_case` field names, matching the columns.
- Authentication is a cookie: `lp_session`, `HttpOnly`, `Secure`, `SameSite=Lax`, holding an
  opaque token. The backend hashes it, looks it up in `web_sessions`, and resolves the
  Learner. Identity-provider tokens live in that row and never reach the browser.
- Errors: `{"error": {"code": "...", "message": "..."}}` with a sensible HTTP status.
  `code` is a stable machine string; `message` is for humans.
- Timestamps are RFC 3339 UTC. Ids are UUID strings.

## Configuration prerequisites

Five settings live outside the code. Get one of the first two wrong and the symptom is
identical and total: **nobody can sign in.** None of them is visible in a code review, so
they are listed here.

### 1. One apex domain — DNS

`SameSite=Lax` sends the cookie only to the same registrable domain. The default deployment
— `*.web.app` for the frontend, `*.run.app` for the API — is cross-site, so the cookie would
never be sent at all. **The frontend and the API must share one apex**: `app.example.com` on
Firebase Hosting, `api.example.com` mapped to Cloud Run.

The frontend is a **static export** (`output: 'export'`), which costs one thing worth
recording: a static host cannot serve a path segment nobody could enumerate at build time,
so Roadmap and Milestone ids travel in the query string — `/roadmaps/detail?id=…`, not
`/roadmaps/{id}`. Every URL is built in `frontend/src/lib/routes.ts` and nowhere else.

**`SESSION_COOKIE_SAMESITE=none` is the escape hatch**, and it is opt-in for a reason. It
makes the session a third-party cookie: Safari blocks those outright and Chrome blocks them
by user preference, so a deployment resting on it can stop working with no change of ours
and no error anyone can see. It also requires `Secure`, which the backend forces on rather
than trusting configuration — a `SameSite=None` cookie without it is dropped by every
browser, producing exactly the symptom the setting was chosen to avoid.

`none` therefore also forces **`Partitioned`** (CHIPS), which is what keeps it working in a
Chrome that blocks third-party cookies. The cookie moves to a jar keyed by the top-level site
instead of the shared one, and blocking stops applying to it. Nothing is given up: that key
is the site the Learner is looking at, and the only such site is the web app — an Agent
presents an OAuth token, never this cookie.

The failure it prevents is worth naming, because it does not look like a cookie problem.
Chrome accepts the login, returns 200 with the Learner, and silently drops the `Set-Cookie`
("blocked due to user preference" in DevTools, nothing in the page). The app seeds its
session from the response and moves to `/roadmaps`; the very next `GET /api/auth/session`
goes out with no cookie, answers 401, and the sign-in form comes back — at the signed-in
URL. It reads as a broken redirect, not a refused cookie.

Use it to get a split-origin deployment working before a domain exists (`*.web.app` for the
frontend, `*.run.app` for the API), and treat it as temporary. One apex domain remains the
arrangement this contract assumes.

Also rejected: proxying `/api/*` through the frontend host, which adds a hop and egress cost
to every call.

### 2. Email confirmation off — Supabase Auth

Supabase confirms email addresses by default. Left on, signup returns no session,
`signed_in` is `false`, and the Learner waits for a confirmation email that Phase 1 has no
flow to handle — so `signed_in: false` becomes the main path rather than the exception, and
it dead-ends. **Turn email confirmation off** for Phase 1, matching the decision that there
is no verification, no password reset, and no social sign-in yet.

The trade is that signups are unverified and an address may be fake. For a product with no
users and no email being sent, that costs nothing; it is worth revisiting the moment either
becomes untrue. The `signed_in: false` branch stays implemented and tested regardless —
turning confirmation back on must not break the client.

### 3. Token audience must match exactly — Supabase Custom Access Token Hook

The backend refuses any Agent token whose `aud` is not `MCP_JWT_AUDIENCE`, which defaults to
`PUBLIC_BASE_URL + /mcp`. Supabase does not set `aud` on its own; the Custom Access Token
Hook has to stamp that exact string, and only for OAuth tokens — branch on `client_id` so
web-session tokens are left alone. Get it wrong and **every** Agent connection is rejected,
with nothing visible until the first one is attempted.

### 4. Site URL and Authorization Path — Supabase OAuth Server

Supabase's OAuth 2.1 server does not ship a consent screen. It validates the Agent's
authorization request and then **redirects the Learner to a page we host**, at
Site URL + Authorization Path, with an `authorization_id` query parameter. Set Site URL
(Authentication → URL Configuration) to the **frontend** origin — not the API — and
Authorization Path to `/oauth/consent`.

Point it at the wrong origin and the Learner lands on a 404 in the middle of connecting an
Agent, holding a URL that looks like ours. Nothing in either codebase can detect it.

Dynamic client registration must be enabled on the same settings page. Without it a client
cannot register itself, and the clients we care about have no way to be handed a `client_id`
by hand.

### 5. CORS allow-list

A split-origin deployment needs `CORS_ALLOWED_ORIGINS` set to the frontend origin
explicitly. A wildcard cannot carry a credentialed request, so `*` fails silently rather
than loosely.

## Auth endpoints

Identity still belongs to Supabase — it has to, because the Agent's OAuth consent flow
authenticates against the same user store. Go only owns the *channel*.

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/auth/signup` | `{email, password}` — proxies Supabase, then creates the Learner. Sets the cookie and returns `signed_in: true` only if Supabase returned a session; otherwise `false` and the Learner must sign in |
| `POST` | `/api/auth/login` | `{email, password}` — sets the `lp_session` cookie |
| `POST` | `/api/auth/logout` | Revokes the session and clears the cookie |
| `GET` | `/api/auth/session` | Current Learner, or 401 |
| `POST` | `/api/auth/reset-password` | `{access_token, password}` — completes a recovery started from the Supabase dashboard. Sets a fresh `lp_session` cookie |

Provider tokens are refreshed transparently by the session middleware when
`provider_expires_at` is near — the frontend never sees a refresh, and there is no refresh
endpoint. Email verification and social sign-in are Phase 1.5; Phase 1 is email and password
only.

### Completing a password reset

There is no "forgot password" endpoint. A Learner who is locked out contacts the platform
owner, who sends a recovery email from the Supabase dashboard — see the *Deferred* table in
[delivery-phases](./delivery-phases.md) for why self-service waits.

That link is verified by Supabase, which then redirects to the site root with an access token
and a refresh token in the URL fragment. The frontend strips the fragment before issuing any
request, keeps the access token in memory only, and posts it here. `refresh_token` is ignored
entirely — never read, never stored, never sent.

The backend then, in order:

1. Verifies the JWT against the project JWKS, requiring `aud: authenticated` and an `amr`
   entry with `method: otp`. The `amr` check is what stops an ordinary login session from
   being replayed as a password reset; the `aud` check is what stops an Agent token, whose
   audience is this resource server.
2. Confirms with Supabase that the session is still live, so a superseded recovery link
   cannot still set a password on the strength of a valid signature alone.
3. Applies the same minimum-length rule as signup, before the provider is called.
4. Sets the password through Supabase.
5. Revokes **every** `web_sessions` row for that Learner. Supabase does not know about that
   table, and the usual reason to reset a password is the suspicion that somebody else is
   signed in.
6. Calls Supabase's global logout, killing the refresh token that travelled through the URL.
7. Mints a fresh `lp_session`, so the Learner is signed in without retyping the password
   they just chose.

The reset is recorded with `slog` and nothing else — no table, until there is a question that
needs one.

Why the token is allowed to pass through the browser at all, given that nothing else is:
[ADR-0004](./adr/0004-supabase-is-postgres-plus-an-authorization-server.md), *Amended: a
recovery token reaches the browser*.

### Agent authorization — the consent screen

The page Supabase redirects to (prerequisite 4). It is the one screen where the Learner
decides whether an Agent may act as them, so it is part of the product, not plumbing.

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/oauth/authorization?authorization_id=…` | What is asking, and for what. 401 if there is no session |
| `POST` | `/api/oauth/authorization/decision` | `{authorization_id, decision}` — `approve` or `deny` |

Supabase's own documentation builds this page with `supabase-js` in the browser, which would
put a Supabase session there and mean shipping the client library. **We do not**
([ADR-0004](./adr/0004-supabase-is-postgres-plus-an-authorization-server.md)). The two
endpoints underneath take the *Learner's* access token, which the backend already holds in
`web_sessions.provider_access_token`, so the same backend-for-frontend arrangement that
covers signup and login covers consent too:

```
GET  /auth/v1/oauth/authorizations/{authorization_id}          Authorization: Bearer <learner token>
POST /auth/v1/oauth/authorizations/{authorization_id}/consent  Authorization: Bearer <learner token>
```

Both have been run against the live project — `/approve` and `/deny` as separate paths do
**not** exist, `/consent` takes `{"action": "approve" | "deny"}`, and it answers
`{"redirect_url": "…"}`. The `GET` returns the client under `client.name`, the redirect URI
at the top level, and scopes as a space-separated `scope` string. The backend still reads all
of it defensively: unknown fields are ignored, and a field it needs but cannot find is an
error naming the field rather than a zero value passed on.

**`authorization_id` is not a UUID.** The provider mints 32 characters of lowercase base32.
Both sides originally validated it as a UUID and would have refused every real consent link;
what is checked now is only that it cannot escape its path segment.

The `authorization_id` is bound to a Learner by Supabase, which validates the bearer token
itself. The backend does not second-guess that, and it must never accept an Agent token on
these two routes — they are session routes, like the rest of `/api`.

Denial is a normal outcome, not an error: Supabase still answers with a `redirect_url`
carrying `error=access_denied` back to the Agent. The frontend sends the browser there in
both cases and does not try to interpret it.

## Web endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/connection-status` | Onboarding indicator: `{connected, last_seen_at, client_name}` |
| `GET` | `/api/roadmaps` | The Learner's Roadmaps with progress summary |
| `GET` | `/api/roadmaps/{id}` | One Roadmap with its Milestones (no bodies) |
| `DELETE` | `/api/roadmaps/{id}` | Soft delete — sets `deleted_at` |
| `GET` | `/api/roadmaps/{id}/milestones/{mid}` | Milestone with `body`, references, `has_quiz`, `revision`, `is_owner` |
| `PUT` | `/api/roadmaps/{id}/milestones/{mid}` | Editor Mode: replace `title`/`body`/`references`. Owner only. |
| `PUT` | `/api/roadmaps/{id}/milestones/{mid}/progress` | `{status, confidence}` |
| `GET` | `/api/roadmaps/{id}/milestones/{mid}/quiz` | Questions **without answer keys** |
| `POST` | `/api/roadmaps/{id}/milestones/{mid}/quiz/attempts` | Submit and mark |
| `GET` | `/api/roadmaps/{id}/milestones/{mid}/attempts` | Attempt history — counts only |
| `GET` | `/api/roadmaps/{id}/milestones/{mid}/attempts/{aid}` | One past Attempt, per question |
| `POST` | `/api/roadmaps/{id}/enrollment/reset` | Clear progress; Attempts survive |

Content is authored by Agents, or by the Learner directly through Editor Mode on a
Milestone they own (see below). The web app never creates or edits Roadmaps or Quizzes —
only a Milestone's `title`/`body`/`references`, and only the owner's Draft.

### Editor Mode — the Learner writes a Milestone directly

See [ADR-0006](./adr/0006-editor-mode-owner-only-direct-authoring.md) and the **Editor
Mode** glossary entry in [CONTEXT.md](../CONTEXT.md).

`PUT /api/roadmaps/{id}/milestones/{mid}` takes
`{"title": "...", "body": "...", "references": [{"url": "...", "title": "..."}], "expected_revision": 3}`
— all four required, since this is always a full replace, never a partial one. It returns
the same shape as `GET .../milestones/{mid}`, refreshed.

This reuses the Agent's `UpdateMilestone` write path exactly — same validation, same
per-Milestone history snapshot, same `revision` bump — with one deliberate difference:
`GET`/other Agent writes fork a Roadmap the caller doesn't own (Sharing, below); this
endpoint never does. A Learner who is not the Draft's owner gets the same `not_found` a
missing Milestone would, not a fork. `is_owner` on the `GET` response is what the frontend
gates the Editor Mode toggle on.

`expected_revision` mismatching the Milestone's current `revision` returns `409 conflict`
— reload (a fresh `GET`) and retry. There is no merge: a stale edit is always rejected
outright.

### Quiz delivery and marking

`GET .../quiz` returns questions with `id`, `ordinal`, `question_type`, `prompt`, and for
multiple choice a `choices` array of `{id, ordinal, body}`. **`is_correct`, `accepted_answers`,
and `explanation` must never appear in this response.**

`POST .../quiz/attempts` takes
`{"answers": [{"question_id": "...", "choice_id": "..."} | {"question_id": "...", "text": "..."}]}`
and returns the marked attempt:

```json
{
  "attempt_id": "...", "correct_count": 3, "question_count": 5,
  "submitted_at": "...",
  "answers": [
    { "question_id": "...", "ordinal": 1, "is_correct": true,
      "given": "...", "correct_answer": "...", "explanation": "..." }
  ]
}
```

Marking is immediate and server-side. Retakes are unlimited and every Attempt is kept —
never update an existing one. Short answers are compared trimmed and case-insensitive
against `accepted_answers`.

## Response bodies

These were inferred by the frontend from the schema and are now canonical. TypeScript
notation; the Go structs must serialise to exactly this. `?` marks a nullable field.

```ts
Learner        { id, email?, created_at }   // GET /api/auth/session, POST /api/auth/login
SignupResult   { learner: Learner, signed_in: boolean }      // see Auth endpoints
ConnectionStatus { connected, last_seen_at?, client_name? }

// The consent screen. `scopes` is Supabase's space-separated `scope` string split on
// spaces — it may be empty, and the page says so rather than implying full access.
// `already_approved` means this Learner has consented to this client before: there is
// nothing to ask, and the page sends the browser straight to `redirect_url`.
AuthorizationRequest { authorization_id, client_name, redirect_uri, scopes: string[],
                       already_approved: boolean, redirect_url? }
GET  /api/oauth/authorization          -> AuthorizationRequest
POST /api/oauth/authorization/decision -> { redirect_url }
// body: { authorization_id, decision: "approve" | "deny" }

MilestoneProgress    { status, confidence?, completed_at? }  // status: not_started|in_progress|done
MilestoneQuizSummary { attempt_count, latest_score?, best_score?,
                       question_count?, last_attempt_at? }

// owned and forked_from_roadmap_id are Phase 1.5 (Sharing) additions — see that section.
RoadmapSummary { id, title, goal, owned, forked_from_roadmap_id?, created_at, updated_at,
                 milestone_count, completed_count, in_progress_count, average_confidence?,
                 attempt_count, last_activity_at? }
GET /api/roadmaps            -> { roadmaps: RoadmapSummary[] }

Enrollment        { id, roadmap_id, started_at, last_reset_at? }
MilestoneListItem { id, ordinal, title, has_quiz, reference_count,
                    progress: MilestoneProgress, quiz?: MilestoneQuizSummary }
GET /api/roadmaps/{id}       -> { id, title, goal, owned, forked_from_roadmap_id?,
                                  created_at, updated_at,
                                  enrollment?: Enrollment,
                                  milestones: MilestoneListItem[] }

Reference { id, ordinal, url, title }
// revision is 0 on a pinned/Published view (no Draft row to revision — see ADR-0005);
// is_owner is false there too, and is what the frontend gates Editor Mode's toggle on.
GET .../milestones/{mid}     -> { id, roadmap_id, roadmap_title, ordinal, title, body,
                                  references: Reference[], has_quiz,
                                  progress: MilestoneProgress,
                                  previous_milestone_id?, next_milestone_id?,
                                  revision, is_owner }
// body: { title, body, references: {url, title}[], expected_revision }. Owner only —
// see "Editor Mode" above. 409 conflict on a stale expected_revision.
PUT .../milestones/{mid}     -> same shape as GET .../milestones/{mid}
PUT .../progress             -> MilestoneProgress

QuizChoice   { id, ordinal, body }                  // never is_correct
QuizQuestion { id, ordinal, question_type, prompt, choices?: QuizChoice[] }
GET .../quiz                 -> { quiz_id, milestone_id, milestone_title,
                                  questions: QuizQuestion[] }

MarkedAnswer { question_id?, ordinal, is_correct, given, correct_answer, explanation }
// question_id is null once the Agent has rewritten that Quiz — the expected case, not an
// error. Everything else in the answer is a snapshot and survives. Never key UI off it.
POST .../quiz/attempts       -> { attempt_id, correct_count, question_count,
                                  submitted_at, answers: MarkedAnswer[] }
GET .../attempts             -> { attempts: [{ attempt_id, correct_count,
                                               question_count, submitted_at }] }
GET .../attempts/{aid}       -> the same shape as POST .../quiz/attempts
POST .../enrollment/reset    -> Enrollment
```

**Scores are counts, never percentages.** `latest_score` and `best_score` are numbers of
correct answers, meaningful only alongside `question_count`. **`correct_answer` is text** —
for multiple choice it is the chosen option's `body`, not its id.

## MCP tools

Exposed on `POST /mcp`. Stateless, JSON replies only, no SSE, but the `initialize` handshake
**is** required — see [ADR-0003](./adr/0003-stateless-mcp-server-without-sse.md) and
[phase-0-findings](./phase-0-findings.md).

| Tool | Purpose |
| --- | --- |
| `list_roadmaps` | Titles, ids, and progress summary — the Agent's orientation call |
| `create_roadmap` | Whole Roadmap, Milestones, references, Quizzes in one atomic call |
| `update_roadmap` | Title and goal |
| `add_milestone` / `update_milestone` / `delete_milestone` | One Milestone at a time |
| `reorder_milestones` | New ordinals in a single transaction |
| `attach_quiz` / `update_quiz` | Replace a Milestone's Quiz wholesale |
| `get_progress` | Per-Milestone summary — see below |
| `get_attempt_detail` | Per-question answers for one Milestone |

`get_progress` returns per Milestone: `status`, `confidence`, `latest_score`, `best_score`,
`attempt_count`, `last_attempt_at`. Deliberately small. `get_attempt_detail` is the only way
to see which specific answers were wrong, so it is fetched only where scores or Confidence
are low.

Every write tool accepts `client_request_id`. Replaying one returns the stored response
instead of writing again.

## Sharing (Phase 1.5)

Draft/Published split, Published Versions as full snapshots, Enrollments pinned to a
version, automatic copy-on-write forking, link-only sharing. Terms are as defined in
[CONTEXT.md](../CONTEXT.md); the design is [ADR-0002](./adr/0002-copy-on-write-fork-for-shared-roadmaps.md).

**Migration status:** `migrations/000005_sharing.up.sql` is applied. `backend/internal/domain`
(`domain.Roadmap.ForkedFrom`, `domain.PublishedVersion`, `domain.PublishedMilestone`) and
`backend/internal/store/publishing.go` (`PublishRoadmap`, `LatestPublishedVersion`,
`GetPublishedVersion`, `ListPublishedMilestones`, `GetPublishedMilestone`,
`PublishedMilestoneBelongsTo`, `PublishedQuizForMilestone`) exist and build. Everything above
the store layer — forking, service, MCP, web — is what this section specifies for
implementation.

### The share link

There is no separate token. **The share link is the Roadmap's own id** —
`GET /api/roadmaps/{id}/shared` — and it always resolves to that Roadmap's *latest* Published
Version. The frontend builds the link client-side; the backend issues no token for it. This is
"link only" in the sense CONTEXT.md means: nothing is listed or searchable, but the id alone is
enough to view it, once signed in — there is no anonymous access anywhere in this product, so a
visitor with no session hits the sign-in wall first, same as every other page.

### Which Published Version an Enrollment pins to

Chosen once, at the moment a non-owner enrolls: whatever `LatestPublishedVersion` returns *then*.
It never moves, even if the owner publishes again later — CONTEXT.md's "editing produces a later
[Published Version]" is what the *link* reflects for a new visitor, not what an existing
Enrollment is pinned to. The owner's own progress is never pinned: `enrollments.published_version_id`
is null for the owner's Enrollment on their own Roadmap, exactly as Phase 1 already has it.

### Forking

The moment a non-owner's Agent tries to change what they are pinned to — any of `update_roadmap`,
`add_milestone`, `update_milestone`, `delete_milestone`, `reorder_milestones`, `attach_quiz`,
`update_quiz` — the backend transparently creates a Fork: a brand-new Roadmap, owned by that
Learner, `forked_from` the original, seeded by copying their pinned Published Version's Milestones,
References and Quizzes into fresh, live, editable rows. The edit the Agent sent is then applied to
the Fork, not the original. The response's `roadmap_id` is the **Fork's** id, not the one the Agent
sent, and every affected tool's result gains `"forked": true` so the Agent notices and uses the new
id from then on — get this wrong and the Agent keeps editing an id that 404s next call.

The Learner's pre-fork Enrollment and progress on the original stay exactly where they were —
nothing migrates to the Fork. A Fork starts with no Enrollment; one is created lazily on first
progress-touching call, exactly like Phase 1 already does for a freshly created Roadmap.

Only an *owner* may call `publish_roadmap` — that one locks normally (`LockRoadmap`) rather than
forking, and `create_roadmap` never forks either.

**Read-only web routes are unaffected.** The web app has no authoring routes in Phase 1 (PUT
progress, POST attempts, DELETE roadmap, POST enrollment/reset are not authoring), so nothing on
the web side triggers a Fork. `DELETE /api/roadmaps/{id}` on a Roadmap the caller does not own
continues to 404, same as today.

### Read paths stay on the same URLs

A signed-in Learner enrolled (owned or pinned) in a Roadmap studies it through the *same* routes
regardless of which: `GET /api/roadmaps/{id}/milestones/{mid}`, the progress/quiz/attempt routes,
all unchanged in shape. The ids a pinned Learner uses in those URLs are the `id`s
`GET .../shared` handed them — which are Published Milestone / Published Quiz ids under the
hood, but travel as the same opaque `id` / `milestone_id` fields the owner's own routes use. The
frontend does not need to know which mode it is in beyond the `owned` flag described below; the
backend resolves owned-vs-pinned per (learner, roadmap_id) internally.

### New and changed endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/roadmaps/{id}/publish` | Owner only. Freezes the current Draft into a new Published Version |
| `GET` | `/api/roadmaps/{id}/shared` | The latest Published Version's content — owner or not. 404 if never published |
| `POST` | `/api/roadmaps/{id}/enroll` | Non-owner only. Pins to the latest Published Version; sticky if already enrolled. 409 if the caller owns the Roadmap |

`GET /api/roadmaps` and `GET /api/roadmaps/{id}` gain fields (below) so a Learner's Roadmaps list
includes ones they are pinned to, not only ones they own.

### New and changed response bodies

```ts
PublishedVersion { id, roadmap_id, title, goal, published_at }
POST /api/roadmaps/{id}/publish -> PublishedVersion

// owned: this Learner owns the Roadmap being viewed — the caller of GET .../shared may be
// the owner (previewing what they published) or someone else (pinned or about to enroll).
// milestones[].id are Published Milestone ids; use them exactly like owned Milestone ids
// against the existing milestone/progress/quiz/attempt routes.
SharedRoadmapDetail { id, title, goal, published_at, owned: boolean,
                      enrollment?: Enrollment,
                      milestones: MilestoneListItem[] }
GET /api/roadmaps/{id}/shared -> SharedRoadmapDetail

POST /api/roadmaps/{id}/enroll -> Enrollment

// RoadmapSummary and RoadmapDetail (existing shapes) both gain:
//   owned: boolean                    — false when this is a pinned, not owned, Roadmap
//   forked_from_roadmap_id?: string   — set when this Roadmap began as a Fork
```

`owned` is required (not optional) on both `RoadmapSummary` and `RoadmapDetail`; every existing
Phase 1 row simply always has `owned: true`.

### MCP: `publish_roadmap`

| Tool | Purpose |
| --- | --- |
| `publish_roadmap` | Owner only. Freezes the Draft into a new Published Version |

Input: `{roadmap_id, client_request_id?}` — idempotent like every other write.
Output: `{roadmap_id, published_version_id, title, goal, milestone_count, published_at}`.

Every existing authoring tool (`update_roadmap`, `add_milestone`, `update_milestone`,
`delete_milestone`, `reorder_milestones`, `attach_quiz`, `update_quiz`) gains a `forked: boolean`
field on its result, `false` unless this call just created a Fork — in which case `roadmap_id` in
the same result is the Fork's id, and the Agent must use it from then on. Document this in each
tool's description: an Agent reading only the JSON schema, not this file, still has to find out.

### Deliberately out of scope for this slice

No unpublish/delete-a-Published-Version tool. No owner-facing enrollment or fork counts. No
per-Published-Version share links — only "the latest", by Roadmap id.

## Validation, server-side

Rejections carry `code: "validation_failed"` and a message an Agent can act on, and every
one is written to `validation_rejections`.

| Rule | Bound |
| --- | --- |
| Milestones per Roadmap, **at creation** | 3–30 |
| Milestones per Roadmap, **while editing** | 1–30 |
| Milestone `body` | ≤ 20 KB |
| **References per Milestone** | **≥ 1 — the anti-hallucination rule, never relax it** |
| Questions per Quiz | ≥ 3 |
| Choices per multiple-choice question | ≥ 3, exactly one correct |
| Accepted answers per short-answer question | ≥ 1 |
