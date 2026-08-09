"use client";

import { createContext, useContext, type ReactNode } from "react";

import { readableError } from "@/lib/api/errors";
import { useLogout, useSession } from "@/lib/api/hooks";
import type { Learner } from "@/lib/api/types";
import { AuthScreen } from "./auth-screen";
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
 */
export function AuthGate({ children }: { children: ReactNode }) {
  const session = useSession();
  const logout = useLogout();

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

  if (!session.data) return <AuthScreen />;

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
