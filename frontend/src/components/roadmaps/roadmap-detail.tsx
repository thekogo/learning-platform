"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";

import { isApiError, readableError } from "@/lib/api/errors";
import { useDeleteRoadmap, useResetEnrollment, useRoadmap } from "@/lib/api/hooks";
import type { MilestoneListItem } from "@/lib/api/types";
import { STATUS_LABEL, cx, plural, relativeTime } from "@/lib/format";
import { ConfidenceDots } from "@/components/confidence";
import { ShareRoadmap } from "@/components/roadmaps/share-roadmap";
import { routes } from "@/lib/routes";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorState,
  LinkButton,
  LoadingRegion,
  PageHeader,
  ProgressBar,
  Skeleton,
  Spinner,
} from "@/components/ui";

export function RoadmapDetail({ roadmapId }: { roadmapId: string }) {
  const { data, isLoading, isError, error, refetch, isFetching } = useRoadmap(roadmapId);

  if (isLoading) {
    return (
      <LoadingRegion label="Loading this Roadmap">
        <Skeleton className="h-8 w-2/3" />
        <Skeleton className="mt-3 h-4 w-1/2" />
        <div className="mt-8 space-y-3">
          {[0, 1, 2, 3].map((index) => (
            <Card key={index} className="p-5">
              <Skeleton className="h-5 w-1/2" />
              <Skeleton className="mt-3 h-3 w-1/3" />
            </Card>
          ))}
        </div>
      </LoadingRegion>
    );
  }

  if (isError) {
    if (isApiError(error) && error.isNotFound) {
      return (
        <EmptyState
          title="That Roadmap is not here"
          action={
            <LinkButton href={routes.roadmaps()} variant="primary">
              Back to your Roadmaps
            </LinkButton>
          }
        >
          It may have been deleted by its owner, or the link may be wrong.
        </EmptyState>
      );
    }
    return (
      <ErrorState
        title="Could not load this Roadmap"
        message={readableError(error)}
        onRetry={() => void refetch()}
        retrying={isFetching}
      />
    );
  }

  if (!data) return null;

  const total = data.milestones.length;
  const done = data.milestones.filter((milestone) => milestone.progress.status === "done").length;

  return (
    <>
      <nav aria-label="Breadcrumb" className="mb-5">
        <Link
          href={routes.roadmaps()}
          className="text-sm text-muted-foreground transition-colors hover:text-foreground"
        >
          ← All Roadmaps
        </Link>
      </nav>

      <PageHeader title={data.title} description={data.goal || undefined} />
      {data.forked_from_roadmap_id ? (
        <p className="-mt-6 mb-6 text-xs text-muted-foreground">
          Forked from a Roadmap someone else shared.
        </p>
      ) : null}

      <Card className="mb-8 p-5">
        <div className="mb-2 flex flex-wrap items-baseline justify-between gap-2 text-sm">
          <span className="font-medium">
            {done} of {total} {plural(total, "Milestone")} done
          </span>
          <span className="text-xs text-muted-foreground">
            Updated {relativeTime(data.updated_at)}
          </span>
        </div>
        <ProgressBar value={done} max={total} label={`Progress through ${data.title}`} />

        <p className="mt-4 text-xs leading-relaxed text-muted-foreground">
          The order below is a suggestion from your Agent, not a gate. Nothing is locked — open any
          Milestone whenever you want.
        </p>
      </Card>

      {total === 0 ? (
        <EmptyState title="This Roadmap has no Milestones yet">
          Your Agent created the Roadmap but has not authored its Milestones. Ask it to fill this
          one in.
        </EmptyState>
      ) : (
        <ol className="space-y-3">
          {data.milestones.map((milestone) => (
            <MilestoneRow key={milestone.id} roadmapId={data.id} milestone={milestone} />
          ))}
        </ol>
      )}

      <section aria-labelledby="manage-heading" className="mt-12 border-t border-border pt-6">
        <h2 id="manage-heading" className="text-sm font-semibold">
          Manage this Roadmap
        </h2>

        <ShareRoadmap roadmapId={data.id} title={data.title} />
        <ResetEnrollment roadmapId={data.id} hasProgress={done > 0} />
        <DeleteRoadmap roadmapId={data.id} title={data.title} />
      </section>
    </>
  );
}

/* -------------------------------------------------------------------- row */

