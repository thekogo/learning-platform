import { setupWorker } from "msw/browser";

import { handlers } from "./handlers";

export const worker = setupWorker(...handlers);

let starting: Promise<unknown> | null = null;

/** Idempotent — React strict mode mounts twice in development. */
export function startMockApi(): Promise<unknown> {
  starting ??= worker.start({
    onUnhandledRequest: "bypass",
    quiet: true,
    serviceWorker: { url: "/mockServiceWorker.js" },
  });
  return starting;
}
