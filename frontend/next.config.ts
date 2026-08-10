import type { NextConfig } from "next";

/**
 * Built as a static export and served from Firebase Hosting.
 *
 * Nothing here needs a server: every screen fetches from the Go API in the
 * browser, and the session is a cookie that API sets, so there is no rendering
 * that depends on who is asking (ADR-0004). What a static export costs is
 * dynamic route segments — `/roadmaps/{id}` cannot be prerendered because the
 * ids belong to one Learner and do not exist at build time — which is why ids
 * travel in the query string. See `src/lib/routes.ts`.
 *
 * Deliberately no `trailingSlash`. It would emit each route as a directory and
 * make Firebase answer `/oauth/consent?authorization_id=…` with a 301 to the
 * slashed form — an extra hop, carrying a query string that matters, in the
 * middle of the OAuth handshake. Flat `.html` files served by Firebase's
 * `cleanUrls` land on the first request instead.
 */
const nextConfig: NextConfig = {
  output: "export",
};

export default nextConfig;
