"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { createContext, useContext, useEffect, useState, type ReactNode } from "react";

import { useConnectionStatus } from "@/lib/api/hooks";
import { IS_MOCK } from "@/lib/env";
import { cx } from "@/lib/format";
import { routes } from "@/lib/routes";
import { useAuth } from "./auth/auth-gate";

const NAV = [
  { href: "/roadmaps", label: "Roadmaps" },
  { href: "/connect", label: "Connect" },
];

/** Lets a mounted page widen the shared `<main>` — see `WideMain` below. */
const SetMainWideContext = createContext<(wide: boolean) => void>(() => {});

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const { learner, signOut, isSigningOut } = useAuth();
  const [mainWide, setMainWide] = useState(false);

  return (
    <SetMainWideContext.Provider value={setMainWide}>
      <div className="flex min-h-screen flex-col">
        <a
          href="#main"
          className="sr-only rounded-lg focus:not-sr-only focus:absolute focus:top-3 focus:left-3 focus:z-50 focus:bg-card focus:px-4 focus:py-2 focus:text-sm focus:shadow-lg"
        >
          Skip to content
        </a>

        {IS_MOCK ? <MockBanner /> : null}

        <header className="sticky top-0 z-30 border-b border-border bg-background/85 backdrop-blur">
          <div className="mx-auto flex h-14 max-w-5xl items-center gap-4 px-4 sm:px-6">
            <Link
              href={routes.roadmaps()}
              className="flex items-center gap-2 font-semibold tracking-tight"
            >
              <span
                aria-hidden="true"
                className="grid size-6 place-items-center rounded-md bg-primary text-[11px] font-bold text-primary-foreground"
              >
                L
              </span>
              <span className="hidden sm:inline">Learning Platform</span>
            </Link>

            <nav aria-label="Primary" className="flex items-center gap-1">
              {NAV.map((item) => {
                const active = pathname === item.href || pathname.startsWith(`${item.href}/`);
                return (
                  <Link
                    key={item.href}
                    href={item.href}
                    aria-current={active ? "page" : undefined}
                    className={cx(
                      "rounded-lg px-3 py-1.5 text-sm font-medium transition-colors",
                      active
                        ? "bg-muted text-foreground"
                        : "text-muted-foreground hover:bg-muted hover:text-foreground",
                    )}
                  >
                    {item.label}
                  </Link>
                );
              })}
            </nav>

            <div className="ml-auto flex items-center gap-3">
              <HeaderAgentPill />
              <div className="hidden items-center gap-2 md:flex">
                <span className="max-w-[18ch] truncate text-xs text-muted-foreground">
                  {learner.email ?? "Signed in"}
                </span>
                <button
                  type="button"
                  onClick={signOut}
                  disabled={isSigningOut}
                  className="rounded-lg px-2 py-1 text-xs text-muted-foreground hover:bg-muted hover:text-foreground disabled:opacity-60"
                >
                  {isSigningOut ? "Signing out…" : "Sign out"}
                </button>
              </div>
            </div>
          </div>
        </header>

        <main
          id="main"
          className={cx(
            "mx-auto w-full flex-1 px-4 py-8 sm:px-6 sm:py-12",
            mainWide ? "max-w-7xl" : "max-w-5xl",
          )}
        >
          {children}
        </main>

        <footer className="border-t border-border">
          <div className="mx-auto max-w-5xl px-4 py-6 text-xs text-muted-foreground sm:px-6">
            Roadmaps, Milestones and Quizzes are authored by your Agent. This site tracks what you
            studied, understood, and got wrong — it never generates material.
          </div>
        </footer>
      </div>
    </SetMainWideContext.Provider>
  );
}

/**
 * Widens the shared `<main>` from `max-w-5xl` to `max-w-7xl` while mounted,
 * then restores it on unmount. Editor Mode's split-pane body editor is the
 * first thing in this app that needs more than the reading width.
 */
export function WideMain() {
  const setWide = useContext(SetMainWideContext);
  useEffect(() => {
    setWide(true);
    return () => setWide(false);
  }, [setWide]);
  return null;
}

/** A quiet, always-visible answer to "is my Agent still attached?". */
function HeaderAgentPill() {
  const { data } = useConnectionStatus();
  if (!data) return null;

  const connected = data.connected;
  return (
    <Link
      href="/connect"
      className={cx(
        "inline-flex items-center gap-2 rounded-full border px-2.5 py-1 text-xs font-medium transition-colors",
        connected
          ? "border-success/30 bg-success-soft text-success"
          : "border-border bg-muted text-muted-foreground hover:text-foreground",
      )}
    >
      <span
        aria-hidden="true"
        className={cx(
          "size-1.5 rounded-full",
          connected ? "animate-livepulse bg-success" : "bg-muted-foreground/60",
        )}
      />
      {connected ? "Agent connected" : "No Agent"}
    </Link>
  );
}

function MockBanner() {
  return (
    <div className="border-b border-warning/30 bg-warning-soft px-4 py-1.5 text-center text-xs text-warning">
      Demo data — <code className="font-mono">NEXT_PUBLIC_API_MODE=mock</code>. Nothing here
      touches a real backend.
    </div>
  );
}
