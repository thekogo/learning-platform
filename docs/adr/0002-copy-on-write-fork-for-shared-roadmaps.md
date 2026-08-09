# Shared Roadmaps are pinned and live, but fork on the first outside edit

A shared Roadmap could be copied wholesale at enrollment, or referenced live so the owner's
later work reaches everyone. We chose live reference with the Enrollment pinned to a
Published Version — and then, contradicting that, any change made by a non-owner's Agent
silently forks the Roadmap to that Learner and severs the tie. The contradiction is
deliberate: pinning gives passive Learners a stable, improvable source, while forking exists
because an Agent that hits a permission error does not recover gracefully, and our whole
premise (ADR-0001) requires an Agent to be able to rewrite what its Learner is studying.

## Considered options

- **Copy on enrollment** — simplest, but throws away the owner's later improvements for
  everyone, including the majority who never edit anything.
- **Live with a private overlay** — keeps everyone on the owner's content with personal
  edits layered on top. Rejected: it is a merge conflict waiting to happen, and nobody wants
  to define what "the owner deleted the Milestone you rewrote" means.

## Consequences

- Any Learner who actually uses an Agent leaves the shared original within days, so live
  reference mostly benefits passive Learners. We know this and accept it.
- Deleting a Roadmap only hides it from its owner; pinned Enrollments keep working, because
  pinning is worthless if it can be revoked.
- Enrollment counts measure forks and pins, not a readership the owner can still reach.
