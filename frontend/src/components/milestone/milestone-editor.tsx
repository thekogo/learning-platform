"use client";

import { useState } from "react";

import { isApiError, readableError } from "@/lib/api/errors";
import { useMilestone, useUpdateMilestone } from "@/lib/api/hooks";
import { WideMain } from "@/components/app-shell";
import { Markdown } from "@/components/markdown";
import { Button, Card } from "@/components/ui";

/** What `MilestoneReader` seeds a fresh edit session from. */
export interface MilestoneEditSeed {
  title: string;
  body: string;
  references: { url: string; title: string }[];
  /** The `revision` this edit started from — sent back as `expected_revision`. */
  revision: number;
}

interface EditableReference {
  key: string;
  url: string;
  title: string;
}

let localKeyCounter = 0;
const nextLocalKey = () => `ref-${(localKeyCounter += 1)}`;

function toEditable(references: { url: string; title: string }[]): EditableReference[] {
  return references.map((reference) => ({
    key: nextLocalKey(),
    url: reference.url,
    title: reference.title,
  }));
}

/**
 * Editor Mode's in-place edit form for a Milestone's `title`, `body` and
 * `references`. Quiz is untouched — out of scope entirely (ADR-0006).
 *
 * No autosave: Save and Cancel are the only ways out. Cancel discards
 * immediately with no confirmation, by design (see ADR-0006's design notes) —
 * the Learner's typed content simply never reaches the server.
 */
