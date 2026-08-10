# Supabase-only SQL

Everything in `migrations/` is plain Postgres and runs against the integration-test
container. The two files here cannot: they name roles (`anon`, `authenticated`,
`supabase_auth_admin`) that only exist on a Supabase project, and they configure the
authorization server rather than the schema. Per
[ADR-0004](../docs/adr/0004-supabase-is-postgres-plus-an-authorization-server.md) that is
the whole point of keeping them separate — dropping Supabase means deleting this directory,
not unpicking the schema.

Apply order, once per project, after `migrations/`:

| File | What it does |
| --- | --- |
| [`data_api_lockdown.sql`](./data_api_lockdown.sql) | Takes PostgREST away from `anon` and `authenticated` |
| [`custom_access_token_hook.sql`](./custom_access_token_hook.sql) | Stamps `aud` on Agent tokens — prerequisite 0.4 |

## The audience is a row, not a literal

`custom_access_token_hook` reads the audience from `public.mcp_token_audience` instead of
hardcoding it, so pointing the project at a new deployment is one statement and no function
redefinition:

```sql
insert into public.mcp_token_audience (audience)
values ('https://api.example.com/mcp')
on conflict (id) do update set audience = excluded.audience, updated_at = now();
```

It must equal `PUBLIC_BASE_URL + "/mcp"` exactly — character for character, and the same
string `GET /.well-known/oauth-protected-resource` returns in its `resource` field.

A table because a setting is not available: `alter database postgres set app.…` is refused
(the `postgres` role does not own the database) and `alter role supabase_auth_admin set app.…`
is refused too (reserved role, superuser only). Both were tried against the live project.

**With the table empty the hook stamps nothing.** That is deliberate: a token with no `aud`
is refused by the backend with "not issued for", the same rejection a wrong audience
produces, but without the database having asserted something untrue.

The whole path has been run end to end on the live project — register a client, authorize,
approve, exchange the code — and the resulting Agent token carried the audience, and still
carried it after a refresh. See [phase-0-findings](../docs/phase-0-findings.md).

## The dashboard settings SQL cannot reach

Four settings, none of which has an API here. Each one is silent when wrong.

| Where | Setting | What breaks without it |
| --- | --- | --- |
| Authentication → Hooks | **Customize Access Token (JWT) Claims** → Postgres → schema `public`, function `custom_access_token_hook` | The function above never runs. Every Agent token is refused after a successful consent. |
| Authentication → Sign In / Providers → Email | **Confirm email off** | Signup returns no session, and Phase 1 has no confirmation flow. It also makes duplicate signups return a fabricated account id — see phase-0-findings. |
| Authentication → OAuth Server | **Dynamic client registration on** | `POST /auth/v1/oauth/clients/register` answers 403 and no Agent can register itself. There is no way to hand Claude Code a client id by hand. |
| Authentication → OAuth Server + URL Configuration | **Site URL** = the frontend origin, **Authorization Path** = `/oauth/consent` | Supabase ships no consent screen and redirects the Learner to ours. Wrong origin or missing page is a 404 in the middle of connecting an Agent. |

The hook's function signature must stay `custom_access_token_hook(event jsonb) returns jsonb`
and `supabase_auth_admin` needs `execute` on it plus `usage` on `public` — both granted by
the file above, and the lockdown deliberately leaves that role alone.
