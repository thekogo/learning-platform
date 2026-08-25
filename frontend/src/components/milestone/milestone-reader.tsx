"use client";

import Link from "next/link";
import { useState } from "react";

import { isApiError, readableError } from "@/lib/api/errors";
import { useMilestone, useSaveMilestoneProgress } from "@/lib/api/hooks";
import type { Confidence, MilestoneStatus, Reference } from "@/lib/api/types";
import { cx, plural } from "@/lib/format";
import { ConfidencePicker } from "@/components/confidence";
import { Markdown } from "@/components/markdown";
import { MilestoneEditor, type MilestoneEditSeed } from "@/components/milestone/milestone-editor";
import { routes } from "@/lib/routes";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorState,
  LinkButton,
  LoadingRegion,
  Skeleton,
  Spinner,
} from "@/components/ui";

export function MilestoneReader({
  roadmapId,
  milestoneId,
}: {
  roadmapId: string;
  milestoneId: string;
}) {
  const { data, isLoading, isError, error, refetch, isFetching } = useMilestone(
    roadmapId,
    milestoneId,
  );
  const [editSeed, setEditSeed] = useState<MilestoneEditSeed | null>(null);

  /**
   * Entering Editor Mode always starts from a fresh read, not whatever is
   * already cached — the Milestone may have changed since this page loaded,
   * and the `revision` seeding `expected_revision` has to be the current one.
   */
  async function startEditing() {
    const result = await refetch();
    const fresh = result.data;
    if (!fresh) return;
    setEditSeed({
      title: fresh.title,
      body: fresh.body,
      references: fresh.references.map((reference) => ({
        url: reference.url,
        title: reference.title,
      })),
      revision: fresh.revision,
    });
  }

  if (isLoading) {
    return (
      <LoadingRegion label="Loading this Milestone">
        <Skeleton className="h-4 w-32" />
        <Skeleton className="mt-4 h-9 w-3/4" />
        <div className="mt-8 space-y-3">
          {[...Array(10)].map((_, index) => (
            <Skeleton key={index} className={cx("h-4", index % 3 === 2 ? "w-2/3" : "w-full")} />
          ))}
        </div>
      </LoadingRegion>
    );
  }

  if (isError) {
    if (isApiError(error) && error.isNotFound) {
      return (
        <EmptyState
          title="That Milestone is not here"
          action={
            <LinkButton href={routes.roadmap(roadmapId)} variant="primary">
              Back to the Roadmap
            </LinkButton>
          }
        >
          Your Agent may have rewritten this Roadmap since you last opened it.
        </EmptyState>
      );
    }
    return (
      <ErrorState
        title="Could not load this Milestone"
        message={readableError(error)}
        onRetry={() => void refetch()}
        retrying={isFetching}
      />
    );
  }

  if (!data) return null;

  return (
    <article>
      <nav aria-label="Breadcrumb" className="mb-6">
        <Link
          href={routes.roadmap(roadmapId)}
          className="text-sm text-muted-foreground transition-colors hover:text-foreground"
        >
          ← {data.roadmap_title}
        </Link>
      </nav>

      <header className="mb-8">
        <div className="mb-2 flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-3">
            <span className="text-xs font-medium tracking-wide text-muted-foreground uppercase">
              Milestone {data.ordinal}
            </span>
            {data.progress.status === "done" ? <Badge tone="success">Done</Badge> : null}
          </div>
          {data.is_owner ? (
            <Button variant="secondary" onClick={() => void startEditing()} disabled={isFetching}>
              Edit
            </Button>
          ) : null}
        </div>
        <h1 className="text-3xl font-semibold tracking-tight text-balance sm:text-4xl">
          {data.title}
        </h1>
      </header>

      {editSeed ? (
        <MilestoneEditor
          roadmapId={roadmapId}
          milestoneId={milestoneId}
          initial={editSeed}
          onCancel={() => setEditSeed(null)}
          onSaved={() => setEditSeed(null)}
        />
      ) : (
        <MilestoneBody
          roadmapId={roadmapId}
          milestoneId={milestoneId}
          body={data.body}
          references={data.references}
          status={data.progress.status}
          confidence={data.progress.confidence}
          hasQuiz={data.has_quiz}
          previousId={data.previous_milestone_id}
          nextId={data.next_milestone_id}
        />
      )}
    </article>
  );
}

