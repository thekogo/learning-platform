# Editor Mode: the Learner can write a Milestone directly, not only through an Agent — and only on Roadmaps they own

ADR-0001 draws the whole system around an Agent doing the authoring; a Learner opening the
web UI could, until now, only read a Milestone and record their own progress against it.
We're adding an in-place Editor Mode to the Milestone page so the Learner can write `title`,
`body`, and `references` themselves, reusing the existing `UpdateMilestone` write path
(full-body replace, `expected_revision` checked exactly as an Agent's write is). This
doesn't touch ADR-0001's actual premise — the platform still runs no inference, generates
nothing itself — it just adds a second hand that can hold the same pen.

The one place we deliberately narrow behavior: `UpdateMilestone` today calls `LockOrFork`
unconditionally, so an Agent writing to a Roadmap it doesn't own silently forks it
(ADR-0002). Editor Mode does not inherit that — a Learner without ownership is rejected
outright, the same way `DeleteRoadmap` and other owner-only operations already fail closed
(not-found, rather than exposing a fork side effect nobody asked a human to trigger by
clicking "Edit" on someone else's Roadmap). Whether a Learner's own edit to a pinned
Roadmap *should* fork, the way an Agent's does, is left open — this ADR does not decide it,
it only refuses to decide it silently by falling through to the Agent's behavior.

## Considered options

- **Reuse the Agent's `append_to_milestone` / `patch_milestone_section` tools** for the
  human editor too. Rejected: those exist to solve an Agent's inability to read before it
  writes; a human editor already sees the full document, so a full-body replace is simpler
  and there's no blind-write problem to solve.
- **Let a non-owner's edit fork like an Agent's does.** Rejected for this slice: it's a real
  product decision (does a Learner casually clicking "Edit" on a shared Roadmap expect to
  silently start their own copy?) that deserves its own consideration, not an inherited
  default.

## Consequences

- Quiz content stays tool-only; Editor Mode does not extend to it.
- A future ADR is needed if/when Editor Mode is opened up to non-owners, to decide the fork
  question explicitly.
