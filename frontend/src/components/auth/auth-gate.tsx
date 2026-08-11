"use client";

import { createContext, useContext, useState, type ReactNode } from "react";

import { readableError } from "@/lib/api/errors";
import { useLogout, useSession } from "@/lib/api/hooks";
import type { Learner } from "@/lib/api/types";
import { takeRecoveryGrant } from "@/lib/auth/recovery";
import { AuthScreen } from "./auth-screen";
import { PasswordResetScreen } from "./password-reset-screen";
import { ErrorState, Spinner } from "@/components/ui";

interface AuthContextValue {
  learner: Learner;
  signOut: () => void;
  isSigningOut: boolean;
}

const AuthContext = createContext<AuthContextValue | null>(null);

/** Only callable below the gate, where a Learner is guaranteed. */
export function useAuth(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) throw new Error("useAuth must be used inside <AuthGate>");
  return value;
}

/**
 * `GET /api/auth/session` is the only thing that decides whether someone is
 * signed in. The session itself is an `HttpOnly` `lp_session` cookie that this
 * code cannot see, which is the point — there is no client-side auth state to
 * drift out of step with the server.
 *
 * One thing outranks it. A Supabase recovery link lands on the site root with
 * its credentials in the URL fragment, and the fragment must be off the address
 * bar before anything else happens — so it is read here, in the first render of
 * the outermost gate, ahead of the session query, ahead of the root page's
 * redirect to `/roadmaps`, and ahead of any screen that could mount. The token
 * then lives in this component's state and nowhere else. See
 * `lib/auth/recovery.ts`.
 */
export function AuthGate({ children }: { children: ReactNode }) {
  const [recovery, setRecovery] = useState(takeRecoveryGrant);
  const [afterRecovery, setAfterRecovery] = useState<string | null>(null);
  const session = useSession();
  const logout = useLogout();

  // Deliberately before the loading and error branches. Whether the Learner
  // already has a session has no bearing on a link they just opened, and making
  // them watch "Checking your session…" first would be pure theatre.
  if (recovery) {
    return (
      <PasswordResetScreen
        accessToken={recovery.accessToken}
        onDone={(notice) => {
          setAfterRecovery(notice ?? null);
          setRecovery(null);
        }}
      />
    );
  }

  if (session.isPending) {
    return (
      <div
        role="status"
        aria-live="polite"
        className="flex min-h-screen items-center justify-center gap-3 text-sm text-muted-foreground"
      >
        <Spinner />
        Checking your session…
      </div>
    );
  }

  if (session.isError) {
    return (
      <div className="mx-auto max-w-md px-4 py-24">
        <ErrorState
          title="Could not reach the platform"
          message={readableError(session.error)}
          onRetry={() => void session.refetch()}
          retrying={session.isFetching}
        />
      </div>
    );
  }

  if (!session.data) return <AuthScreen notice={afterRecovery} />;

  return (
    <AuthContext.Provider
      value={{
        learner: session.data,
        signOut: () => logout.mutate(),
        isSigningOut: logout.isPending,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}
