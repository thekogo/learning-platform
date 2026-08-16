# Milestone and Quiz writes gain an optimistic `revision`, on top of the existing pessimistic lock

An Agent can write a Milestone's body but has no way to read it back, so every partial edit
becomes a full overwrite — the Agent re-generates a whole Milestone rather than editing the
part that changed. Fixing that means new read tools (`get_milestone`, `get_quiz`,
`search_content`, bulk `get_milestones`) and new partial-write tools
(`append_to_milestone`, `patch_milestone_section`, `merge_milestones`,
`update_quiz_question`), all scoped to Milestone content and Quiz — not roadmap-level or
ordering tools, which are a separate, larger migration nothing here requires.

That surface needs a way to reject a write based on stale content, which the codebase does
not have: writes today serialize through `LockOrFork`'s `SELECT ... FOR UPDATE`, which
stops two writes from corrupting each other but does nothing about an Agent submitting an
edit based on a body it read a while ago. We add a `revision int` column, independently on
`milestones` and on `quizzes` (editing one must never false-positive-conflict with a
concurrent edit of the other), incremented on every write. Every read tool returns it; every
new write tool accepts an optional `expected_revision` and rejects with a named error
("revision mismatch, call `get_milestone` and retry") on mismatch. The pessimistic lock
stays exactly as it is — this is a second, complementary mechanism for a different failure
mode, not a replacement.

Two consequences worth recording because they are not obvious from the schema:

- **`revision` resets to 1 across a Fork.** `ForkRoadmap` copies a Published Milestone into a
  brand-new row, so there is no meaningful prior revision to preserve. An `expected_revision`
  held from before the fork will therefore always mismatch after one — the mismatch error
  in that specific case says so explicitly, rather than the generic "someone else edited it"
  message, because the fix (re-fetch under the new `roadmap_id`) is different from the
  ordinary case.
- **History is a snapshot-before-write ring buffer, not a diff log.** Every body-mutating
  call (`update_milestone`, `append_to_milestone`, `patch_milestone_section`, a merge
  target, and `restore_milestone_version` itself) pushes the *pre-write* body onto a
  per-Milestone buffer capped at 10, oldest evicted. Diffs were considered and rejected: this
  codebase has no diff/patch precedent anywhere, and at ≤20KB per Milestone, 10 full
  snapshots is trivial to store.

## Considered options

- **Reuse `updated_at` as the concurrency token instead of adding `revision`.** Rejected:
  `updated_at` already serves a display/cache purpose elsewhere, and a timestamp is a fragile
  compare-token (precision, JSON/RFC 3339 round-tripping) next to a plain integer.
- **Name the field `version`.** Rejected — collides with the existing, differently-scoped
  glossary term **Published Version** (an immutable frozen snapshot). `revision` was chosen
  specifically to keep the two concepts unambiguous in tool descriptions an Agent reads
  without this ADR for context.
- **Retrofit `expected_revision` onto the existing tools** (`update_roadmap`, `add_milestone`,
  `delete_milestone`, `reorder_milestones`). Rejected for this slice: none of them are what
  the reported problem (unreadable body, forced full overwrites) is about.

## Consequences

- Two concurrency mechanisms now coexist deliberately: pessimistic locking still owns
  write-write serialization; `revision` owns stale-read detection. A future reader should not
  "simplify" this to one or the other without re-deriving why both exist.
- `merge_milestones` needs no new schema for Attempt survival: `quiz_attempts.milestone_id`
  and `.quiz_id` already go `null` on delete rather than cascading (existing migration
  comment: *"so editing a Quiz cannot erase the history of Learners who already sat it"*), so
  a merge with `delete_sources: true` inherits the same guarantee `delete_milestone` already
  relies on.
