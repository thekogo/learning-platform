# The MCP server is stateless and never opens an SSE stream

MCP protocol revisions `2025-03-26` through `2025-11-25` gave servers a session
(`Mcp-Session-Id`), a standalone GET stream for server-initiated messages, and resumable
SSE — all of which need shared state that a horizontally scaled, scale-to-zero Cloud Run
service cannot hold without an external store. Revision `2026-07-28` removed all three:
every message is now a plain POST. We target that shape — one POST in, one JSON object out,
no SSE, no stored session — because none of our tools need progress notifications or
server-initiated messages, so the entire session mechanism buys us nothing.

For older clients we accept an `Mcp-Session-Id` header and ignore it, mint a value without
binding anything to it, and answer GET and DELETE on the MCP endpoint with 405. This is a
pretence of session support that costs nothing and keeps existing clients working.

## Consequences

- Any future feature that genuinely needs to push to a client (live progress from a long
  task, subscriptions) breaks this decision and needs revisiting, not patching.
- Which clients we actually support is an empirical question. It has to be verified against
  real ones before launch, not inferred from the spec.

## Verified 2026-08-10

Measured against Claude Code 2.1.226 with a raw-logging probe server
([findings](../phase-0-findings.md)). It speaks `2025-11-25`, so a pure `2026-07-28` server
fails hard with no fallback — we must implement the `initialize` handshake, which this ADR
did not originally say. Everything else holds: the client never needs a session id, and it
accepts a `405` on the GET stream without complaint.
