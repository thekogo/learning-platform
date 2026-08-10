-- Prerequisite 0.4: the entire audience binding for Agent tokens.
--
-- Supabase does not implement RFC 8707 resource indicators (phase-0-findings),
-- so a token issued to an Agent carries no statement about what it is for. The
-- backend refuses any Agent token whose `aud` is not MCP_JWT_AUDIENCE, and this
-- hook is the only thing that puts it there. Without it every Agent connection
-- is rejected *after* a successful consent — the worst place to fail.
--
-- Two things matter here and both are easy to get wrong:
--
--   1. The branch is on `client_id` being present in the claims, not on
--      `authentication_method`. Only the OAuth 2.1 authorization-code flow
--      issues a client_id, so website logins are left untouched — and, unlike a
--      branch on authentication_method, an Agent's token *refresh* still gets
--      stamped. Branching on 'oauth_provider/authorization_code' would drop the
--      audience at the first refresh and kill the connection an hour in.
--
--   2. The audience comes from a one-row table rather than a literal, so a new
--      deployment is one statement and no function redefinition:
--
--        insert into public.mcp_token_audience (audience)
--        values ('https://api.example.com/mcp')
--        on conflict (id) do update set audience = excluded.audience;
--
--      A table rather than a database setting, which is what this was first
--      written as: `alter database postgres set app.…` and
--      `alter role supabase_auth_admin set app.…` are both refused on Supabase
--      — the postgres role does not own the database and supabase_auth_admin is
--      reserved. Measured, not assumed.
--
--      With the table empty the hook stamps nothing and leaves the claims
--      alone. The backend then refuses the token with "not issued for", which
--      is exactly what a wrong audience produces — the difference is that the
--      database never asserted something untrue.
--
-- Terms are as defined in CONTEXT.md.

-- One row, enforced by the primary key: two audiences would mean the hook picks
-- one arbitrarily, and the failure would show up as "the Agent connected fine
-- yesterday".
create table if not exists public.mcp_token_audience (
  id         boolean     primary key default true,
  audience   text        not null,
  updated_at timestamptz not null default now(),

  constraint mcp_token_audience_singleton check (id)
);

grant  select on public.mcp_token_audience to supabase_auth_admin;
revoke all    on public.mcp_token_audience from anon, authenticated;

create or replace function public.custom_access_token_hook(event jsonb)
returns jsonb
language plpgsql
stable
set search_path = ''
as $$
declare
  audience text;
begin
  -- Website tokens have no client_id. Leave them exactly as issued.
  if event->'claims'->>'client_id' is null then
    return event;
  end if;

  select a.audience into audience from public.mcp_token_audience a limit 1;
  if audience is null or audience = '' then
    return event;
  end if;

  return jsonb_set(event, '{claims,aud}', to_jsonb(audience));
end;
$$;

-- Only the Auth server may call it, and nobody may read it through the API.
grant  usage   on schema public to supabase_auth_admin;
grant  execute on function public.custom_access_token_hook(jsonb) to supabase_auth_admin;
revoke execute on function public.custom_access_token_hook(jsonb) from anon, authenticated, public;
