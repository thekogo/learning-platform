# Phase 0 findings

Both spikes from [delivery-phases.md](./delivery-phases.md) are answered. Run date:
2026-08-10.

## Spike 1 — token audience binding on Supabase

**Question.** The MCP spec requires the server to verify a token was issued for it
(RFC 8707 `resource`). Does Supabase Auth support that?

**Answer: no, but the requirement is satisfiable another way.**

- Supabase's OAuth 2.1 server does **not** implement RFC 8707 resource indicators. Neither
  the docs nor the capability announcement mention `resource` at all.
- OAuth access tokens carry `user_id`, `role`, and `client_id` by default. **`aud` is not a
  default claim.**
- A **Custom Access Token Hook** can set `aud`, and the docs name "set the `aud` claim to
  the third-party API endpoint for proper JWT validation" as an intended use.

So: set `aud` to our MCP endpoint URL in the hook, and have the Go server reject any token
whose `aud` does not match. This meets the spec's intent because a Supabase project is
dedicated to one application — a token this project issues cannot have been minted for
someone else's resource server.

Two things this leaves behind, both accepted:

1. The hook fires for **every** token issuance, including ordinary website logins, not just
   OAuth flows. It must branch on the presence of `client_id` so that web-session tokens are
   not stamped with the MCP endpoint's audience.
2. Audience is static per project, not per request. If this project ever fronts a second
   resource server, this breaks and real resource indicators become necessary.

### Two further findings, both material

- **Scope management does not exist yet.** The capability announcement lists as a Phase 1
  limitation: *"No scope management initially (tokens have full user privileges, rely on RLS
  for authorization)."* Our all-or-nothing single scope (Q12) is therefore **forced, not
  chosen** — and authorization has to lean on Postgres RLS, which makes RLS policy a
  first-class security surface rather than a nicety.
- **The OAuth 2.1 server is still in beta**, free on all plans during the beta. Pricing and
  API shape can both move under us. This is a dependency to watch, not a blocker.

### Verified against a real project — 2026-08-10

Project `learning-platform` (`ap-southeast-1`, Postgres 17.6) now exists, so the calls above
were run. **Spike 1 holds.** Five things it did not predict, in descending order of how badly
each would have hurt:

**1. The authorization-server metadata is not at the project root.**

```
GET https://<ref>.supabase.co/.well-known/oauth-authorization-server          -> 404
GET https://<ref>.supabase.co/auth/v1/.well-known/oauth-authorization-server  -> 200
GET https://<ref>.supabase.co/.well-known/oauth-authorization-server/auth/v1  -> 200
```

The issuer is `https://<ref>.supabase.co/auth/v1`, and the document is served at both the
path-append and the RFC 8414 path-insertion form of it. So **`OAUTH_AUTHORIZATION_SERVER`
must be set explicitly to the issuer, with `/auth/v1`** — its default of `SUPABASE_URL`
advertises a bare origin whose metadata is a 404 either way, and a client that cannot fetch
the metadata cannot begin the flow.

**2. Dynamic client registration exists but ships disabled.**

```
POST /auth/v1/oauth/clients/register
-> 403 {"error_code":"oauth_dynamic_client_registration_disabled"}
```

The checklist treats a missing `registration_endpoint` as a different onboarding story
altogether; it is only a toggle. It is absent from the metadata document because it is off,
not because it is unimplemented.

**3. `scopes_supported` is not empty — and it is not ours.** The server advertises the OIDC
set: `openid`, `profile`, `email`, `phone`, `offline_access`. The prediction was that scope
management did not exist at all. It exists enough to have a fixed list, which our
`scopes_supported: ["learning-platform"]` in the RFC 9728 document is not on. Whether a
client that reads our list and asks Supabase for that scope gets `invalid_scope` is untested
— it needs a registered client, so it is the first thing to check once (2) is enabled.

**4. Asymmetric signing is already the default.** JWKS serves one `EC` / `ES256` key with a
`kid` and `use: sig`. Prerequisite 0.3 needs no action on a project created today.

