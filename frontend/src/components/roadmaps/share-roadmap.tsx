"use client";

import { useState } from "react";

import { readableError } from "@/lib/api/errors";
import { usePublishRoadmap, useSharedRoadmap } from "@/lib/api/hooks";
import { routes } from "@/lib/routes";
import { relativeTime } from "@/lib/format";
import { Button, Spinner } from "@/components/ui";

/**
 * Publish and share, on the owner's own Roadmap.
 *
 * Publishing freezes the current Draft into a new Published Version; the
 * share link is just the Roadmap's own id (`routes.shared`), which always
 * resolves to whichever Version is latest. Republishing does not invalidate
 * the link — it only changes what a *new* visitor sees; anyone already
 * enrolled stays pinned to the Version they joined at.
 */
export function ShareRoadmap({ roadmapId, title }: { roadmapId: string; title: string }) {
  const shared = useSharedRoadmap(roadmapId);
  const publish = usePublishRoadmap(roadmapId);
  const [copied, setCopied] = useState(false);

  const publishedAt = publish.data?.published_at ?? (shared.data?.owned ? shared.data.published_at : null);
  const shareUrl =
    typeof window !== "undefined" ? `${window.location.origin}${routes.shared(roadmapId)}` : "";

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(shareUrl);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // Clipboard access can be refused; the link is still selectable text below.
    }
  }

  return (
    <div className="mt-5">
      <h3 className="text-sm font-medium">Share this Roadmap</h3>
      <p className="mt-1 max-w-prose text-sm text-muted-foreground">
        Publishing freezes a snapshot of {title} that anyone with the link can enroll in and
        study — your own edits keep going into your Draft and do not reach them until you
        publish again.
      </p>

      {publish.isError ? (
        <p role="alert" className="mt-3 text-sm text-danger">
          {readableError(publish.error)}
        </p>
      ) : null}

      {publishedAt ? (
        <div className="mt-3 space-y-2">
          <p className="text-xs text-muted-foreground">
            Last published {relativeTime(publishedAt)}.
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <input
              readOnly
              value={shareUrl}
              aria-label="Share link"
              className="min-w-0 flex-1 rounded-lg border border-border bg-muted px-3 py-1.5 text-xs text-foreground"
              onFocus={(event) => event.currentTarget.select()}
            />
            <Button onClick={() => void copyLink()}>{copied ? "Copied" : "Copy link"}</Button>
          </div>
        </div>
      ) : null}

      <div className="mt-3">
        <Button
          variant={publishedAt ? "ghost" : "primary"}
          disabled={publish.isPending}
          onClick={() => publish.mutate()}
        >
          {publish.isPending ? <Spinner /> : null}
          {publishedAt ? "Publish again" : "Publish"}
        </Button>
      </div>
    </div>
  );
}
