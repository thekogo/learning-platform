# Learning Platform

A store and tracker for self-directed learning. Learners bring their own AI agent, which
authors study material into the platform and reads back the learner's progress to adapt
what it authors next. The platform itself never generates content.

## Language

### People

**Learner**:
A person learning something, who owns an account and whose progress is tracked.
_Avoid_: User, student, customer

**Agent**:
An AI client owned and run by the Learner, which connects to the platform to author
material and read back progress. Never operated or paid for by the platform.
_Avoid_: AI, bot, assistant, LLM, MCP client

### Material

**Roadmap**:
A plan for reaching one learning goal, made of Milestones in a suggested order that is
never enforced. Private by default.
_Avoid_: Course, path, curriculum, track

**Milestone**:
One sitting's worth of study within a Roadmap — carries its own material, cites at least
one Reference, and owns at most one Quiz.
_Avoid_: Module, chapter, lesson, step, unit

**Reference**:
An outside source a Milestone points at. Required, so that material is anchored to
something the platform did not invent.
_Avoid_: Link, citation, resource

**Quiz**:
An assessment attached to a Milestone, used to check whether the Learner absorbed it.
Made of questions with fixed correct answers, so the platform can mark it without an Agent.
_Avoid_: Test, exam, assessment

**Revision**:
A count of edits to one Milestone or Quiz's live content on the Draft, returned by every
read and checked by every write so a stale edit is rejected instead of silently overwriting
a newer one. Not a Published Version: a Revision only exists on the Draft, and resets to 1
the moment a Fork creates a fresh row. See
[ADR-0005](./docs/adr/0005-optimistic-revision-alongside-pessimistic-locking.md).
_Avoid_: Version (reserved for Published Version), content hash, etag

**Editor Mode**:
The Learner directly authoring a Milestone's title, body, and references from the web UI,
in place of their Agent. Owner-only: available only on a Milestone in a Roadmap the Learner
owns, never on one they only hold through a pinned Enrollment. Writes through the same
Revision as the Agent's tools, so a stale edit from either side is rejected the same way. See
[ADR-0006](./docs/adr/0006-editor-mode-owner-only-direct-authoring.md).
_Avoid_: Manual edit, direct edit

### Sharing

**Draft**:
The living state of a Roadmap, changing whenever its owner or their Agent edits it. Only
the owner learns from a Draft.
_Avoid_: Working copy, unpublished

**Published Version**:
A frozen snapshot of a Roadmap, released by its owner for others to learn from. Never
changes once released; editing produces a later one.
_Avoid_: Release, revision, snapshot

**Fork**:
A Roadmap that began as a copy of someone else's, created the moment a non-owner's Agent
changes what they are learning from. Keeps no tie to the original beyond its origin.
_Avoid_: Clone, copy, branch

### Progress

**Enrollment**:
One Learner's run through one Roadmap, pinned to a single Published Version. Holds all
progress; a Roadmap holds none. A Learner never has two on the same Roadmap.
_Avoid_: Subscription, registration, attempt

**Attempt**:
One occasion of a Learner answering a Quiz, kept forever with its answers and mark.
Never overwritten by a later Attempt, and never erased by a reset.
_Avoid_: Submission, try, result

**Confidence**:
The Learner's own rating of how well they understood a Milestone. Self-reported, never
inferred by the platform.
_Avoid_: Rating, score, mastery