**5. RFC 8707 is still absent**, as predicted: no `resource_parameter_supported`, and no
`authorization_response_iss_parameter_supported` either. The hook remains the whole audience
binding. Nothing to revisit.

One correction to spike 1's second material finding: it concluded that authorization "has to
lean on Postgres RLS". It does not — the browser never reaches PostgREST (ADR-0004), so the
Data API is taken away from `anon` and `authenticated` outright rather than policed with
policies. See [`supabase/data_api_lockdown.sql`](../supabase/data_api_lockdown.sql).

### The consent screen is ours to build — and it was not in the plan

The largest gap the live project exposed, and it is a missing *screen*, not a setting.

**Supabase's OAuth server has no consent UI.** It validates the Agent's authorization
request, then redirects the Learner to a page we host — Site URL (Authentication → URL
Configuration) plus Authorization Path (Authentication → OAuth Server), with an
`authorization_id` query parameter. Nothing in Phase 1 built that page, so until it exists
the flow ends on a 404 at the exact moment a Learner is connecting an Agent. Enabling
dynamic client registration alone does not get an Agent connected.

This also settles which host Site URL points at: the **frontend**. The consent page is a
screen, so it lives with the other screens.

**The documented way to build it conflicts with ADR-0004.** Supabase's guide calls
`supabase.auth.oauth.getAuthorizationDetails()` and `approveAuthorization()` from the
browser, which requires `supabase-js` in the frontend and a Supabase session in the browser.
Both are exactly what ADR-0004 rules out.

Probing the REST surface underneath those methods shows the constraint is not real:

| Route | Observed |
| --- | --- |
| `GET /auth/v1/oauth/authorizations/{id}` | 401 `no_authorization` — exists, wants a **Learner** bearer token |
| `POST /auth/v1/oauth/authorizations/{id}/consent` | 401 `no_authorization` — same |
| `POST …/{id}/approve`, `…/{id}/deny` | 404 — no such routes |
| `POST`, `PUT`, `PATCH` on `…/{id}` | 405 |

A Learner's access token is precisely what the backend already keeps in
`web_sessions.provider_access_token`, so consent proxies through Go like signup and login
do, and no Supabase code reaches the browser. The contract is in
[api-contract.md](./api-contract.md).

### The whole OAuth flow, run for real — 2026-08-10

With dynamic client registration enabled, all of it could be driven from a terminal: register
a client, start an authorization, approve it, exchange the code, refresh the token. No
deployment needed, because every party except our own two endpoints is Supabase.

**The inferences were right. The validation was not.**

`{"action":"approve"}` is correct, and `/consent` answers `{"redirect_url": "…"}`. The details
response is:

```json
{ "authorization_id": "bwtcylrnjulu27gyw67mpzvnkmyzfuqs",
  "redirect_uri": "http://localhost:9999/callback",
  "client": { "id": "…", "name": "registration probe" },
  "user":   { "id": "…", "email": "…" },
  "scope":  "openid email" }
```

Every field the backend needed was found — the client name under the second spelling it
tries, `client.name`; `redirect_uri` at the top level; `scope` as a space-separated string;
and no `redirect_url`, so a pending request does not read as already approved. Defensive
reading paid for itself.

**But `authorization_id` is not a UUID.** It is 32 characters of lowercase base32. Both sides
validated it as a UUID — the backend refused it before calling the provider, the frontend
showed "the address is incomplete" — so **every genuine consent link would have been rejected
by our own code**, on both halves, with an error blaming the Learner's address. Nothing short
of running the flow would have found it: the id never appears in any documentation.

Now checked for what actually matters — that it cannot escape its path segment — and the
fixtures on both sides use a real id.

**The `aud` hook works, and survives a refresh.** An Agent token issued through the flow:

```json
{ "iss": "https://<ref>.supabase.co/auth/v1",
  "aud": "https://api.verification.invalid/mcp",   ← stamped by the hook
  "sub": "35df7fa2-…", "client_id": "ba78609b-…", "role": "authenticated" }
```

