# Mermaid diagrams render `strict`, matching the existing no-raw-HTML stance on Milestone bodies

`markdown.tsx` already omits `rehype-raw` on purpose, because a Milestone's body is
untrusted, Agent-authored text and raw HTML in it would be a straightforward injection
vector. Adding mermaid diagram support (now that Editor Mode lets a Learner write bodies
too) introduces a second surface with the same shape of risk: mermaid's default/`loose`
security level allows embedded HTML and `click` JS bindings inside a diagram's node labels.
We set `securityLevel: 'strict'`, which sanitizes labels and disables those bindings, for
the same reason `rehype-raw` stays off.

## Consequences

- Diagrams can't use clickable nodes or embedded HTML for styling; this is accepted as the
  cost of not reopening the vector `rehype-raw`'s omission closed.
- A malformed diagram is caught per-block and falls back to a plain fenced code block rather
  than failing the page, since diagram text is free-form Agent/Learner content, not a
  validated schema.