function MilestoneBody({
  roadmapId,
  milestoneId,
  body,
  references,
  status,
  confidence,
  hasQuiz,
  previousId,
  nextId,
}: {
  roadmapId: string;
  milestoneId: string;
  body: string;
  references: Reference[];
  status: MilestoneStatus;
  confidence: Confidence | null;
  hasQuiz: boolean;
  previousId: string | null;
  nextId: string | null;
}) {
  return (
    <>
      {body.trim() ? (
        <Markdown>{body}</Markdown>
      ) : (
        <p className="text-sm text-muted-foreground italic">
          This Milestone has no material yet. Ask your Agent to write it.
        </p>
      )}

      <References references={references} />

      <ProgressPanel
        roadmapId={roadmapId}
        milestoneId={milestoneId}
        status={status}
        confidence={confidence}
        hasQuiz={hasQuiz}
      />

      <MilestoneNav roadmapId={roadmapId} previousId={previousId} nextId={nextId} />
    </>
  );
}

/* ------------------------------------------------------------- references */

function hostOf(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return url;
  }
}

function References({ references }: { references: Reference[] }) {
  return (
    <section aria-labelledby="references-heading" className="mt-12 border-t border-border pt-6">
      <h2 id="references-heading" className="text-sm font-semibold tracking-tight">
        References{" "}
        <span className="font-normal text-muted-foreground">
          ({references.length} {plural(references.length, "source")})
        </span>
      </h2>
      <p className="mt-1 text-xs text-muted-foreground">
        Every Milestone has to cite something the platform did not invent.
      </p>

      {references.length === 0 ? (
        <p role="alert" className="mt-3 text-sm text-danger">
          This Milestone cites nothing. That should not be possible — treat its material with
          suspicion.
        </p>
      ) : (
        <ul className="mt-4 space-y-2">
          {references.map((reference) => (
            <li key={reference.id}>
              <a
                href={reference.url}
                target="_blank"
                rel="noopener noreferrer nofollow"
                className="group flex items-baseline gap-3 rounded-lg border border-border bg-card px-4 py-3 transition-colors hover:border-accent/40"
              >
                <span className="min-w-0 flex-1">
                  <span className="block text-sm font-medium group-hover:text-accent">
                    {reference.title || reference.url}
                  </span>
                  <span className="mt-0.5 block truncate text-xs text-muted-foreground">
                    {hostOf(reference.url)}
                  </span>
                </span>
                <span aria-hidden="true" className="text-xs text-muted-foreground">
                  ↗
                </span>
              </a>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/* ---------------------------------------------------------- progress panel */

function ProgressPanel({
  roadmapId,
  milestoneId,
  status,
  confidence,
  hasQuiz,
}: {
  roadmapId: string;
  milestoneId: string;
  status: MilestoneStatus;
  confidence: Confidence | null;
  hasQuiz: boolean;
}) {
  const save = useSaveMilestoneProgress(roadmapId, milestoneId);
  const [justSaved, setJustSaved] = useState(false);

  /*
   * No local mirror of the server's state. While a save is in flight the
   * in-flight values are shown; the rest of the time the server's are. That
   * makes the control optimistic without needing to roll anything back when a
   * save fails, and without an effect that copies props into state.
   */
  const inFlight = save.isPending ? save.variables : null;
  const shownStatus = inFlight?.status ?? status;
  const shownConfidence = inFlight ? inFlight.confidence : confidence;

  function commit(nextStatus: MilestoneStatus, nextConfidence: Confidence | null) {
    setJustSaved(false);
    save.mutate(
      { status: nextStatus, confidence: nextConfidence },
      {
        onSuccess: () => {
          setJustSaved(true);
          setTimeout(() => setJustSaved(false), 2500);
        },
      },
    );
  }

  const done = shownStatus === "done";

  return (
    <Card className="mt-8 p-5 sm:p-6">
      <div className="flex flex-col gap-6 sm:flex-row sm:items-start sm:justify-between">
        <div>
          <h2 className="text-sm font-semibold tracking-tight">Where are you with this?</h2>
          <p className="mt-1 text-xs text-muted-foreground">
            Saved as you go. Your Agent reads this back.
          </p>

          <div className="mt-4 flex flex-wrap gap-2">
            <StatusButton
              active={shownStatus === "in_progress"}
              disabled={save.isPending}
              onClick={() =>
                commit(
                  shownStatus === "in_progress" ? "not_started" : "in_progress",
                  shownConfidence,
                )
              }
            >
              In progress
            </StatusButton>
            <StatusButton
              active={done}
              disabled={save.isPending}
              onClick={() => commit(done ? "not_started" : "done", shownConfidence)}
            >
              {done ? "✓ Done" : "Mark as done"}
            </StatusButton>
          </div>
        </div>

        <div className="shrink-0 text-xs" aria-live="polite">
          {save.isPending ? (
            <span className="inline-flex items-center gap-1.5 text-muted-foreground">
              <Spinner className="size-3" /> Saving…
            </span>
          ) : save.isError ? (
            <span className="text-danger">Not saved — {readableError(save.error)}</span>
          ) : justSaved ? (
            <span className="text-success">Saved</span>
          ) : null}
        </div>
      </div>

      <div className="mt-6 border-t border-border pt-5">
        <ConfidencePicker
          value={shownConfidence}
          disabled={save.isPending}
          onChange={(value) =>
            commit(shownStatus === "not_started" ? "in_progress" : shownStatus, value)
          }
        />
      </div>

      {hasQuiz ? (
        <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-5">
          <div>
            <p className="text-sm font-medium">There is a Quiz for this Milestone</p>
            <p className="mt-0.5 text-xs text-muted-foreground">
              Marked the moment you submit. Retake it as often as you like.
            </p>
          </div>
          <LinkButton
            variant="primary"
            href={routes.quiz(roadmapId, milestoneId)}
          >
            Take the Quiz
          </LinkButton>
        </div>
      ) : null}
    </Card>
  );
}

function StatusButton({
  active,
  children,
  onClick,
  disabled,
}: {
  active: boolean;
  children: React.ReactNode;
  onClick: () => void;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      disabled={disabled}
      className={cx(
        "rounded-lg border px-3.5 py-2 text-sm font-medium transition-colors disabled:opacity-60",
        active
          ? "border-accent bg-accent text-background"
          : "border-input bg-card text-foreground hover:bg-muted",
      )}
    >
      {children}
    </button>
  );
}

/* ---------------------------------------------------------------- prev/next */

function MilestoneNav({
  roadmapId,
  previousId,
  nextId,
}: {
  roadmapId: string;
  previousId: string | null;
  nextId: string | null;
}) {
  if (!previousId && !nextId) return null;

  return (
    <nav
      aria-label="Milestones in this Roadmap"
      className="mt-10 flex items-center justify-between gap-4 border-t border-border pt-6"
    >
      {previousId ? (
        <LinkButton href={routes.milestone(roadmapId, previousId)}>
          ← Previous Milestone
        </LinkButton>
      ) : (
        <span />
      )}
      {nextId ? (
        <LinkButton href={routes.milestone(roadmapId, nextId)}>
          Next Milestone →
        </LinkButton>
      ) : (
        <span />
      )}
    </nav>
  );
}
