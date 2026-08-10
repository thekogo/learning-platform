/**
 * Fixture authorization requests for the mock layer.
 *
 * There is no OAuth server behind the demo, so an `authorization_id` cannot be
 * minted by connecting an Agent the way it is in production. These stand in for
 * the rows Supabase would have created, and the ids are fixed so the consent
 * screen can be opened by hand at
 * `/oauth/consent?authorization_id=…`.
 *
 * Kept out of `handlers.ts` because the consent screen itself reads the ids to
 * offer them in mock mode, and nothing in the app may import MSW.
 */

import type { AuthorizationRequest } from "@/lib/api/types";

export interface MockAuthorization extends AuthorizationRequest {
  /** How the demo describes this case in the mock-mode hint. */
  label: string;
}

/**
 * Three cases worth being able to see. Any other id is unknown, which is what
 * an expired or already-answered request looks like from here: a 404.
 */
export const MOCK_AUTHORIZATIONS: MockAuthorization[] = [
  {
    label: "Asking, with scopes",
    authorization_id: "9c3f1a80-0001-4c00-b000-000000000001",
    client_name: "Claude Code",
    redirect_uri: "https://claude.ai/api/mcp/auth_callback",
    scopes: ["roadmaps:read", "roadmaps:write", "progress:read"],
    already_approved: false,
    redirect_url: null,
  },
  {
    /*
     * The realistic case today: Supabase's OAuth server has no scope
     * management yet, so the `scope` string arrives empty (ADR-0004). The
     * screen must say that plainly rather than render an empty list.
     */
    label: "Asking, no scopes",
    authorization_id: "9c3f1a80-0002-4c00-b000-000000000002",
    client_name: "Cursor",
    redirect_uri: "https://cursor.com/oauth/callback",
    scopes: [],
    already_approved: false,
    redirect_url: null,
  },
  {
    label: "Already approved",
    authorization_id: "9c3f1a80-0003-4c00-b000-000000000003",
    client_name: "Claude Desktop",
    redirect_uri: "https://claude.ai/api/mcp/auth_callback",
    scopes: [],
    already_approved: true,
    redirect_url:
      "https://claude.ai/api/mcp/auth_callback?code=mock-already-approved&state=mock-state",
  },
];

export function findMockAuthorization(
  authorizationId: string,
): MockAuthorization | undefined {
  return MOCK_AUTHORIZATIONS.find((entry) => entry.authorization_id === authorizationId);
}

/**
 * What Supabase hands back once a decision is recorded. An approval carries a
 * code, a denial carries `error=access_denied` — the frontend follows either
 * without interpreting it.
 */
export function mockDecisionRedirect(
  authorization: MockAuthorization,
  decision: "approve" | "deny",
): string {
  const url = new URL(authorization.redirect_uri);
  if (decision === "approve") {
    url.searchParams.set("code", `mock-${authorization.authorization_id.slice(0, 8)}`);
  } else {
    url.searchParams.set("error", "access_denied");
    url.searchParams.set("error_description", "The Learner denied the request.");
  }
  url.searchParams.set("state", "mock-state");
  return url.toString();
}
