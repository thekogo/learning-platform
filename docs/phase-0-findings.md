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

### Still to verify against a real project

Nothing here was run against a live Supabase project — there isn't one yet. When there is,
these two calls confirm the above in minutes:

```bash
curl -s https://<ref>.supabase.co/.well-known/oauth-authorization-server | jq
# look for: resource_parameter_supported, scopes_supported, authorization_response_iss_parameter_supported

# then decode a token issued through the OAuth flow and check aud / client_id
```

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
