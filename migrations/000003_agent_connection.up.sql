-- The API contract has two endpoints the initial schema cannot answer:
--   GET /api/me                 -> `agent_last_seen_at`
--   GET /api/connection-status  -> {connected, last_seen_at, client_name}
--
-- Phase 1 is one Learner and one Agent, so this is two columns on `learners`
-- rather than a connections table. When a Learner may connect several Agents,
-- this becomes a child table and these columns become its latest row.
--
-- `agent_client_name` is whatever the client announced in the MCP `initialize`
-- handshake (clientInfo.name) — "Claude Code", "Cursor". It is display text
-- for the onboarding page and is never trusted for authorization.

begin;

alter table learners
  add column agent_last_seen_at timestamptz,
  add column agent_client_name  text;

commit;
