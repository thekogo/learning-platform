"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";

import { useConnectionStatus } from "@/lib/api/hooks";
import { readableError } from "@/lib/api/errors";
import { cx, relativeTime } from "@/lib/format";
import { Card, Skeleton, Spinner } from "@/components/ui";
import { routes } from "@/lib/routes";

/**
 * The whole point of the Connect page.
 *
 * A Learner who has just pasted a command cannot tell whether it worked. This
 * polls `/api/connection-status` and answers that question without being asked,
 * without a refresh, and without ambiguity.
 */
export function ConnectionIndicator() {
  const { data, isLoading, isError, error, refetch, isFetching, dataUpdatedAt } =
    useConnectionStatus();

  // Re-render on a timer so "just now" does not silently become a lie.
  const [, setTick] = useState(0);
  useEffect(() => {
    const id = setInterval(() => setTick((value) => value + 1), 10_000);
    return () => clearInterval(id);
  }, []);

  // The moment of transition is the moment worth celebrating.
  const wasConnected = useRef<boolean | null>(null);
  const [justConnected, setJustConnected] = useState(false);
  useEffect(() => {
    if (data == null) return;
    if (wasConnected.current === false && data.connected) {
      setJustConnected(true);
      const id = setTimeout(() => setJustConnected(false), 12_000);
      return () => clearTimeout(id);
    }
    wasConnected.current = data.connected;
  }, [data]);

  if (isLoading && !data) {
    return (
      <Card className="p-6">
        <div role="status" aria-live="polite">
          <span className="sr-only">Checking whether an Agent has connected</span>
          <Skeleton className="h-4 w-40" />
          <Skeleton className="mt-3 h-7 w-64" />
          <Skeleton className="mt-3 h-4 w-52" />
        </div>
      </Card>
    );
  }

  if (isError && !data) {
    return (
      <Card className="border-danger/30 bg-danger-soft p-6">
        <div role="alert">
          <h2 className="text-base font-semibold text-danger">
            Cannot check the connection right now
          </h2>
          <p className="mt-1 text-sm text-foreground/80">{readableError(error)}</p>
          <button
            type="button"
            onClick={() => void refetch()}
            className="mt-4 rounded-lg border border-input bg-card px-3 py-1.5 text-sm font-medium hover:bg-background"
          >
            Check again
          </button>
        </div>
      </Card>
    );
  }

  const connected = data?.connected ?? false;
  const clientName = data?.client_name?.trim() || "your Agent";

  return (
    <Card
      className={cx(
        "relative overflow-hidden p-6 transition-colors duration-500 sm:p-7",
        connected ? "border-success/40 bg-success-soft" : "border-border",
      )}
    >
      {justConnected ? (
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 bg-linear-to-br from-success/10 to-transparent"
        />
      ) : null}

      <div className="relative flex flex-col gap-5 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-start gap-4">
          <StatusDot connected={connected} />

          {/*
            One live region for the whole status. It is what a screen-reader user
            hears when the connection lands, and it is the only announcement.
          */}
          <div role="status" aria-live="polite" className="min-w-0">
            {connected ? (
              <>
                <p className="text-xs font-semibold tracking-wide text-success uppercase">
                  {justConnected ? "Connected" : "Live"}
                </p>
                <h2 className="mt-1 text-xl font-semibold tracking-tight text-balance">
                  Connected from {clientName}
                </h2>
                <p className="mt-1 text-sm text-foreground/75">
                  Last seen {relativeTime(data?.last_seen_at)}. Your Agent can author Roadmaps into
                  this account now.
                </p>
              </>
            ) : (
              <>
                <p className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                  Waiting
                </p>
                <h2 className="mt-1 text-xl font-semibold tracking-tight text-balance">
                  No connection yet
                </h2>
                <p className="mt-1 max-w-md text-sm text-muted-foreground">
                  This page is watching. It will change on its own the moment your Agent connects —
                  you do not need to refresh or come back.
                </p>
              </>
            )}
          </div>
        </div>

        {connected ? (
          <Link
            href={routes.roadmaps()}
            className="inline-flex shrink-0 items-center justify-center rounded-lg bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:opacity-90"
          >
            Go to your Roadmaps
          </Link>
        ) : null}
      </div>

      <div className="relative mt-5 flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-border/70 pt-3 text-xs text-muted-foreground">
        <span className="inline-flex items-center gap-1.5">
          {isFetching ? <Spinner className="size-3" /> : null}
          Checked {relativeTime(dataUpdatedAt ? new Date(dataUpdatedAt).toISOString() : null)}
        </span>
        <span aria-hidden="true">·</span>
        <span>{connected ? "Re-checking every 20 seconds" : "Re-checking every 3 seconds"}</span>
        {isError ? (
          <>
            <span aria-hidden="true">·</span>
            <span className="text-danger">Last check failed — still trying</span>
          </>
        ) : null}
      </div>
    </Card>
  );
}

function StatusDot({ connected }: { connected: boolean }) {
  return (
    <span aria-hidden="true" className="relative mt-1 grid size-9 shrink-0 place-items-center">
      <span
        className={cx(
          "absolute inset-0 rounded-full",
          connected ? "bg-success/15" : "bg-muted-foreground/10",
        )}
      />
      <span
        className={cx(
          "absolute inset-1.5 rounded-full",
          connected ? "animate-livepulse bg-success/30" : "animate-livepulse bg-muted-foreground/20",
        )}
      />
      <span
        className={cx(
          "relative size-2.5 rounded-full",
          connected ? "bg-success" : "bg-muted-foreground/60",
        )}
      />
    </span>
  );
}
