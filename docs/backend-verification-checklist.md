# Backend verification checklist

Everything the Go backend does against Supabase was written blind, against a fake, before any
project existed. This is the list to work down once one does — and the parts of it that have
been run are marked below rather than deleted, because a runbook that only records its
successes is no use the second time.

**The order is the order things will fail in.** Each step depends on the ones above it, so a
failure at step 5 is almost always a lie about step 3. Do not skip ahead: a broken JWKS
looks exactly like a broken OAuth flow from the client's end.

Terms are as defined in [CONTEXT.md](../CONTEXT.md).

> **Run end to end, 2026-08-10.** Every step in this document now passes against real
> infrastructure — Supabase project `haeppzmaywtotctudpeg`, the API on Cloud Run
> (`asia-southeast1`), the frontend on Firebase Hosting. Step 6 included: an Agent authored a
> Roadmap, a Learner sat its Quiz through the browser's API, and the Agent read the mark back.
>
> Three things it caught that no amount of reading would have: `/healthz` never reaches a
> Cloud Run service, `authorization_id` is not a UUID, and the direct database host is IPv6
> only. All are recorded in [phase-0-findings](./phase-0-findings.md).
>
> What is **not** verified: a real MCP client. The flow was driven with curl, so the
> `initialize` handshake, the tool list and the token all come from a client we wrote. Step
> 5.3 with Claude Code is still ahead, and it needs Site URL pointing at the frontend.

## Conventions for this document

Set these once and every command below is copy-pasteable:

```bash
export SUPABASE_URL="https://<ref>.supabase.co"
export SUPABASE_ANON_KEY="<the project's anon key>"
export API="https://api.example.com"          # PUBLIC_BASE_URL of the Go backend
export EMAIL="verify+$(date +%s)@example.com" # a throwaway account per run
export PASSWORD="correct horse battery staple"
```

`jq` is assumed. Where a step says "record", keep the value: later steps use it.

---

## 0. Configuration prerequisites

These are settings, not code, and each one has a total, silent failure mode. Confirm all of
them before running anything else.

| # | Prerequisite | Why it is fatal |
| --- | --- | --- |
| 0.1 | **One apex domain** for frontend and API (`app.example.com` + `api.example.com`) | `SameSite=Lax` means a cross-site cookie is never sent. Nobody can sign in, and the browser reports nothing. |
| 0.2 | **`CORS_ALLOWED_ORIGINS`** lists the exact frontend origin, scheme included | Every browser call fails preflight. The API log stays clean, so it looks like a frontend bug. |
| 0.3 | **Asymmetric JWT signing keys** on the Supabase project (ES256 or RS256), not the legacy HS256 shared secret | `internal/identity/jwt.go` accepts only `RS256/384/512` and `ES256/384/512`. An HS256 project fails *every* Agent token with "not valid", and no amount of JWKS configuration helps. |
| 0.4 | **Custom Access Token Hook** stamping `aud` with `PUBLIC_BASE_URL + "/mcp"` | Supabase has no RFC 8707 resource indicators; this hook is the entire audience binding. Without it every Agent token is refused, after a successful OAuth consent — the worst possible place to fail. |
| 0.5 | **Email confirmation off** for Phase 1 | Phase 1 is email and password only. With confirmation on, signup returns no session and `signed_in` is `false`; that path works but there is no confirmation UI to finish it. |
| 0.6 | **`DATABASE_URL`** set | Otherwise `/health` reports `"database": false` and every data route answers 503. |
| 0.7 | **Dynamic client registration enabled** (Authentication → OAuth Server) | Off, `POST /auth/v1/oauth/clients/register` answers 403 and no Agent can register itself. There is no way to hand a client id to Claude Code by hand. |
| 0.8 | **Site URL points at the frontend**, Authorization Path is `/oauth/consent`, and that page exists | Supabase ships no consent screen; it redirects the Learner to ours. Wrong origin or missing page means a 404 in the middle of connecting an Agent, at a URL that looks like ours. |

Quick check that the process agrees with you:

```bash
# `/health`, not `/healthz`: Google's frontend swallows `/healthz` before Cloud Run
# ever sees it, and answers its own 404 page. Measured on the deployed service.
curl -s "$API/health" | jq
# expect: { "status": "ok", "database": true }
```

If `database` is `false`, stop. Nothing below will work.

---

## 1. The identity provider is reachable and asymmetric

**Fails as:** every Agent call returns 401 `"The bearer token is not valid"`, no matter what
the OAuth flow did.