and after `grant_type=refresh_token` the `aud` and `client_id` are both still there. That is
the design decision from spike 1 confirmed under the condition it was made for: branching on
`authentication_method` instead would have dropped the audience at the first refresh and
killed the connection an hour in.

**`sub` is the same in both flows.** The account signed up through the password endpoint and
the account behind the Agent token have identical `sub` values — which is
[checklist step 5.4](./backend-verification-checklist.md)'s stop-everything check, and the
premise the whole product rests on, settled before a Learner row has ever been written.

**The audience cannot live in a database setting.** The hook first read
`current_setting('app.mcp_token_audience')`, to be set with `alter database postgres set …`.
Supabase refuses it — `permission denied to set parameter` — and the role-level form too:
`"supabase_auth_admin" is a reserved role, only superusers can modify it`. It is a one-row
table now, read by the hook and readable by `supabase_auth_admin` alone. Empty, the hook
still stamps nothing, so the fail-closed behaviour is unchanged.

Incidental: **Site URL defaults to `http://localhost:3000`** and Authorization Path is
already `/oauth/consent`, so a project fresh out of the box redirects consent at a developer
machine. The token endpoint takes form-encoded parameters, not JSON, and returns an
`id_token` alongside the access and refresh tokens.

### The Auth REST wire format — checklist step 2, all of it

Run against the live project with a throwaway account, since it needs no deployed backend.
**Every assumption in `internal/identity/supabase.go` held.** `grant_type` is a query
parameter, bodies are JSON, both `apikey` and `Authorization: Bearer <key>` are required and
both the legacy `anon` JWT and the new `sb_publishable_…` key are accepted. Measured:

| Call | Result |
| --- | --- |
| `signup`, confirmation **on** | 200, **no session**, account id at top-level `id`, no `user` object, `confirmation_sent_at` set |
| `token?grant_type=password` | 200 with `access_token`, `refresh_token`, **both** `expires_in: 3600` and `expires_at` |
| `token?grant_type=refresh_token` | 200, same shape, `refresh_token` present and **rotated** |
| `logout` with the Learner's token | 204 |
| Wrong password | **400** `{"code":400,"error_code":"invalid_credentials","msg":"Invalid login credentials"}` |
| Unconfirmed login | 400 `email_not_confirmed` |
| Second signup within a minute | 429 `over_email_send_rate_limit` — "only request this after 29 seconds" |

Error bodies carry the human string in **`msg`**, which is on the proxy's list. But invalid
credentials is a **400, not a 401**, so `providerError` maps it to `bad_request` rather than
`unauthenticated`. The message survives, which is what the Learner reads.

Token claims on a password-grant token: `iss` is `https://<ref>.supabase.co/auth/v1`
exactly — the `JWT_ISSUER` default is right — `sub` is the account id, `aud` is
`authenticated`, and **`client_id` is absent**, which is the claim the hook branches on.

### One real defect, found here

**With email confirmation on, a duplicate signup returns 200 and a fabricated account id.**
Supabase suppresses user enumeration by answering a repeat signup with a well-formed user
object whose `id` is random and whose `identities` array is empty — a different id each time,
none of them the real account's.

The proxy cannot tell that from a first signup, so it would write that fabricated id into
`learners.auth_subject` and create an **orphan Learner** that nobody can ever sign in as.
Every repeat signup makes another one.

Turning confirmation off (prerequisite 0.5) is expected to replace this with a `422
user_already_exists`, which the proxy handles correctly — **verify that immediately after the
toggle**. The durable fix is to treat a signup response carrying no session *and* an empty
`identities` array as a conflict, so the trap does not reopen the day confirmation goes back
on.

## Spike 2 — which protocol revision do real clients speak?

**Method.** A stdlib Go server on `127.0.0.1:8765` logging every raw request, registered
with `claude mcp add --transport http` and driven by `claude mcp list`'s health check. No
SDK, so the wire traffic is unfiltered.

**Client tested:** Claude Code 2.1.226. Claude Desktop and Cursor are not installed on this
machine and remain **untested**.

### What Claude Code actually sends

