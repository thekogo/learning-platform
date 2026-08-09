/**
 * The one switch between the mock layer and the real Go API.
 *
 *   NEXT_PUBLIC_API_MODE=mock   in-browser mock (MSW), no backend required
 *   NEXT_PUBLIC_API_MODE=live   real Go API at NEXT_PUBLIC_API_BASE_URL
 *
 * Nothing else in the app is allowed to read these variables directly.
 *
 * There are no identity-provider variables here on purpose. Per ADR-0004 the
 * browser talks to the Go API and nothing else; authentication is an opaque
 * `lp_session` cookie the backend sets, which this code cannot read and does
 * not need to.
 */

export type ApiMode = "mock" | "live";

/** Defaults to `mock` so a fresh checkout is demonstrable with no backend. */
export const API_MODE: ApiMode =
  process.env.NEXT_PUBLIC_API_MODE === "live" ? "live" : "mock";

export const IS_MOCK = API_MODE === "mock";

/**
 * Base path for every call. Relative in mock mode so the service worker can
 * intercept it; absolute (or same-origin) in live mode.
 *
 * If this points at another origin the Go API must send
 * `Access-Control-Allow-Credentials: true` and an explicit allowed origin,
 * because every request is made with `credentials: "include"`.
 */
export const API_BASE_URL: string = IS_MOCK
  ? "/api"
  : (process.env.NEXT_PUBLIC_API_BASE_URL ?? "/api").replace(/\/+$/, "");

/** The MCP endpoint the Learner points their Agent at. */
export const MCP_URL =
  process.env.NEXT_PUBLIC_MCP_URL ?? "https://mcp.learning-platform.dev/mcp";

export const MCP_SERVER_NAME = process.env.NEXT_PUBLIC_MCP_SERVER_NAME ?? "learning-platform";