```bash
curl -s "$SUPABASE_URL/auth/v1/.well-known/jwks.json" | jq
```

Expect a `keys` array with at least one entry. Check each one:

- `kty` is `RSA` or `EC` — **not** `oct`. An `oct` key means the project is still on the
  legacy HS256 secret; go back to prerequisite 0.3.
- `kid` is present and non-empty. `internal/identity/jwks.go` selects the key by `kid` and
  refuses a token whose header carries none.
- `use` is `sig` or absent. A key marked `enc` is skipped.

Also confirm the URL the backend will actually use. `JWKS_URL` defaults to
`SUPABASE_URL + "/auth/v1/.well-known/jwks.json"`; if the project serves it elsewhere, set
`JWKS_URL` explicitly.

Record the issuer for step 4:

```bash
curl -s "$SUPABASE_URL/auth/v1/.well-known/openid-configuration" | jq -r .issuer
# usually: https://<ref>.supabase.co/auth/v1  -> this is JWT_ISSUER
```

---

## 2. The Auth REST wire format, checked against Supabase directly

**Fails as:** signup or login returns 503 `"The identity provider returned an unexpected
error"`, or 200 with a Learner but no cookie.

This is the highest-risk step in the whole document. Run these against Supabase *first*, with
no Go in the way, and compare each response against what the proxy expects. The assumptions
are listed after each call; a mismatch means editing `internal/identity/supabase.go`, and
nothing else in the backend.

### 2.1 Signup

```bash
curl -s -i -X POST "$SUPABASE_URL/auth/v1/signup" \
  -H "apikey: $SUPABASE_ANON_KEY" \
  -H "Authorization: Bearer $SUPABASE_ANON_KEY" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}"
```

The proxy assumes:

- the path is `/auth/v1/signup`, and **both** the `apikey` header and an
  `Authorization: Bearer <anon key>` header are required. If Supabase now rejects one of
  them, or requires a different header, this is where it shows.
- the response carries `access_token`, `refresh_token`, and one of `expires_at` (absolute,
  Unix seconds) or `expires_in` (relative seconds). `expires_at` wins where both appear.
- the account id is at `user.id`, **or** — when no session is issued because confirmation is
  on — at the top-level `id`. Both are handled; confirm which one this project returns.
- `user.email` is present. If it is absent the submitted email is used instead.

Record `access_token` as `$PROVIDER_TOKEN` and `refresh_token` as `$PROVIDER_REFRESH`.

> If `user.id` is absent *and* top-level `id` is absent, signup will fail with
> `"The identity provider accepted the signup but returned no account id."` — and a Supabase
> account will exist with no Learner row behind it. Clean up any such account before
> retrying, or the next signup returns "already registered".

### 2.2 Password grant

```bash
curl -s -X POST "$SUPABASE_URL/auth/v1/token?grant_type=password" \
  -H "apikey: $SUPABASE_ANON_KEY" \
  -H "Authorization: Bearer $SUPABASE_ANON_KEY" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" | jq
```

The proxy assumes `grant_type` is a **query parameter**, not a body field, and that the body
is JSON rather than form-encoded. Both are easy for a provider to change and neither is
guessable from an error message.

### 2.3 Refresh

```bash
curl -s -X POST "$SUPABASE_URL/auth/v1/token?grant_type=refresh_token" \
  -H "apikey: $SUPABASE_ANON_KEY" \
  -H "Authorization: Bearer $SUPABASE_ANON_KEY" \
  -H "Content-Type: application/json" \
  -d "{\"refresh_token\":\"$PROVIDER_REFRESH\"}" | jq '{access_token, refresh_token, expires_in, expires_at}'
```

Confirm the response shape matches 2.1's. **Note whether `refresh_token` is rotated** — if
Supabase returns a new one, the backend stores it, which is correct; if it returns the same
one, that is also fine. What matters is that the field is present: an empty `refresh_token`
would be written over the good one and the session would die at the next refresh.

### 2.4 Logout

```bash
curl -s -o /dev/null -w '%{http_code}\n' -X POST "$SUPABASE_URL/auth/v1/logout" \
  -H "apikey: $SUPABASE_ANON_KEY" \
  -H "Authorization: Bearer $PROVIDER_TOKEN"
```

Expect 204 (or 200 with an empty body; both are accepted). The proxy sends the **Learner's**
access token here, not the anon key. Logout failure is swallowed deliberately — our session
is revoked either way — so a wrong shape here is invisible in normal use. Check it now or
never.

### 2.5 Error bodies