export function MilestoneEditor({
  roadmapId,
  milestoneId,
  initial,
  onCancel,
  onSaved,
}: {
  roadmapId: string;
  milestoneId: string;
  initial: MilestoneEditSeed;
  onCancel: () => void;
  onSaved: () => void;
}) {
  // Shares the query key `MilestoneReader` reads from, so this `refetch` and
  // its own re-populate the same cache the reader shows once editing ends.
  const { refetch } = useMilestone(roadmapId, milestoneId);
  const update = useUpdateMilestone(roadmapId, milestoneId);

  const [title, setTitle] = useState(initial.title);
  const [body, setBody] = useState(initial.body);
  const [references, setReferences] = useState<EditableReference[]>(() =>
    toEditable(initial.references),
  );
  const [revision, setRevision] = useState(initial.revision);
  /**
   * A 409 gets its own flag rather than reusing `update.isError`: only a
   * conflict forces a discard-and-reload. Every other failure leaves the
   * Learner's draft alone so they can fix and retry it.
   */
  const [conflict, setConflict] = useState(false);

  const canSave = title.trim().length > 0 && references.length > 0 && !update.isPending;

  function patchReference(key: string, patch: Partial<Pick<EditableReference, "url" | "title">>) {
    setReferences((current) =>
      current.map((reference) => (reference.key === key ? { ...reference, ...patch } : reference)),
    );
  }

  function removeReference(key: string) {
    setReferences((current) => current.filter((reference) => reference.key !== key));
  }

  function addReference() {
    setReferences((current) => [...current, { key: nextLocalKey(), url: "", title: "" }]);
  }

  function handleSave() {
    update.mutate(
      {
        title: title.trim(),
        body,
        references: references.map(({ url, title: referenceTitle }) => ({
          url,
          title: referenceTitle,
        })),
        expected_revision: revision,
      },
      {
        onSuccess: () => onSaved(),
        onError: (error) => {
          if (isApiError(error) && error.isConflict) setConflict(true);
        },
      },
    );
  }

  /**
   * The Reload action on a conflict: re-read the Milestone and repopulate the
   * form from it, discarding whatever was typed. Deliberately no merge — see
   * ADR-0006 / the api-contract's Editor Mode section. Stays in edit mode so
   * the Learner can redo their edit against the fresh content.
   */
  async function handleReload() {
    const result = await refetch();
    const fresh = result.data;
    if (fresh) {
      setTitle(fresh.title);
      setBody(fresh.body);
      setReferences(toEditable(fresh.references));
      setRevision(fresh.revision);
    }
    setConflict(false);
    update.reset();
  }

  const showGenericError = update.isError && !conflict;

  return (
    <div className="space-y-6">
      <WideMain />

      {conflict ? (
        <Card className="border-warning/30 bg-warning-soft px-5 py-4">
          <div
            role="alert"
            className="flex flex-wrap items-center justify-between gap-3"
          >
            <p className="text-sm text-foreground/90">
              This Milestone changed since you started editing.
            </p>
            <Button variant="primary" onClick={() => void handleReload()}>
              Reload
            </Button>
          </div>
        </Card>
      ) : null}

      {showGenericError ? (
        <Card className="border-danger/30 bg-danger-soft px-5 py-4">
          <p role="alert" className="text-sm text-danger">
            {readableError(update.error)}
          </p>
        </Card>
      ) : null}

      <div>
        <label htmlFor="milestone-edit-title" className="mb-1.5 block text-sm font-medium">
          Title
        </label>
        <input
          id="milestone-edit-title"
          type="text"
          value={title}
          onChange={(event) => setTitle(event.target.value)}
          className="w-full rounded-lg border border-input bg-card px-3 py-2 text-lg font-semibold outline-none focus:border-accent"
        />
      </div>

      <div>
        <span className="mb-1.5 block text-sm font-medium">Body (Markdown)</span>
        <div className="grid gap-4 lg:grid-cols-2">
          <textarea
            aria-label="Milestone body (Markdown)"
            value={body}
            onChange={(event) => setBody(event.target.value)}
            spellCheck={false}
            className="h-96 w-full resize-y rounded-lg border border-input bg-card p-3 font-mono text-sm outline-none focus:border-accent"
          />
          <div className="h-96 overflow-y-auto rounded-lg border border-border p-4">
            {body.trim() ? (
              <Markdown>{body}</Markdown>
            ) : (
              <p className="text-sm text-muted-foreground italic">Nothing to preview yet.</p>
            )}
          </div>
        </div>
      </div>

      <div>
        <div className="mb-1.5 flex items-center justify-between gap-3">
          <span className="text-sm font-medium">References</span>
          <Button variant="ghost" onClick={addReference}>
            + Add reference
          </Button>
        </div>
        <p className="mb-2 text-xs text-muted-foreground">
          Every Milestone has to cite something the platform did not invent.
        </p>

        {references.length === 0 ? (
          <p role="alert" className="mb-2 text-sm text-danger">
            This Milestone cites nothing. Add at least one Reference to save.
          </p>
        ) : null}

        <ul className="space-y-2">
          {references.map((reference) => (
            <li key={reference.key} className="flex flex-col gap-2 sm:flex-row">
              <input
                type="url"
                aria-label="Reference URL"
                placeholder="https://…"
                value={reference.url}
                onChange={(event) => patchReference(reference.key, { url: event.target.value })}
                className="min-w-0 flex-1 rounded-lg border border-input bg-card px-3 py-2 text-sm outline-none focus:border-accent"
              />
              <input
                type="text"
                aria-label="Reference title"
                placeholder="Title"
                value={reference.title}
                onChange={(event) => patchReference(reference.key, { title: event.target.value })}
                className="min-w-0 flex-1 rounded-lg border border-input bg-card px-3 py-2 text-sm outline-none focus:border-accent"
              />
              <Button
                variant="danger"
                onClick={() => removeReference(reference.key)}
                aria-label="Remove this reference"
              >
                Remove
              </Button>
            </li>
          ))}
        </ul>
      </div>

      <div className="flex flex-wrap gap-3 border-t border-border pt-5">
        <Button variant="primary" disabled={!canSave} onClick={handleSave}>
          {update.isPending ? "Saving…" : "Save"}
        </Button>
        <Button variant="secondary" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </div>
  );
}
