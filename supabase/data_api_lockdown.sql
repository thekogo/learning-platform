-- Take the Data API away from the browser-facing roles.
--
-- The schema has no RLS by design: authorization lives in the Go backend, and
-- ADR-0004 keeps logic out of the database so the project stays portable. But
-- Supabase grants `anon` and `authenticated` full access to every new table in
-- `public`, and PostgREST serves them to anyone holding the anon key — which is
-- a publishable key, not a secret. Without RLS, that is unrestricted read and
-- write on every table.
--
-- The frontend never talks to Supabase (ADR-0004) and the backend connects as
-- `postgres`, so nothing legitimate uses PostgREST at all. Revoking `usage` on
-- the schema is the blunt version: the roles cannot see the tables, so no future
-- table can be exposed by being forgotten about.
--
-- Plain SQL and portable: on a non-Supabase Postgres these roles do not exist
-- and the file is simply not run.

revoke all on all tables    in schema public from anon, authenticated;
revoke all on all sequences in schema public from anon, authenticated;
revoke all on all functions in schema public from anon, authenticated;
revoke usage on schema public from anon, authenticated;

-- Objects created later inherit nothing either.
alter default privileges in schema public revoke all on tables    from anon, authenticated;
alter default privileges in schema public revoke all on sequences from anon, authenticated;
alter default privileges in schema public revoke all on functions from anon, authenticated;