Deliberately fail a login and look at the body:

```bash
curl -s -X POST "$SUPABASE_URL/auth/v1/token?grant_type=password" \
  -H "apikey: $SUPABASE_ANON_KEY" -H "Authorization: Bearer $SUPABASE_ANON_KEY" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$EMAIL\",\"password\":\"definitely wrong\"}" -i | tail -5
```

The proxy reads the human message from the first non-empty of `error_description`,
`message`, `msg`, `error`, and maps the status: 400/422 → `bad_request`, 401/403 →
`unauthenticated`, 409 → `conflict`, 429 → 429 `unavailable`, anything else → 503
`unavailable`. If Supabase's message lives under a field not in that list, the Learner gets
a generic string instead of "Invalid login credentials" — usable, but worse.

Note in particular which status a **duplicate signup** returns: if it is 422 rather than 409,
the Learner sees a `bad_request` where `conflict` would be more accurate. Adjust the mapping
in `providerError` if so.

---

## 3. The same four calls, through the Go backend

**Fails as:** step 2 passed but the browser still cannot sign in.

```bash
COOKIES=$(mktemp)

# Signup — expect 201 and {"learner":{...},"signed_in":true}
curl -s -i -c "$COOKIES" -X POST "$API/api/auth/signup" \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"web-$EMAIL\",\"password\":\"$PASSWORD\"}"
```

Check, in this order:

1. **The `Set-Cookie` header** reads
   `lp_session=<opaque>; Path=/; Domain=...; Max-Age=2592000; HttpOnly; Secure; SameSite=Lax`.
   A missing `Secure` means `SESSION_COOKIE_INSECURE=true` is still set from local
   development. A missing `Domain`, or the wrong one, is prerequisite 0.1.
2. **The body contains no provider token.** `grep` it:
   ```bash
   curl -s -X POST "$API/api/auth/login" -H 'Content-Type: application/json' \
     -d "{\"email\":\"web-$EMAIL\",\"password\":\"$PASSWORD\"}" \
     | grep -E 'access_token|refresh_token' && echo "LEAK" || echo "clean"
   ```
   `clean` is the only acceptable output. This is ADR-0004's amended promise.
3. **The cookie value is not a JWT.** It is 43 characters of base64url with no dots. If it
   has two dots, something is handing the provider's token to the browser.
4. **The database holds only a hash:**
   ```sql
   select id, learner_id, length(token_hash), provider_expires_at, expires_at
     from web_sessions order by created_at desc limit 1;
   ```
   `length(token_hash)` must be 32. `provider_access_token` must be non-empty — the tokens
   live here and nowhere else.

Then the round trip:

```bash
curl -s -b "$COOKIES" "$API/api/auth/session" | jq
# expect: { "id": "...", "email": "web-...", "created_at": "..." } and nothing else

curl -s -o /dev/null -w '%{http_code}\n' -b "$COOKIES" -X POST "$API/api/auth/logout"   # 204
curl -s -o /dev/null -w '%{http_code}\n' -b "$COOKIES" "$API/api/auth/session"          # 401
```

### 3.1 Transparent refresh

This is the one behaviour that cannot be observed in under an hour without help, and the one
whose failure is worst: sessions that silently die when the provider's token expires.

Age a session by hand and then use it:

```sql
update web_sessions set provider_expires_at = now() + interval '30 seconds'
 where id = '<the session id from above>';
```

```bash
curl -s -b "$COOKIES" "$API/api/auth/session" | jq -r .id     # must still succeed
```

```sql
select provider_expires_at from web_sessions where id = '<same id>';
-- must have jumped roughly an hour into the future
```

If the call returns 401 and the row is revoked, the refresh grant in 2.3 is wrong. That is
the failure this step exists to catch.

---

## 4. The `aud` hook

**Fails as:** the Agent completes consent, the client says it is connected, and then every
tool call returns 401 `"The bearer token was not issued for ..."`.

The hook fires for **every** token issuance, including ordinary website logins, so check
both kinds of token.

Decode the web-session provider token from step 2:

```bash
echo "$PROVIDER_TOKEN" | cut -d. -f2 | tr '_-' '/+' \
  | base64 -d 2>/dev/null | jq '{iss, aud, sub, exp, client_id, email}'
```

- `iss` must equal `JWT_ISSUER` exactly (step 1). A trailing slash difference is enough to
  refuse every token.
- `sub` is what lands in `learners.auth_subject`. It must be stable across logins for the
  same person — this is the join between the authorization server and the Learner.