export function MilestoneRow({
  roadmapId,
  milestone,
}: {
  roadmapId: string;
  milestone: MilestoneListItem;
}) {
  const status = milestone.progress.status;

  return (
    <Card as="li" className="transition-colors hover:border-accent/40">
      <Link
        href={routes.milestone(roadmapId, milestone.id)}
        className="flex items-start gap-4 p-5"
      >
        <span
          aria-hidden="true"
          className={cx(
            "mt-0.5 grid size-7 shrink-0 place-items-center rounded-full border text-xs font-semibold",
            status === "done"
              ? "border-success/40 bg-success-soft text-success"
              : status === "in_progress"
                ? "border-accent/40 bg-muted text-accent"
                : "border-border bg-muted text-muted-foreground",
          )}
        >
          {status === "done" ? "✓" : milestone.ordinal}
        </span>

        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <h2 className="font-medium tracking-tight text-balance">
              <span className="sr-only">Milestone {milestone.ordinal}: </span>
              {milestone.title}
            </h2>
            <Badge
              tone={status === "done" ? "success" : status === "in_progress" ? "accent" : "neutral"}
            >
              {STATUS_LABEL[status]}
            </Badge>
          </div>

          <div className="mt-2.5 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs text-muted-foreground">
            <span>
              {milestone.reference_count} {plural(milestone.reference_count, "Reference")}
            </span>

            {milestone.has_quiz ? (
              <span className="inline-flex items-center gap-1.5">
                Quiz
                {milestone.quiz && milestone.quiz.attempt_count > 0 ? (
                  <span className="text-foreground">
                    · best {milestone.quiz.best_score}/{milestone.quiz.question_count} in{" "}
                    {milestone.quiz.attempt_count}{" "}
                    {plural(milestone.quiz.attempt_count, "Attempt")}
                  </span>
                ) : (
                  <span>· not attempted</span>
                )}
              </span>
            ) : (
              <span>No Quiz</span>
            )}

            {milestone.progress.confidence != null ? (
              <span className="inline-flex items-center gap-1.5">
                Confidence
                <ConfidenceDots value={milestone.progress.confidence} />
              </span>
            ) : null}
          </div>
        </div>
      </Link>
    </Card>
  );
}

/* ------------------------------------------------------------------ reset */

function ResetEnrollment({ roadmapId, hasProgress }: { roadmapId: string; hasProgress: boolean }) {
  const [confirming, setConfirming] = useState(false);
  const reset = useResetEnrollment(roadmapId);

  if (!hasProgress) return null;

  return (
    <div className="mt-5">
      <h3 className="text-sm font-medium">Start this Roadmap again</h3>
      <p className="mt-1 max-w-prose text-sm text-muted-foreground">
        Clears completion and Confidence for every Milestone here. Your Quiz Attempts are kept —
        they are never erased.
      </p>

      {reset.isError ? (
        <p role="alert" className="mt-3 text-sm text-danger">
          {readableError(reset.error)}
        </p>
      ) : null}

      <div className="mt-3 flex flex-wrap items-center gap-3">
        {confirming ? (
          <>
            <span className="text-sm">Reset progress on this Roadmap?</span>
            <Button
              variant="danger"
              disabled={reset.isPending}
              onClick={() => {
                reset.mutate(undefined, { onSettled: () => setConfirming(false) });
              }}
            >
              {reset.isPending ? <Spinner /> : null}
              Yes, reset it
            </Button>
            <Button variant="ghost" onClick={() => setConfirming(false)} disabled={reset.isPending}>
              Cancel
            </Button>
          </>
        ) : (
          <Button variant="danger" onClick={() => setConfirming(true)}>
            Reset my progress
          </Button>
        )}
      </div>
    </div>
  );
}

/* ----------------------------------------------------------------- delete */

/**
 * Deleting a Roadmap you own is account management, not content editing — the
 * web app still never writes material. It is a soft delete, so the wording says
 * "hide" and is explicit that Attempts are not erased.
 */
function DeleteRoadmap({ roadmapId, title }: { roadmapId: string; title: string }) {
  const router = useRouter();
  const [confirming, setConfirming] = useState(false);
  const remove = useDeleteRoadmap(roadmapId);
  const confirmRef = useRef<HTMLButtonElement | null>(null);

  // Move focus onto the destructive button as it appears, so a keyboard user is
  // not left hunting for the control that just replaced the one they pressed.
  useEffect(() => {
    if (confirming) confirmRef.current?.focus();
  }, [confirming]);

  return (
    <div className="mt-8 rounded-xl border border-danger/30 p-5">
      <h3 className="text-sm font-medium text-danger">Delete this Roadmap</h3>
      <p className="mt-1 max-w-prose text-sm text-muted-foreground">
        Hides <span className="font-medium text-foreground">{title}</span> and its Milestones from
        your account. Nothing is erased: your Quiz Attempts are kept, and your Agent can author a
        new Roadmap whenever you ask it to.
      </p>

      {remove.isError ? (
        <p role="alert" className="mt-3 text-sm text-danger">
          {readableError(remove.error)}
        </p>
      ) : null}

      <div className="mt-4 flex flex-wrap items-center gap-3">
        {confirming ? (
          <>
            <span className="text-sm">Delete this Roadmap?</span>
            <Button
              ref={confirmRef}
              variant="danger"
              disabled={remove.isPending}
              onClick={() => {
                remove.mutate(undefined, {
                  onSuccess: () => router.push(routes.roadmaps()),
                  onError: () => setConfirming(false),
                });
              }}
            >
              {remove.isPending ? <Spinner /> : null}
              Yes, delete it
            </Button>
            <Button variant="ghost" onClick={() => setConfirming(false)} disabled={remove.isPending}>
              Cancel
            </Button>
          </>
        ) : (
          <Button variant="danger" onClick={() => setConfirming(true)}>
            Delete this Roadmap
          </Button>
        )}
      </div>
    </div>
  );
}
