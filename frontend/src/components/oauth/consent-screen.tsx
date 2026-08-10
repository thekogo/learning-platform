"use client";

import { useEffect } from "react";

import { isApiError, readableError } from "@/lib/api/errors";
import { useAuthorizationDecision, useAuthorizationRequest } from "@/lib/api/hooks";
import type { AuthorizationDecision } from "@/lib/api/types";
import { routes } from "@/lib/routes";
import { DemoAuthorizations } from "./demo-authorizations";
import {
  Button,
  Card,
  EmptyState,
  ErrorState,
  LinkButton,
  LoadingRegion,
  PageHeader,
  Skeleton,
  Spinner,
} from "@/components/ui";

/**
 * What the identity provider actually mints is 32 characters of lowercase
 * base32 — not a UUID, which is what this first checked for and which would
 * have turned every genuine consent link into "the address is incomplete".
 *
 * So the test is only that it could be an opaque id at all: URL-safe
 * characters, nothing that could be a path or a query of its own. Deciding
 * whether it is a real authorization is the provider's job, and it answers 404
 * when it is not.
 */
const OPAQUE_ID_PATTERN = /^[A-Za-z0-9._~-]{1,128}$/;

/**
 * The consent screen — the one place a Learner decides whether an Agent may act
 * as them.
 *
 * Supabase's OAuth server validates the Agent's request and then redirects the
 * browser here with an `authorization_id`; it has no consent UI of its own.
 * Its documentation builds this page with `supabase-js`, which would put a
 * Supabase session in the browser. We do not (ADR-0004): the two endpoints
 * underneath are ordinary session routes on the Go API, and the sign-in gate
 * around this page is the same one the rest of the app uses, so signing in here
 * leaves the Learner on this URL with the `authorization_id` intact.
 *
 * Both answers end by leaving the app for the Agent's `redirect_uri`. That is a
 * real navigation to another origin, so it is `window.location.assign` and
 * never the Next.js router, which would look for the address inside this app.
 */
