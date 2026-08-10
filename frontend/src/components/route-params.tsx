"use client";

import { LinkButton, EmptyState, LoadingRegion, Skeleton } from "@/components/ui";
import { routes } from "@/lib/routes";

/**
 * Reads the ids a screen needs out of the query string.
 *
 * They travel in the query string because this app is a static export and a
 * static export cannot serve a path segment that was unknown at build time —
 * see `lib/routes.ts`. Everything downstream still receives plain props, so no
 * screen component knows or cares where its ids came from.
 *
 * Returns null when anything is missing. A repeated parameter is not resolved
 * by guessing: `URLSearchParams.get` takes the first, and a Learner who ended
 * up with two is better served by the "address is incomplete" screen than by
 * whichever Roadmap happened to be listed first.
 */
export function useRequiredParams<K extends string>(
  search: URLSearchParams,
  keys: readonly K[],
): Record<K, string> | null {
  const values = {} as Record<K, string>;
  for (const key of keys) {
    const value = search.get(key);
    if (!value) return null;
    values[key] = value;
  }
  return values;
}

/**
 * What a Learner sees when the address cannot say what to open — a hand-edited
 * URL, a truncated link in a chat client, a bookmark from an older build.
 *
 * It offers the way back rather than only reporting the problem: nothing here
 * is recoverable from the address itself.
 */
export function MissingAddress() {
  return (
    <EmptyState
      title="This address is incomplete"
      action={
        <LinkButton href={routes.roadmaps()} variant="primary">
          Go to your Roadmaps
        </LinkButton>
      }
    >
      It does not say which Roadmap to open, so there is nothing to show. Links from inside the
      app always carry it — this one may have been shortened or edited on the way here.
    </EmptyState>
  );
}

/**
 * The shell shown while the query string is being read.
 *
 * A static export serves the same HTML to every visitor, so the ids only exist
 * once the browser runs. That gap is real, if short, and it should look like
 * the app rather than like a blank page.
 */
export function RouteFallback() {
  return (
    <LoadingRegion label="Loading">
      <div className="space-y-4">
        <Skeleton className="h-8 w-2/3" />
        <Skeleton className="h-4 w-1/3" />
        <Skeleton className="h-40 w-full" />
      </div>
    </LoadingRegion>
  );
}
