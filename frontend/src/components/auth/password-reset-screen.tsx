"use client";

import { useId, useRef, useState } from "react";

import { isApiError, readableError } from "@/lib/api/errors";
import { useResetPassword } from "@/lib/api/hooks";
import { Button, Card, Spinner } from "@/components/ui";

const MIN_PASSWORD_LENGTH = 8;

/**
 * Whether the failure means the link is spent rather than the password bad.
 *
 * The two need telling apart because they need different screens: a rejected
 * password leaves the form worth filling in again, a rejected link does not.
 * Supabase's recovery tokens last an hour, are single use, and are superseded
 * the moment a newer recovery email is sent, so this is a routine outcome — the
 * Learner who opens the email the next morning, or the one who was sent two.
 *
 * The status is the whole test, deliberately. The backend answers a spent link
 * with 401 `unauthenticated` and both of its other refusals — no token, and a
 * password under eight characters — with 400 `bad_request`. Those are the
 * repo's stable `apierr` codes and there is no per-reason code underneath them,
 * so there is nothing finer to match on and switching on code strings would
 * only be inventing a vocabulary the API does not speak.
 *
 * A 401 on this call can only be about the token. No session is involved — the
 * Learner is signed out, that is why they are here — and the password is being
 * set, not checked. 403 and 410 are the same statement in different words and
 * are read the same way if a proxy ever produces one.
 */
function isSpentLink(error: unknown): boolean {
  if (!isApiError(error)) return false;
  return error.status === 401 || error.status === 403 || error.status === 410;
}

/**
 * Setting a new password from a recovery email.
 *
 * This is not a screen anyone can navigate to. It appears because `<AuthGate>`
 * found a Supabase recovery token in the URL fragment on this page load, and it
 * appears in place of the sign-in form — the Learner arrived here to do one
 * thing and the account they are doing it to is already decided by the token.
 *
 * `accessToken` lives in a `<AuthGate>` `useState` and is passed down as a
 * prop. It is written nowhere else: the address bar was cleaned before this
 * component rendered, and no storage, cookie or query string ever sees it.
 *
 * Phase 1 has no "email me a new link" button, because the platform owner sends
 * the recovery email by hand from the Supabase Dashboard. That makes an expired
 * link a genuine dead end unless this screen says who to ask, so it does.
 */
