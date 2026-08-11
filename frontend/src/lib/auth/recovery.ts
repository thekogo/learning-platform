"use client";

/**
 * Reads the credentials Supabase leaves in the URL fragment of a recovery link.
 *
 * The Dashboard's "send password recovery" button cannot be given a redirect
 * target, so Supabase verifies the link and then drops the browser on the site
 * root with everything in the fragment:
 *
 *   https://host/#access_token=…&refresh_token=…&type=recovery&expires_in=3600
 *
 * Everything after `#` is client-side only — it never reaches Firebase Hosting
 * and never reaches the Go API. That is the whole reason this file exists, and
 * also the whole risk: those are live credentials sitting in the address bar,
 * in the back-button history, and in anything that later reads `document.URL`.
 * So the fragment is stripped with `history.replaceState` the instant it is
 * read, before a single request goes out, and the access token is handed back
 * as an ordinary value for a component to hold in React state. It is never
 * written to `localStorage`, `sessionStorage`, a cookie or a query string.
 *
 * The refresh token beside it is deliberately not read. This frontend has no
 * Supabase session (ADR-0004) and nothing to do with a long-lived credential;
 * stripping the fragment throws it away, which is the correct fate for it.
 */

export interface RecoveryGrant {
  /**
   * Supabase's short-lived JWT. Valid for about an hour, single use, and
   * superseded the moment a newer recovery email is sent.
   */
  accessToken: string;
}

/**
 * The fragment is delivered once per page load and consumed once, so the read
 * is memoised at module scope rather than per component.
 *
 * This is not a micro-optimisation. Reading is destructive — the second read
 * finds an address that has already been cleaned — so a caller that reads twice
 * gets nothing the second time. React calls a `useState` initialiser more than
 * once under StrictMode, which would otherwise mean the grant existing in
 * production and vanishing in development.
 */
let consumed = false;
let grant: RecoveryGrant | null = null;

/**
 * The grant this page load arrived with, or null. Safe to call from a render:
 * it touches only `location` and `history`, and it answers identically however
 * many times it is asked.
 */
export function takeRecoveryGrant(): RecoveryGrant | null {
  if (!consumed) {
    consumed = true;
    grant = readAndStrip();
  }
  return grant;
}

function readAndStrip(): RecoveryGrant | null {
  if (typeof window === "undefined") return null;

  const fragment = window.location.hash.replace(/^#/, "");
  if (!fragment) return null;

  const params = new URLSearchParams(fragment);
  const accessToken = params.get("access_token");

  // An ordinary anchor — `#references`, say — has no token in it and is none of
  // this file's business. Leave it exactly where the Learner put it.
  if (accessToken === null) return null;

  // Before anything else, and unconditionally: any fragment carrying an access
  // token is a fragment that must not survive this line, whatever `type` says.
  // The refresh token goes with it, unread.
  stripFragment();

  // Other flows (magic link, email confirmation) use the same fragment shape.
  // Only a recovery is this screen's to act on; the rest are simply discarded.
  if (params.get("type") !== "recovery") return null;
  if (!accessToken) return null;

  return { accessToken };
}

/**
 * Rewrites the address to the same page without its fragment, keeping the
 * history entry — and the router state Next.js stored on it — intact. This
 * replaces rather than pushes, so the back button cannot walk the Learner into
 * a URL that still holds the token.
 */
function stripFragment(): void {
  const { pathname, search } = window.location;
  window.history.replaceState(window.history.state, "", `${pathname}${search}`);
}

/**
 * Back to a page load that has not yet looked at its fragment. Used by the test
 * suite, which has to set up a fresh arrival for each case.
 */
export function resetRecoveryGrantForTests(): void {
  consumed = false;
  grant = null;
}