- `client_id` should be **absent** on a password-grant token. The hook must branch on its
  presence: a web-session token stamped with the MCP endpoint's audience is not wrong for us
  today (the backend never validates browser tokens — it validates the cookie), but it is a
  claim asserting something untrue, and it will matter the moment anything else reads it.

Then decode an Agent token obtained in step 5 and check:

- `aud` equals `PUBLIC_BASE_URL + "/mcp"` exactly, character for character. Compare against
  what the backend advertises:
  ```bash
  curl -s "$API/.well-known/oauth-protected-resource" | jq -r .resource
  ```
  These two strings must be identical. A `http` vs `https`, a trailing slash, or a port
  number is a total failure.
- `client_id` is **present**.

If `aud` is missing entirely, the hook did not fire for the OAuth path, or it fired and
returned the claims unchanged.

---

## 5. The MCP OAuth flow, end to end

**Fails as:** `claude mcp list` reports `✘ Failed to connect`, with a message that names the
last thing to go wrong rather than the first.

### 5.1 Discovery documents

```bash
curl -s "$API/.well-known/oauth-protected-resource" | jq
curl -s "$API/.well-known/oauth-protected-resource/mcp" | jq   # same document, RFC 9728 §3.1
```

Expect:

```json
{
  "resource": "https://api.example.com/mcp",
  "bearer_methods_supported": ["header"],
  "authorization_servers": ["https://<ref>.supabase.co/auth/v1"]
}
```

**No `scopes_supported`, and that is deliberate.** RFC 9728 makes it optional. It used to
advertise `learning-platform`, and a client that reads a scope here asks the authorization
server for it — Supabase refuses anything outside its own OIDC set with
`invalid_request: unsupported scope`, which kills the flow before the consent screen and
names the scope rather than the cause. Access is all-or-nothing anyway (Q12), so there is
nothing to name.

If `authorization_servers` is **absent**, `OAUTH_AUTHORIZATION_SERVER` and `SUPABASE_URL`
are both unset — the backend omits the field rather than advertising an empty string, so
this is a configuration error showing up honestly.

Then the authorization server's own document:

```bash
# Note the path. NOT the project root: /.well-known/oauth-authorization-server is a 404
# there. The issuer is $SUPABASE_URL/auth/v1 and the document lives under it.
curl -s "$SUPABASE_URL/auth/v1/.well-known/oauth-authorization-server" | jq \
  '{issuer, authorization_endpoint, token_endpoint, registration_endpoint,
    scopes_supported, resource_parameter_supported,
    authorization_response_iss_parameter_supported, code_challenge_methods_supported}'
```

Run 2026-08-10; results in [phase-0-findings](./phase-0-findings.md). In short:

- `resource_parameter_supported` is absent — RFC 8707 is still unimplemented, which is why
  step 4 exists at all. **If it ever turns `true`, that is a material change**: real resource
  indicators are better than a static `aud`, and ADR-0004's exit path gets shorter. Record it
  rather than acting on it mid-verification.
- `scopes_supported` is **not** empty as predicted — it is the OIDC set (`openid`, `profile`,
  `email`, `phone`, `offline_access`), and `learning-platform` was not on it. Asking for our
  invented scope was measured being refused with `invalid_request: unsupported scope`, so we
  no longer advertise one at all.
- `registration_endpoint` is **absent because DCR is disabled**, not because it is missing.
  `POST /auth/v1/oauth/clients/register` answers 403
  `oauth_dynamic_client_registration_disabled`. Enable it in the dashboard; without it every
  Agent needs a client id created by hand, which is a different onboarding story than the one
  the product assumes.

### 5.2 Transport shape, before any token

These need no credentials and catch ADR-0003 regressions immediately:

```bash
curl -s -o /dev/null -w '%{http_code} allow=%header{Allow}\n' "$API/mcp"            # 405 allow=POST
curl -s -o /dev/null -w '%{http_code}\n' -X DELETE "$API/mcp"                       # 405
curl -s -i -X POST "$API/mcp" -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' -d '{}' | grep -i 'www-authenticate'
# expect: WWW-Authenticate: Bearer resource_metadata="https://api.example.com/.well-known/oauth-protected-resource"
```

The `resource_metadata` URL must be fetchable from the public internet. A client that cannot
reach it cannot start the flow, and the error it shows will be about the token, not the URL.

### 5.3 The real client

```bash
claude mcp add --transport http learning-platform "$API/mcp"
claude mcp list
```

