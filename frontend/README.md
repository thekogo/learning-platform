# Frontend — Phase 1

Next.js (App Router) + TypeScript + TanStack Query + Tailwind. Talks to the Go API and to
nothing else, per [ADR-0004](../docs/adr/0004-supabase-is-postgres-plus-an-authorization-server.md).
Terms are as defined in [CONTEXT.md](../CONTEXT.md).

```bash
npm install
npm run dev      # http://localhost:3000, mock API, no backend needed
npm test         # vitest
npm run lint
npm run build
```

## Mock or live

One switch, `NEXT_PUBLIC_API_MODE`:

| Value | Behaviour |
| --- | --- |
| `mock` (default) | MSW intercepts `/api/*` in the browser. No backend, no database. |
| `live` | Real calls to `NEXT_PUBLIC_API_BASE_URL`. |

Copy `.env.example` to `.env.local` to change it. In mock mode a banner says so on every
page, and the Connect page carries a **Demo controls** panel that fakes an Agent connecting
— which is the one event the whole onboarding flow hangs on.

The mock account starts the way a real one does: signed out, no Agent, no Roadmaps. Sign in
with any email and a password of eight characters or more.

## Layout

```
src/lib/api/      types.ts, client.ts, hooks.ts, keys.ts, errors.ts, query-client.ts
src/lib/env.ts    the mock/live switch — nothing else reads process.env
src/mocks/        MSW handlers, fixture content, demo state
src/components/   auth/, connect/, roadmaps/, milestone/, quiz/, shared ui.tsx
src/app/          routes only; every screen is a component under src/components
```

Two rules the code holds to:

- **No `fetch` outside `src/lib/api/client.ts`.** Components use the hooks in `hooks.ts`.
- **Read-only for content.** The web app writes progress, Confidence and Attempts. It never
  creates or edits a Roadmap, Milestone or Quiz — an Agent does that over MCP.

## Auth

An `HttpOnly` `lp_session` cookie set by the Go backend. The frontend cannot read it and
does not try: every request goes with `credentials: "include"`, and `GET /api/auth/session`
is the single source of truth for whether someone is signed in. A 401 from any endpoint
collapses the app back to the sign-in screen — there are no route guards.

If the API is on another origin it must send `Access-Control-Allow-Credentials: true` and an
explicit allowed origin.

### The consent screen

`/oauth/consent` is where Supabase's OAuth server sends a Learner when an Agent asks to
connect — it has no consent UI of its own. Set **Site URL** to this frontend's origin and
**Authorization Path** to `/oauth/consent` (api-contract.md, prerequisite 4), or the Learner
lands on a 404 mid-connection holding a URL that looks like ours.

It is gated by the same `<AuthGate>` as every other route, which swaps the tree rather than
navigating — so signing in from there leaves the Learner on the same URL with the
`authorization_id` intact. Approving and denying both end in
`window.location.assign(redirect_url)`: the address belongs to the Agent, not to this app,
so the Next.js router is never used for it.

In mock mode there is no OAuth server to mint an `authorization_id`, so the screen offers
the three the mock backend knows: one asking with scopes, one asking with none, and one
already approved. Any other id is a 404, which is what expired looks like.

## Wire types are canonical

`src/lib/api/types.ts` is the agreed shape of every response; the contract was updated to
match it and the Go backend builds against it. Changing a type there is changing the
contract.

Rulings worth knowing before reading the code:

- Scores are **counts** of correct answers, never percentages.
- `correct_answer` is text — a choice's `body`, never its id.
- There is no `GET /api/me`; `GET /api/auth/session` is the only "who am I" endpoint.
- `GET .../attempts` returns counts only. Per-question detail for a past Attempt comes from
  `GET .../attempts/{aid}`, fetched only when a Learner expands one.
- `POST /api/auth/signup` returns `{learner, signed_in}` and does not always establish a
  session.