export function PasswordResetScreen({
  accessToken,
  onDone,
}: {
  accessToken: string;
  /**
   * Let the token go and hand the page back to the gate. Called on success —
   * where the session is already seeded, so the gate opens the app — and when
   * the Learner walks away from a reset they did not want or cannot finish.
   *
   * The optional `notice` is for the one success that still ends on the sign-in
   * form: the password changed but no session was opened, which needs saying on
   * the screen the Learner lands on rather than on the one they are leaving.
   */
  onDone: (notice?: string) => void;
}) {
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [refusal, setRefusal] = useState<string | null>(null);

  const passwordId = useId();
  const confirmationId = useId();
  const errorRef = useRef<HTMLParagraphElement | null>(null);

  const change = useResetPassword();

  const pending = change.isPending;
  // A local refusal never reached the server, so it cannot coexist with a
  // server failure: submitting clears one before it can produce the other.
  const problem = refusal ?? (change.error ? readableError(change.error) : null);

  function complain(message: string) {
    setRefusal(message);
    requestAnimationFrame(() => errorRef.current?.focus());
  }

  function onSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    change.reset();
    setRefusal(null);

    // Checked here as well as on the server. The server's answer is the one
    // that counts; this one just saves a round trip and a wiped form.
    if (password.length < MIN_PASSWORD_LENGTH) {
      complain(`Choose a password of at least ${MIN_PASSWORD_LENGTH} characters.`);
      return;
    }
    if (password !== confirmation) {
      complain("Those two passwords do not match.");
      return;
    }

    change.mutate(
      { access_token: accessToken, password },
      {
        // Dropping the token is the last step either way: the gate re-renders,
        // and nothing is left holding a credential.
        //
        // Normally the response set `lp_session`, the session query is already
        // seeded, and the gate opens the app. When it could not — the password
        // changed but the provider would not sign them in, and every session
        // they had was revoked — the reset still succeeded, so it is not
        // reported as a failure. They are sent to the sign-in form with the
        // password they have just chosen, and told that is what happened.
        onSuccess: (result) =>
          onDone(
            result?.signed_in
              ? undefined
              : "Password changed. Sign in with your new password to continue.",
          ),
        onError: () => requestAnimationFrame(() => errorRef.current?.focus()),
      },
    );
  }

  /* ------------------------------------------------------- link is spent */

  if (change.isError && isSpentLink(change.error)) {
    return (
      <Frame>
        <Card className="p-6 sm:p-7">
          <div role="alert">
            <h2 className="text-lg font-semibold tracking-tight">This reset link no longer works</h2>
            <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
              Reset links last about an hour and can only be used once, and sending a new one
              retires the old. Your password has not been changed.
            </p>
            <p className="mt-3 text-sm leading-relaxed text-muted-foreground">
              There is no way to request another from here yet. Ask the platform owner to send you
              a new password reset email, then open the newest one.
            </p>
          </div>
          <Button variant="primary" onClick={() => onDone()} className="mt-6 w-full">
            Back to sign in
          </Button>
        </Card>
      </Frame>
    );
  }

  /* ------------------------------------------------------------ the form */

  return (
    <Frame>
      <Card className="p-6 sm:p-7">
        <h2 className="text-lg font-semibold tracking-tight">Set a new password</h2>
        <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
          You opened a password reset link. Choose a new password and you will be signed in
          straight away — there is nothing else to fill in.
        </p>

        <form onSubmit={onSubmit} className="mt-6 space-y-4">
          <div>
            <label htmlFor={passwordId} className="block text-sm font-medium">
              New password
            </label>
            <input
              id={passwordId}
              name="password"
              type="password"
              required
              minLength={MIN_PASSWORD_LENGTH}
              autoComplete="new-password"
              value={password}
              disabled={pending}
              onChange={(event) => setPassword(event.target.value)}
              aria-describedby={`${passwordId}-hint`}
              className="mt-1.5 w-full rounded-lg border border-input bg-background px-3 py-2 text-sm disabled:opacity-60"
            />
            <p id={`${passwordId}-hint`} className="mt-1.5 text-xs text-muted-foreground">
              At least {MIN_PASSWORD_LENGTH} characters.
            </p>
          </div>

          <div>
            <label htmlFor={confirmationId} className="block text-sm font-medium">
              Confirm new password
            </label>
            <input
              id={confirmationId}
              name="password_confirmation"
              type="password"
              required
              autoComplete="new-password"
              value={confirmation}
              disabled={pending}
              onChange={(event) => setConfirmation(event.target.value)}
              className="mt-1.5 w-full rounded-lg border border-input bg-background px-3 py-2 text-sm disabled:opacity-60"
            />
          </div>

          {problem ? (
            <p
              ref={errorRef}
              tabIndex={-1}
              role="alert"
              className="rounded-lg border border-danger/30 bg-danger-soft px-3 py-2 text-sm text-danger outline-none"
            >
              {problem}
            </p>
          ) : null}

          <Button type="submit" variant="primary" disabled={pending} className="w-full">
            {pending ? <Spinner /> : null}
            Set password and sign in
          </Button>
        </form>

        <p className="mt-5 text-xs leading-relaxed text-muted-foreground">
          Did not ask for this? Nothing has changed yet.{" "}
          <button
            type="button"
            onClick={() => onDone()}
            className="underline underline-offset-2 hover:text-foreground"
          >
            Go to sign in instead
          </button>
          .
        </p>
      </Card>
    </Frame>
  );
}

/** The same centred column the sign-in screen uses, so the swap is not a jolt. */
function Frame({ children }: { children: React.ReactNode }) {
  return (
    <main className="flex min-h-screen flex-col items-center justify-center px-4 py-16">
      <div className="w-full max-w-md">
        <div className="mb-8 text-center">
          <h1 className="text-2xl font-semibold tracking-tight">Learning Platform</h1>
        </div>
        {children}
      </div>
    </main>
  );
}
