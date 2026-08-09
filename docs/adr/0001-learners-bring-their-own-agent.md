# Learners bring their own agent; the platform runs no inference

A learning platform is expected to generate its own material, but every Agent that authors
content here belongs to the Learner and runs on the Learner's machine. Our backend is a
remote MCP server the Learner's own AI client connects to; it stores, marks, and tracks,
and never calls a model. We chose this because it puts inference cost at zero, avoids
lock-in to any model vendor, and lets a Learner use a frontier model we could never afford
to give away — and because our value is being the *tracker*, not the *generator*. Competing
on generation quality would put us against every AI tutor product on the market.

## Consequences

- A Learner without an AI client sees an empty account. We accept the narrow market and the
  harsh first run rather than hosting generation as a fallback.
- Content quality is outside our control, so correctness is defended by server-side
  validation (notably: every Milestone must cite a Reference), not by prompting.
- The tool surface is the product's real API. Its shape and its descriptions matter more
  than the web UI.