export function ConsentScreen({ authorizationId }: { authorizationId: string | null }) {
  const usable = authorizationId != null && OPAQUE_ID_PATTERN.test(authorizationId);

  const request = useAuthorizationRequest(usable ? authorizationId : "");
  const decision = useAuthorizationDecision();

  const authorization = request.data;

  // Already consented to this client: there is nothing to ask, so the browser
  // goes straight back without the Learner being made to answer twice.
  const skipTo = authorization?.already_approved ? (authorization.redirect_url ?? null) : null;
  // Answered just now — approve and deny alike.
  const answeredTo = decision.data?.redirect_url ?? null;
  const leavingFor = skipTo ?? answeredTo;

  useEffect(() => {
    if (leavingFor) window.location.assign(leavingFor);
  }, [leavingFor]);

  /* ------------------------------------------------- nothing to decide on */

  if (!usable) {
    return (
      <>
        <EmptyState
          title="There is no request to approve here"
          action={
            <LinkButton href={routes.connect()} variant="primary">
              Connect your Agent
            </LinkButton>
          }
        >
          <p>
            {authorizationId
              ? "The authorization_id in this address is not a valid id, so no Agent is asking for anything."
              : "This address carries no authorization_id, so no Agent is asking for anything."}
          </p>
          <p className="mt-2">
            This page opens on its own when an Agent asks to connect. Start from your Agent rather
            than from here.
          </p>
        </EmptyState>
        <DemoAuthorizations />
      </>
    );
  }

  /* ------------------------------------------------------------- loading */

  if (request.isPending) {
    return (
      <LoadingRegion label="Loading what your Agent is asking for">
        <Skeleton className="h-8 w-2/3" />
        <Skeleton className="mt-3 h-4 w-1/2" />
        <Card className="mt-8 p-6">
          <Skeleton className="h-4 w-32" />
          <Skeleton className="mt-3 h-5 w-48" />
          <Skeleton className="mt-6 h-4 w-40" />
          <Skeleton className="mt-3 h-9 w-full" />
          <Skeleton className="mt-6 h-4 w-36" />
          <Skeleton className="mt-3 h-16 w-full" />
        </Card>
      </LoadingRegion>
    );
  }

  /* ------------------------------------------------------ cannot be shown */

  if (request.isError) {
    // Expired, already answered, or simply not ours — one case on the wire, and
    // in practice it is a Learner who took too long or reloaded an old tab.
    if (isApiError(request.error) && request.error.isNotFound) {
      return (
        <>
          <EmptyState
            title="This request is no longer valid"
            action={
              <LinkButton href={routes.connect()} variant="primary">
                Connect your Agent
              </LinkButton>
            }
          >
            <p>
              The request has expired or has already been answered — usually because some time
              passed before deciding, or because this tab has been open a while.
            </p>
            <p className="mt-2">
              Nothing was granted. Ask your Agent to connect again and a fresh request will open
              here.
            </p>
          </EmptyState>
          <DemoAuthorizations />
        </>
      );
    }

    return (
      <ErrorState
        title="Could not load this request"
        message={`${readableError(request.error)} Nothing has been granted.`}
        onRetry={() => void request.refetch()}
        retrying={request.isFetching}
      />
    );
  }

  if (!authorization) return null;

  const clientName = authorization.client_name.trim() || "This Agent";

  /* ---------------------------------------------------------- on the way out */

  if (authorization.already_approved) {
    if (!skipTo) return <Stranded clientName={clientName} />;
    return (
      <Returning
        headline={`You have already approved ${clientName}`}
        detail="There is nothing to ask, so you are being sent back to it now."
      />
    );
  }

  if (decision.isSuccess) {
    if (!answeredTo) return <Stranded clientName={clientName} />;
    return decision.variables.decision === "approve" ? (
      <Returning
        headline={`Approved. Sending you back to ${clientName}`}
        detail="It can author Roadmaps into this account and read your progress from now on."
      />
    ) : (
      <Returning
        headline={`Denied. Sending you back to ${clientName}`}
        detail="Nothing was granted. Your Agent is being told you said no."
      />
    );
  }

  /* ------------------------------------------------------------- the ask */

  const deciding = decision.isPending ? decision.variables.decision : null;
  const scopes = authorization.scopes;
  const requestId = authorization.authorization_id;

  function answer(value: AuthorizationDecision) {
    decision.mutate({ authorization_id: requestId, decision: value });
  }

  return (
    <>
      <PageHeader
        eyebrow="Agent authorization"
        title={`Allow ${clientName} to act as you?`}
        description="An Agent has asked for access to this account. Nothing is granted until you approve it here."
      />

      <Card className="p-6 sm:p-7">
        <dl className="space-y-6">
          <div>
            <dt className="text-xs font-medium tracking-wide text-muted-foreground uppercase">
              What is asking
            </dt>
            <dd className="mt-1 text-base font-medium">{clientName}</dd>
          </div>

          <div>
            <dt className="text-xs font-medium tracking-wide text-muted-foreground uppercase">
              Where it will send you back to
            </dt>
            <dd className="mt-1.5 rounded-lg border border-border bg-muted px-3 py-2 font-mono text-xs break-all">
              {authorization.redirect_uri}
            </dd>
            <dd className="mt-1.5 text-xs text-muted-foreground">
              Either answer sends your browser to this address. If you do not recognise it, deny.
            </dd>
          </div>

          <div>
            <dt className="text-xs font-medium tracking-wide text-muted-foreground uppercase">
              What it asked for
            </dt>
            <dd className="mt-1.5">
              {scopes.length === 0 ? (
                <p className="text-sm leading-relaxed text-muted-foreground">
                  No specific permissions were requested. That does not narrow what {clientName} can
                  do — read what approving means below.
                </p>
              ) : (
                <ul className="flex flex-wrap gap-2">
                  {scopes.map((scope) => (
                    <li
                      key={scope}
                      className="rounded-lg border border-border bg-muted px-2.5 py-1 font-mono text-xs"
                    >
                      {scope}
                    </li>
                  ))}
                </ul>
              )}
            </dd>
          </div>
        </dl>

        <section aria-labelledby="means-heading" className="mt-6 border-t border-border pt-5">
          <h2 id="means-heading" className="text-sm font-semibold">
            What approving means
          </h2>
          <ul className="mt-2 space-y-1.5 text-sm leading-relaxed text-muted-foreground">
            <li>{clientName} can read and write your Roadmaps, Milestones and Quizzes.</li>
            <li>
              It can see your progress: every Attempt, every score and every Confidence rating you
              record.
            </li>
            <li>It acts as you. This platform cannot tell its writes apart from your own.</li>
            <li>It is given a token for this platform only, never your password.</li>
          </ul>
        </section>

        {decision.isError ? (
          <p
            role="alert"
            className="mt-5 rounded-lg border border-danger/30 bg-danger-soft px-3 py-2 text-sm text-danger"
          >
            Your answer did not reach the platform: {readableError(decision.error)} Nothing was
            granted — try again.
          </p>
        ) : null}

        <div className="mt-6 flex flex-col gap-3 border-t border-border pt-5 sm:flex-row sm:items-center">
          <Button
            variant="primary"
            disabled={decision.isPending}
            onClick={() => answer("approve")}
          >
            {deciding === "approve" ? <Spinner /> : null}
            Approve
          </Button>
          <Button disabled={decision.isPending} onClick={() => answer("deny")}>
            {deciding === "deny" ? <Spinner /> : null}
            Deny
          </Button>
          <p className="text-xs leading-relaxed text-muted-foreground sm:ml-2">
            Denying is a normal answer. {clientName} is told you said no, and nothing about this
            account changes.
          </p>
        </div>
      </Card>
    </>
  );
}

/* ---------------------------------------------------------------- leaving */

/**
 * The last thing shown before the browser leaves for the Agent. It is a live
 * region because the navigation is what happens next and nothing else on the
 * page will announce it.
 */
function Returning({ headline, detail }: { headline: string; detail: string }) {
  return (
    <Card className="p-6 sm:p-7">
      <div role="status" aria-live="polite" className="flex items-start gap-3">
        <Spinner className="mt-1 shrink-0" />
        <div>
          <h1 className="text-base font-semibold tracking-tight">{headline}</h1>
          <p className="mt-1 text-sm leading-relaxed text-muted-foreground">{detail}</p>
        </div>
      </div>
    </Card>
  );
}

/**
 * Answered, but with nowhere to send the browser. The contract says
 * `redirect_url` is there whenever a decision has been recorded, so this is a
 * backend fault rather than anything the Learner did — say so, and do not
 * pretend the connection succeeded.
 */
function Stranded({ clientName }: { clientName: string }) {
  return (
    <ErrorState
      title={`Could not send you back to ${clientName}`}
      message="Your answer was recorded, but the platform did not say where to return you to. Ask your Agent to connect again."
    />
  );
}
