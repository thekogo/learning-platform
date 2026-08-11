"use client";

import { useId, useRef, useState } from "react";

import { readableError } from "@/lib/api/errors";
import { useLogin, useSignup } from "@/lib/api/hooks";
import { IS_MOCK } from "@/lib/env";
import { cx } from "@/lib/format";
import { Button, Card, Spinner } from "@/components/ui";

type Mode = "login" | "signup";

const MIN_PASSWORD_LENGTH = 8;

/**
 * Email and password against the Go API. Phase 1 has no email verification and
 * no social sign-in, so neither is offered here — an inert link is worse than
 * an absent one.
 *
 * There is a password reset now, but still no "forgot your password?" link, for
 * the same reason: nothing here could send the email. The platform owner sends
 * it from the Supabase Dashboard, and its link lands on the site root carrying a
 * recovery token in the fragment, where `<AuthGate>` picks it up and shows
 * `<PasswordResetScreen>` in place of this form. See `lib/auth/recovery.ts`.
 */
export function AuthScreen({
  notice: arrivedWith,
}: {
  /**
   * Something the Learner needs told on this screen that happened on the last
   * one — today, only a password reset that changed the password without being
   * able to open a session.
   */
  notice?: string | null;
} = {}) {
  const [mode, setMode] = useState<Mode>("login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [notice, setNotice] = useState<string | null>(arrivedWith ?? null);

  const emailId = useId();
  const passwordId = useId();
  const errorRef = useRef<HTMLParagraphElement | null>(null);

  const login = useLogin();
  const signup = useSignup();

  const pending = login.isPending || signup.isPending;
  const failure = login.error ?? signup.error;

  function switchTo(next: Mode) {
    setMode(next);
    setNotice(null);
    login.reset();
    signup.reset();
  }

  function onSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setNotice(null);

    if (mode === "login") {
      login.mutate(
        { email, password },
        { onError: () => requestAnimationFrame(() => errorRef.current?.focus()) },
      );
      return;
    }

    signup.mutate(
      { email, password },
      {
        onSuccess: (result) => {
          // When signup establishes a session the gate takes over and this
          // screen unmounts. When it does not, say so and move to the login tab
          // rather than leaving them looking at a form that appeared to work.
          if (result.signed_in) return;
          setMode("login");
          setPassword("");
          setNotice("Account created. Sign in to continue.");
        },
        onError: () => requestAnimationFrame(() => errorRef.current?.focus()),
      },
    );
  }

  return (
    <main className="flex min-h-screen flex-col items-center justify-center px-4 py-16">
      <div className="w-full max-w-md">
        <div className="mb-8 text-center">
          <h1 className="text-2xl font-semibold tracking-tight">Learning Platform</h1>
          <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
            A store and tracker for self-directed learning. Your Agent authors the material; this
            is where your progress lives.
          </p>
        </div>

        <Card className="p-6 sm:p-7">
          <div
            role="tablist"
            aria-label="Sign in or create an account"
            className="mb-6 grid grid-cols-2 gap-1 rounded-lg bg-muted p-1"
          >
            {(["login", "signup"] as const).map((value) => (
              <button
                key={value}
                role="tab"
                type="button"
                aria-selected={mode === value}
                onClick={() => switchTo(value)}
                className={cx(
                  "rounded-md px-3 py-1.5 text-sm font-medium transition-colors",
                  mode === value
                    ? "bg-card text-foreground shadow-[0_1px_2px_rgb(0_0_0/0.06)]"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                {value === "login" ? "Sign in" : "Create account"}
              </button>
            ))}
          </div>

          {notice ? (
            <p
              role="status"
              className="mb-4 rounded-lg border border-success/30 bg-success-soft px-3 py-2 text-sm text-success"
            >
              {notice}
            </p>
          ) : null}

          <form onSubmit={onSubmit} className="space-y-4">
            <div>
              <label htmlFor={emailId} className="block text-sm font-medium">
                Email address
              </label>
              <input
                id={emailId}
                name="email"
                type="email"
                required
                autoComplete="email"
                value={email}
                disabled={pending}
                onChange={(event) => setEmail(event.target.value)}
                className="mt-1.5 w-full rounded-lg border border-input bg-background px-3 py-2 text-sm disabled:opacity-60"
                placeholder="you@example.com"
              />
            </div>

            <div>
              <label htmlFor={passwordId} className="block text-sm font-medium">
                Password
              </label>
              <input
                id={passwordId}
                name="password"
                type="password"
                required
                minLength={mode === "signup" ? MIN_PASSWORD_LENGTH : undefined}
                autoComplete={mode === "signup" ? "new-password" : "current-password"}
                value={password}
                disabled={pending}
                onChange={(event) => setPassword(event.target.value)}
                aria-describedby={mode === "signup" ? `${passwordId}-hint` : undefined}
                className="mt-1.5 w-full rounded-lg border border-input bg-background px-3 py-2 text-sm disabled:opacity-60"
              />
              {mode === "signup" ? (
                <p id={`${passwordId}-hint`} className="mt-1.5 text-xs text-muted-foreground">
                  At least {MIN_PASSWORD_LENGTH} characters.
                </p>
              ) : null}
            </div>

            {failure ? (
              <p
                ref={errorRef}
                tabIndex={-1}
                role="alert"
                className="rounded-lg border border-danger/30 bg-danger-soft px-3 py-2 text-sm text-danger outline-none"
              >
                {readableError(failure)}
              </p>
            ) : null}

            <Button type="submit" variant="primary" disabled={pending} className="w-full">
              {pending ? <Spinner /> : null}
              {mode === "login" ? "Sign in" : "Create account"}
            </Button>
          </form>

          {IS_MOCK ? (
            <p className="mt-5 rounded-lg border border-dashed border-warning/50 bg-warning-soft/60 px-3 py-2 text-xs leading-relaxed text-foreground/75">
              <span className="font-medium text-warning">Demo mode.</span> There is no backend yet.
              Any email and password of {MIN_PASSWORD_LENGTH} characters or more will sign you in,
              and the account starts empty — exactly as a real new one does.
            </p>
          ) : null}
        </Card>
      </div>
    </main>
  );
}
