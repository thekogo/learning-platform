"use client";

import { useEffect, useState, type ReactNode } from "react";

import { IS_MOCK } from "@/lib/env";
import { Spinner } from "./ui";

/**
 * In mock mode nothing may render until the service worker is intercepting,
 * otherwise the first queries escape to a backend that does not exist. In live
 * mode this component is a pass-through and MSW is never imported.
 */
export function MockGate({ children }: { children: ReactNode }) {
  const [ready, setReady] = useState(!IS_MOCK);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (!IS_MOCK) return;
    let cancelled = false;

    void import("@/mocks/browser")
      .then(({ startMockApi }) => startMockApi())
      .then(() => {
        if (!cancelled) setReady(true);
      })
      .catch(() => {
        if (!cancelled) setFailed(true);
      });

    return () => {
      cancelled = true;
    };
  }, []);

  if (failed) {
    return (
      <div className="mx-auto max-w-md px-6 py-24 text-center">
        <h1 className="text-lg font-semibold">The mock API could not start</h1>
        <p className="mt-2 text-sm text-muted-foreground">
          <code className="rounded bg-muted px-1 py-0.5">public/mockServiceWorker.js</code> is
          missing or the browser refused to register it. Run{" "}
          <code className="rounded bg-muted px-1 py-0.5">npx msw init public/</code>, or set{" "}
          <code className="rounded bg-muted px-1 py-0.5">NEXT_PUBLIC_API_MODE=live</code> to talk
          to the Go API instead.
        </p>
      </div>
    );
  }

  if (!ready) {
    return (
      <div
        role="status"
        aria-live="polite"
        className="flex min-h-screen items-center justify-center gap-3 text-sm text-muted-foreground"
      >
        <Spinner />
        Starting the mock API…
      </div>
    );
  }

  return <>{children}</>;
}