| Observation | Value |
| --- | --- |
| Protocol version | `2025-11-25` — **not** the sessionless `2026-07-28` revision |
| Handshake | Sends `initialize`, then `notifications/initialized` |
| Version header | `Mcp-Protocol-Version: 2025-11-25` on every request *after* `initialize` |
| Standalone SSE | **Yes** — issues `GET /mcp` with `Accept: text/event-stream` |
| Session id | Never required. We minted none and everything worked |
| New-revision headers | No `Mcp-Method` or `Mcp-Name` — those are `2026-07-28` only |
| Client capabilities | `roots.listChanged`, `elicitation` |
| Accept | `application/json, text/event-stream` — plain JSON replies accepted fine |

### Both experiments

**Lenient server** (answers `initialize`, no session id, `405` on the GET stream) →
`✔ Connected`, `tools/list` succeeded. The 405 on the SSE stream was shrugged off entirely.

**Strict server** (a pure `2026-07-28` server: `initialize` rejected with
`400 UnsupportedProtocolVersionError` listing only `2026-07-28`) → hard failure:

```
✘ Failed to connect — HTTP 400: Streamable HTTP error: Error POSTing to endpoint:
{"error":{"code":-32602,"data":{"supported":["2026-07-28"]},...}}
```

No fallback, no retry at a supported version. A pure new-revision server is unusable today.

**Verdict.** [ADR-0003](./adr/0003-stateless-mcp-server-without-sse.md) holds, with one
addition it did not spell out: we **must** implement the `initialize` handshake. Everything
else the old revision offers — sessions, the GET stream, resumability — can be skipped, and
skipping it costs nothing observable. Stateless Cloud Run stands.

## Incidental finding — Go version

`modelcontextprotocol/go-sdk` requires **Go 1.25.0**. This machine has **1.22.2**. The
toolchain has to be upgraded before the SDK can be used at all. Not hard, but it blocks the
first line of real backend code.

## Deployment — 2026-08-10

The API runs on Cloud Run (`learning-platform-api`, `asia-southeast1`, closest to Supabase's
`ap-southeast-1`) and the frontend as a static export on Firebase Hosting. Three facts the
deployment established that no amount of reading would have.

**`/healthz` never reaches a Cloud Run service.** Google's frontend answers it with its own
404 page and no `Server` header, while `/health`, `/livez`, `/readyz` and every other path
reach the router. The endpoint is `/health` now. A health check that works locally and 404s
in production is worse than none, because it is trusted.

**The database is only reachable through the pooler.** `db.<ref>.supabase.co` resolves to
IPv6 only and Cloud Run has no IPv6 egress, so Supavisor is a requirement rather than a
preference. This project is served by `aws-0`, not `aws-1` — the wrong host answers
`tenant/user not found` while the right one answers `password authentication failed`, which
identifies it without knowing the password. On the transaction pooler pgx must stop preparing
statements: `&default_query_exec_mode=exec`, which pgx v5.10 reads from the URL.

**A password reset takes a few minutes to reach the transaction pooler.** Session mode (5432)
accepted the new password immediately while transaction mode (6543) went on refusing it, and
then started accepting it unprompted. Worth knowing before concluding the password is wrong —
the two ports disagreeing is the signal.

### The full round trip, on real infrastructure

Everything in [the checklist](./backend-verification-checklist.md) passes, including step 6:
an Agent registered itself, was consented to through **our** screen's endpoints, authored a
Roadmap, and then read back the mark a Learner scored on its Quiz through the browser's API.
The `aud` on the Agent's token matched what `/.well-known/oauth-protected-resource`
advertises, and there is exactly one `learners` row for the person who is both.

Two smaller confirmations: our consent endpoints returned exactly the contract's shape against
a live authorization request, and marking held — `correct_answer` came back as the choice's
text, and a short answer submitted as `"  PG_LOCKS "` was accepted.

**Still unverified: a real MCP client.** All of the above was driven with curl, so the
handshake and the tool list were exercised by a client we wrote. Claude Code against the
deployed `/mcp` is the last untested thing, and it needs Site URL pointing at the frontend so
consent lands on our page rather than on `localhost:3000`.
