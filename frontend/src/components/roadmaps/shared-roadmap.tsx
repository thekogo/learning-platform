"use client";

import Link from "next/link";

import { isApiError, readableError } from "@/lib/api/errors";
import { useEnrollInShared, useSharedRoadmap } from "@/lib/api/hooks";
import { plural, relativeTime } from "@/lib/format";
import { routes } from "@/lib/routes";
import { MilestoneRow } from "@/components/roadmaps/roadmap-detail";
import {
  Badge,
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
 * A shared Roadmap, reached by its own id at `/shared?roadmap=…` — the whole
 * of "the share link" (docs/api-contract.md, Sharing). Three states beyond
 * loading and error:
 *
 *   - the owner, previewing what they published
 *   - a non-owner who has not enrolled yet — an Enroll call to action
 *   - a non-owner already enrolled — the same Milestone list an owner sees,
 *     navigating into the exact same milestone/quiz routes
 */
export function SharedRoadmap({ roadmapId }: { roadmapId: string }) {
  const { data, isLoading, isError, error, refetch, isFetching } = useSharedRoadmap(roadmapId);

  if (isLoading) {
    return (
      <LoadingRegion label="Loading this shared Roadmap">
        <Skeleton className="h-8 w-2/3" />
        <Skeleton className="mt-3 h-4 w-1/2" />
        <div className="mt-8 space-y-3">
          {[0, 1, 2].map((index) => (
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
          title="This link is not live"
          action={
            <LinkButton href={routes.roadmaps()} variant="primary">
              Back to your Roadmaps
            </LinkButton>
          }
        >
          Its owner has not published this Roadmap, or has not published it again since it was
          taken down. Check the link, or ask whoever shared it for a fresh one.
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
  const enrolled = Boolean(data.enrollment);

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

      <PageHeader
        title={data.title}
        description={data.goal || undefined}
        actions={
          data.owned ? (
            <LinkButton href={routes.roadmap(data.id)}>Manage this Roadmap</LinkButton>
          ) : undefined
        }
      />

      <div className="mb-8 flex flex-wrap items-center gap-2">
        {data.owned ? (
          <Badge>Your Roadmap — this is what your share link shows</Badge>
        ) : (
          <Badge tone="accent">Shared with you</Badge>
        )}
        <span className="text-xs text-muted-foreground">
          Published {relativeTime(data.published_at)}
        </span>
      </div>

      {!data.owned && !enrolled ? (
        <EnrollCallToAction roadmapId={roadmapId} milestoneCount={total} />
      ) : total === 0 ? (
        <EmptyState title="This Roadmap has no Milestones yet">
          Its owner published it before authoring any Milestones.
        </EmptyState>
      ) : (
        <>
          {!data.owned ? (
            <p className="mb-4 text-sm text-muted-foreground">
              {done} of {total} {plural(total, "Milestone")} done.
            </p>
          ) : null}
          <ol className="space-y-3">
            {data.milestones.map((milestone) => (
              <MilestoneRow key={milestone.id} roadmapId={roadmapId} milestone={milestone} />
            ))}
          </ol>
        </>
      )}
    </>
  );
}

function EnrollCallToAction({
  roadmapId,
  milestoneCount,
}: {
  roadmapId: string;
  milestoneCount: number;
}) {
  const enroll = useEnrollInShared(roadmapId);

  return (
    <Card className="p-6">
      <h2 className="font-medium">Start learning from this Roadmap</h2>
      <p className="mt-1.5 max-w-prose text-sm text-muted-foreground">
        Enrolling tracks your own completion, Confidence and Quiz Attempts against this Roadmap —
        {milestoneCount} {plural(milestoneCount, "Milestone")} in all. Its owner editing their copy
        later never changes what you see: you stay on the Version you enrolled in.
      </p>

      {enroll.isError ? (
        <p role="alert" className="mt-3 text-sm text-danger">
          {readableError(enroll.error)}
        </p>
      ) : null}

      <div className="mt-4">
        <Button variant="primary" disabled={enroll.isPending} onClick={() => enroll.mutate()}>
          {enroll.isPending ? <Spinner /> : null}
          Enroll
        </Button>
      </div>
    </Card>
  );
}