Expect `✔ Connected`. The browser will stop at **our** consent screen on the way — that is
prerequisite 0.8, and it is the only part of this flow we wrote. Watch three things there,
because this is the first time either of them meets a real authorization request:

- the client name shown is what the Agent registered as, not a raw id
- the scopes listed are what Supabase says were requested. Our RFC 9728 document advertises
  `learning-platform`, which is not on Supabase's list — if the client asked for it and was
  refused, the flow fails *before* the consent screen with `invalid_scope`, and the fix is to
  stop advertising a scope the authorization server does not know.
- **Deny once, on purpose**, before approving. It must land back at the Agent with
  `access_denied` rather than on an error page of ours.

Then confirm the two calls the backend made on the Learner's behalf were shaped right — the
`GET` response body and the `/consent` request body were inferred, not measured
([phase-0-findings](./phase-0-findings.md)). A mismatch shows up here as a consent screen
with an empty client name, or an approval that returns no `redirect_url`. Then confirm on the wire what phase-0 measured:

- the client sends `initialize` and the server answers **plain JSON**, not `text/event-stream`
- no `Mcp-Session-Id` response header
- the standalone `GET /mcp` gets 405 and the client carries on regardless

With a token in hand, drive the handshake directly:

```bash
export AGENT_TOKEN="<access token from the OAuth flow>"

curl -s -i -X POST "$API/mcp" \
  -H "Authorization: Bearer $AGENT_TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -H 'Mcp-Protocol-Version: 2025-11-25' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{
        "protocolVersion":"2025-11-25","capabilities":{},
        "clientInfo":{"name":"curl","version":"0"}}}' | head -20
```

Check the headers say `Content-Type: application/json` and carry no `Mcp-Session-Id`, then:

```bash
curl -s -X POST "$API/mcp" -H "Authorization: Bearer $AGENT_TOKEN" \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -H 'Mcp-Protocol-Version: 2025-11-25' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' \
  | jq -r '.result.tools[].name'
```

Expect exactly eleven names: `list_roadmaps`, `create_roadmap`, `update_roadmap`,
`add_milestone`, `update_milestone`, `delete_milestone`, `reorder_milestones`, `attach_quiz`,
`update_quiz`, `get_progress`, `get_attempt_detail`.

### 5.4 The Learner behind the token

The first tool call creates the Learner row if the `sub` has never been seen. Confirm the
Agent and the website resolve to **one** Learner, not two:

```sql
select id, auth_subject, email, agent_last_seen_at, agent_client_name from learners;
```

There must be exactly one row per person. Two rows with different `auth_subject` values for
the same email means the OAuth flow and the password flow are issuing different subjects,
which breaks the product's core premise — the Agent would be writing into an account the
Learner cannot see. Stop and resolve this before anything else.

`agent_last_seen_at` must be set and `agent_client_name` must name the client from the
`initialize` handshake. Then:

```bash
curl -s -b "$COOKIES" "$API/api/connection-status" | jq
# expect: { "connected": true, "last_seen_at": "...", "client_name": "Claude Code" }
```

---

## 6. One full round trip

The last check, and the only one that proves the product rather than the plumbing. Through
the Agent, then through the browser:

1. `create_roadmap` with 3 Milestones, each citing a Reference, the first carrying a Quiz.
2. `GET $API/api/roadmaps` with the cookie — the Roadmap is there, `milestone_count` is 3.
3. `GET .../quiz` — confirm by eye that `is_correct`, `accepted_answers` and `explanation`
   appear **nowhere** in the body. This is asserted in three separate tests, but it is worth
   one human look against real data.
4. `POST .../quiz/attempts` — marked immediately, `correct_answer` is the option's text.
5. `get_progress` through the Agent — the mark the browser just produced is visible.

That last step is the whole bet: the Agent reads back what the Learner did. If it works, the
backend is verified.

---

## Things this list deliberately does not cover

- **Self-service password reset, email verification, social sign-in.** Phase 1.5. Completing
  a reset started from the Supabase dashboard *is* built — `POST /api/auth/reset-password`,
  covered by its own tests — but nothing in this list exercises it end to end, because the
  trigger is a human clicking a button in a dashboard.
- **Load or concurrency.** The idempotency race is covered by unit tests; nothing here is
  sized for traffic that does not exist yet.
- **Cloud Run cold starts.** Statelessness makes scale-to-zero safe by construction
  (ADR-0003); the first request after a scale-to-zero is slow, not wrong.
- **Claude Desktop and Cursor.** Still untested, as they were in phase-0. If either is
  available when this list is run, repeat step 5.3 against it and record the result.
