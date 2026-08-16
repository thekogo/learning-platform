"use client";

import Link from "next/link";

import { readableError } from "@/lib/api/errors";
import { useConnectionStatus, useRoadmaps } from "@/lib/api/hooks";
import type { RoadmapSummary } from "@/lib/api/types";
import { plural, relativeTime } from "@/lib/format";
import { routes } from "@/lib/routes";
import {
  Badge,
  Card,
  ErrorState,
  EmptyState,
  LinkButton,
  LoadingRegion,
  PageHeader,
  ProgressBar,
  Skeleton,
} from "@/components/ui";

export function RoadmapList() {
  const { data, isLoading, isError, error, refetch, isFetching } = useRoadmaps();
  const connection = useConnectionStatus();

  const roadmaps = data?.roadmaps ?? [];
  const totalMilestones = roadmaps.reduce((sum, roadmap) => sum + roadmap.milestone_count, 0);
  const totalDone = roadmaps.reduce((sum, roadmap) => sum + roadmap.completed_count, 0);

  return (
    <>
      <PageHeader
        title="Your Roadmaps"
        description={
          roadmaps.length > 0
            ? `${totalDone} of ${totalMilestones} ${plural(totalMilestones, "Milestone")} done across ${roadmaps.length} ${plural(roadmaps.length, "Roadmap")}.`
            : "Everything here is authored by your Agent."
        }
        actions={
          <LinkButton href="/connect">
            {connection.data?.connected ? "Connection" : "Connect your Agent"}
          </LinkButton>
        }
      />

      {isLoading ? (
        <LoadingRegion label="Loading your Roadmaps">
          <ul className="space-y-4">
            {[0, 1, 2].map((index) => (
              <Card as="li" key={index} className="p-5">
                <Skeleton className="h-5 w-2/3" />
                <Skeleton className="mt-3 h-4 w-1/2" />
                <Skeleton className="mt-5 h-1.5 w-full" />
              </Card>
            ))}
          </ul>
        </LoadingRegion>
      ) : isError ? (
        <ErrorState
          title="Could not load your Roadmaps"
          message={readableError(error)}
          onRetry={() => void refetch()}
          retrying={isFetching}
        />
      ) : roadmaps.length === 0 ? (
        <NoRoadmaps agentConnected={connection.data?.connected ?? false} />
      ) : (
        <ul className="space-y-4">
          {roadmaps.map((roadmap) => (
            <RoadmapCard key={roadmap.id} roadmap={roadmap} />
          ))}
        </ul>
      )}
    </>
  );
}

/* ------------------------------------------------------------------ empty */

function NoRoadmaps({ agentConnected }: { agentConnected: boolean }) {
  return (
    <EmptyState
      title={agentConnected ? "Your Agent has not authored anything yet" : "Nothing here yet"}
      action={
        agentConnected ? null : (
          <LinkButton href="/connect" variant="primary">
            Connect your Agent
          </LinkButton>
        )
      }
    >
      {agentConnected ? (
        <>
          <p>
            Your Agent is connected but has not written a Roadmap into this account yet. Ask it for
            one — something like{" "}
            <em>&ldquo;build me a Roadmap for learning Postgres indexing&rdquo;</em> — and it will
            appear here.
          </p>
          <p className="mt-3">
            This page refreshes when you come back to it. Nothing on this website creates material.
          </p>
        </>
      ) : (
        <>
          <p>
            <strong className="font-medium text-foreground">
              This website does not write study material.
            </strong>{" "}
            Your own AI Agent does. It connects to the platform, authors Roadmaps and Quizzes into
            your account, and later reads your progress back so it knows what to revise.
          </p>
          <p className="mt-3">
            So there is one thing to do first: point your Agent at the platform. It takes about a
            minute, and the Connect page tells you the moment it has worked.
          </p>
        </>
      )}
    </EmptyState>
  );
}

/* ------------------------------------------------------------------- card */

function RoadmapCard({ roadmap }: { roadmap: RoadmapSummary }) {
  const done = roadmap.completed_count;
  const total = roadmap.milestone_count;
  const complete = total > 0 && done === total;
  // A pinned Roadmap has no live Draft to read at /roadmaps/{id} — /shared
  // resolves the Published Version it is pinned to, same as the link that
  // brought this Learner to it in the first place.
  const href = roadmap.owned ? routes.roadmap(roadmap.id) : routes.shared(roadmap.id);

  return (
    <Card as="li" className="transition-colors hover:border-accent/40">
      <Link href={href} className="block p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <h2 className="text-lg font-semibold tracking-tight text-balance">{roadmap.title}</h2>
          <div className="flex flex-wrap items-center gap-2">
            {roadmap.owned ? null : <Badge tone="accent">Shared</Badge>}
            {complete ? (
              <Badge tone="success">All Milestones done</Badge>
            ) : roadmap.in_progress_count > 0 ? (
              <Badge tone="accent">In progress</Badge>
            ) : done > 0 ? (
              <Badge>Started</Badge>
            ) : (
              <Badge>Not started</Badge>
            )}
          </div>
        </div>

        {roadmap.goal ? (
          <p className="mt-1.5 max-w-2xl text-sm leading-relaxed text-muted-foreground">
            {roadmap.goal}
          </p>
        ) : null}

        <div className="mt-5">
          <div className="mb-1.5 flex items-baseline justify-between text-xs text-muted-foreground">
            <span className="font-medium text-foreground">
              {done} of {total} {plural(total, "Milestone")} done
            </span>
            <span>{total > 0 ? `${Math.round((done / total) * 100)}%` : "—"}</span>
          </div>
          <ProgressBar value={done} max={total} label={`Progress through ${roadmap.title}`} />
        </div>

        <dl className="mt-4 flex flex-wrap gap-x-6 gap-y-1 text-xs text-muted-foreground">
          <div className="flex gap-1.5">
            <dt>Confidence</dt>
            <dd className="font-medium text-foreground">
              {roadmap.average_confidence == null
                ? "not rated"
                : `${roadmap.average_confidence.toFixed(1)} / 5`}
            </dd>
          </div>
          <div className="flex gap-1.5">
            <dt>Quiz Attempts</dt>
            <dd className="font-medium text-foreground">{roadmap.attempt_count}</dd>
          </div>
          <div className="flex gap-1.5">
            <dt>Last studied</dt>
            <dd className="font-medium text-foreground">
              {roadmap.last_activity_at ? relativeTime(roadmap.last_activity_at) : "never"}
            </dd>
          </div>
        </dl>
      </Link>
    </Card>
  );
}
