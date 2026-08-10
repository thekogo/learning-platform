"use client";

import { useState } from "react";

import { readableError } from "@/lib/api/errors";
import { useAttempt, useAttempts } from "@/lib/api/hooks";
import type { AttemptHistoryItem } from "@/lib/api/types";
import { cx, formatDateTime, percent, plural, relativeTime } from "@/lib/format";
import { Badge, Card, ErrorState, Skeleton, Spinner } from "@/components/ui";

/**
 * Every Attempt is kept forever and none is ever overwritten, so the history is
 * the one place a Learner can see themselves getting better. That is what this
 * is for — the ranked bars and the change-since-last-time are the whole point,
 * not decoration.
 */
export function AttemptHistory({
  roadmapId,
  milestoneId,
  highlightAttemptId,
}: {
  roadmapId: string;
  milestoneId: string;
  highlightAttemptId?: string;
}) {
  const { data, isLoading, isError, error, refetch, isFetching } = useAttempts(
    roadmapId,
    milestoneId,
  );

  const attempts = [...(data?.attempts ?? [])].sort((a, b) =>
    b.submitted_at.localeCompare(a.submitted_at),
  );

  return (
    <section aria-labelledby="history-heading" className="mt-12 border-t border-border pt-8">
      <h2 id="history-heading" className="text-sm font-semibold tracking-tight">
        Attempt history
      </h2>
      <p className="mt-1 text-xs text-muted-foreground">
        Kept forever, and never overwritten by a later Attempt.
      </p>

      {isLoading ? (
        <div role="status" aria-live="polite" className="mt-4 space-y-2">
          <span className="sr-only">Loading your Attempts</span>
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-full" />
        </div>
      ) : isError ? (
        <div className="mt-4">
          <ErrorState
            title="Could not load your Attempts"
            message={readableError(error)}
            onRetry={() => void refetch()}
            retrying={isFetching}
          />
        </div>
      ) : attempts.length === 0 ? (
        <p className="mt-4 rounded-lg border border-dashed border-border px-4 py-6 text-center text-sm text-muted-foreground">
          You have not taken this Quiz yet. Your first Attempt will appear here.
        </p>
      ) : (
        <>
          <Trend attempts={attempts} />
          <ol className="mt-4 space-y-2">
            {attempts.map((attempt, index) => (
              <AttemptRow
                key={attempt.attempt_id}
                roadmapId={roadmapId}
                milestoneId={milestoneId}
                attempt={attempt}
                // Attempts are newest first, so the "previous" one is the next
                // index along.
                previous={attempts[index + 1]}
                number={attempts.length - index}
                highlighted={attempt.attempt_id === highlightAttemptId}
              />
            ))}
          </ol>
        </>
      )}
    </section>
  );
}

/* ------------------------------------------------------------------ trend */

function Trend({ attempts }: { attempts: AttemptHistoryItem[] }) {
  const latest = attempts[0];
  const first = attempts[attempts.length - 1];
  const best = attempts.reduce((top, attempt) =>
    attempt.correct_count / attempt.question_count > top.correct_count / top.question_count
      ? attempt
      : top,
  );

  const firstPct = percent(first.correct_count, first.question_count);
  const latestPct = percent(latest.correct_count, latest.question_count);
  const change = latestPct - firstPct;

  return (
    <Card className="mt-4 p-4">
      <dl className="flex flex-wrap gap-x-8 gap-y-3 text-sm">
        <div>
          <dt className="text-xs text-muted-foreground">Attempts</dt>
          <dd className="mt-0.5 font-semibold">{attempts.length}</dd>
        </div>
        <div>
          <dt className="text-xs text-muted-foreground">First</dt>
          <dd className="mt-0.5 font-semibold">
            {first.correct_count}/{first.question_count}
          </dd>
        </div>
        <div>
          <dt className="text-xs text-muted-foreground">Latest</dt>
          <dd className="mt-0.5 font-semibold">
            {latest.correct_count}/{latest.question_count}
          </dd>
        </div>
        <div>
          <dt className="text-xs text-muted-foreground">Best</dt>
          <dd className="mt-0.5 font-semibold">
            {best.correct_count}/{best.question_count}
          </dd>
        </div>
        {attempts.length > 1 ? (
          <div>
            <dt className="text-xs text-muted-foreground">Since your first</dt>
            <dd
              className={cx(
                "mt-0.5 font-semibold",
                change > 0 ? "text-success" : change < 0 ? "text-danger" : "text-muted-foreground",
              )}
            >
              {change > 0 ? `+${change}` : change} points
            </dd>
          </div>
        ) : null}
      </dl>
    </Card>
  );
}

/* -------------------------------------------------------------------- row */

function AttemptRow({
  roadmapId,
  milestoneId,
  attempt,
  previous,
  number,
  highlighted,
}: {
  roadmapId: string;
  milestoneId: string;
  attempt: AttemptHistoryItem;
  previous: AttemptHistoryItem | undefined;
  number: number;
  highlighted: boolean;
}) {
  const [open, setOpen] = useState(false);
  const pct = percent(attempt.correct_count, attempt.question_count);
  const delta = previous ? attempt.correct_count - previous.correct_count : null;
  const panelId = `attempt-${attempt.attempt_id}`;

  // The history list carries counts only. Detail is fetched the moment the
  // Learner asks for it, and then cached forever — Attempts never change.
  const detail = useAttempt(roadmapId, milestoneId, attempt.attempt_id, open);
  const wrong = (detail.data?.answers ?? []).filter((answer) => !answer.is_correct);

  return (
    <Card
      as="li"
      className={cx("overflow-hidden", highlighted ? "border-accent/50 ring-1 ring-accent/25" : "")}
    >
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 p-4">
        <span className="text-xs font-medium text-muted-foreground">Attempt {number}</span>

        <span className="text-sm font-semibold">
          {attempt.correct_count}/{attempt.question_count}
        </span>

        <div className="h-1.5 w-24 shrink-0 overflow-hidden rounded-full bg-muted">
          <div
            className={cx("h-full rounded-full", pct === 100 ? "bg-success" : "bg-accent")}
            style={{ width: `${pct}%` }}
          />
        </div>
        <span className="text-xs text-muted-foreground">{pct}%</span>

        {delta != null && delta !== 0 ? (
          <Badge tone={delta > 0 ? "success" : "danger"}>
            {delta > 0 ? `+${delta}` : delta} on the last one
          </Badge>
        ) : null}

        {highlighted ? <Badge tone="accent">Just now</Badge> : null}

        <span
          className="ml-auto text-xs text-muted-foreground"
          title={formatDateTime(attempt.submitted_at)}
        >
          {relativeTime(attempt.submitted_at)}
        </span>

        <button
          type="button"
          onClick={() => setOpen((value) => !value)}
          aria-expanded={open}
          aria-controls={panelId}
          className="inline-flex items-center gap-1.5 rounded-md border border-input px-2 py-1 text-xs font-medium hover:bg-muted"
        >
          {open && detail.isPending ? <Spinner className="size-3" /> : null}
          {open ? "Hide answers" : "Review answers"}
        </button>
      </div>

      {open ? (
        <div id={panelId} className="border-t border-border bg-muted/40 px-4 py-3">
          {detail.isPending ? (
            <div role="status" aria-live="polite">
              <span className="sr-only">Loading this Attempt</span>
              <Skeleton className="h-4 w-2/3" />
              <Skeleton className="mt-2 h-4 w-1/2" />
            </div>
          ) : detail.isError ? (
            <ErrorState
              title="Could not load this Attempt"
              message={readableError(detail.error)}
              onRetry={() => void detail.refetch()}
              retrying={detail.isFetching}
            />
          ) : wrong.length === 0 ? (
            <p className="text-sm text-success">Everything correct on this Attempt.</p>
          ) : (
            <>
              <ul className="space-y-3">
                {[...wrong]
                  .sort((a, b) => a.ordinal - b.ordinal)
                  .map((answer) => (
                    // Keyed on ordinal, not question_id: the id goes null once
                    // the Agent rewrites the Quiz, and a rewrite is what a low
                    // mark provokes — exactly the Attempt being read here.
                    <li key={answer.ordinal} className="text-sm">
                      <p className="font-medium">
                        Question {answer.ordinal} —{" "}
                        <span className="text-danger">
                          {answer.given.trim() ? answer.given : "left blank"}
                        </span>
                      </p>
                      <p className="mt-0.5 text-muted-foreground">
                        Correct answer:{" "}
                        <span className="font-medium text-foreground">{answer.correct_answer}</span>
                      </p>
                      {answer.explanation ? (
                        <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                          {answer.explanation}
                        </p>
                      ) : null}
                    </li>
                  ))}
              </ul>
              <p className="mt-3 text-xs text-muted-foreground">
                {wrong.length} of {attempt.question_count}{" "}
                {plural(attempt.question_count, "question")} wrong.
              </p>
            </>
          )}
        </div>
      ) : null}
    </Card>
  );
}
