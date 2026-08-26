---
name: author-milestone-content
description: Use when authoring or editing a Milestone's body on the Learning Platform (via the learning-platform MCP tools) — covers the read-before-write revision workflow, Markdown limits (no raw HTML), and Mermaid diagram support/constraints.
---

# Authoring Milestone content

This platform stores and marks; it never generates content itself (see `CONTEXT.md`). A
Milestone's `body` is Markdown authored entirely by an Agent (or, in Editor Mode, the
Learner) through the `learning-platform` MCP server. This skill is the house style for
writing that body and for using the read/write tools safely.

## Read before you write

Never call `update_milestone` on a Milestone you did not just create yourself without
calling `get_milestone` first. It is the only way to see the current body back, and its
`revision` is what `expected_revision` checks against — pass it so a stale edit is rejected
as a conflict instead of silently clobbering a change you never saw.

Prefer the narrowest tool for the edit:

| Want to... | Use |
|---|---|
| Add material without touching the rest | `append_to_milestone` (`position: end \| start \| after_heading`) |
| Rewrite/remove one section by its heading | `patch_milestone_section` (`mode: replace \| append \| delete`) |
| Replace the whole body | `update_milestone` |
| Combine several Milestones into one | `merge_milestones` |
| Check if this material already exists elsewhere | `search_content` before writing, to avoid duplicating a Milestone that already covers it |
| Made a bad overwrite | `get_milestone_history` / `restore_milestone_version` |

For `after_heading` / `heading` arguments, copy the heading line **verbatim** from
`get_milestone`'s body, `#` characters included — a near-match is rejected rather than
guessed.

## Markdown rules

The reader (`frontend/src/components/markdown.tsx`) deliberately omits `rehype-raw`: a
Milestone body is untrusted, Agent- or Learner-authored text, so raw HTML is never
rendered as markup. Consequences for what you write:

- Stick to standard GFM Markdown (headings, lists, tables, links, bold/italic, fenced code).
  `remark-gfm` is enabled, so tables and task lists work.
- Don't write inline `<div>`, `<span>`, `<img>`, `<iframe>`, etc. expecting them to render —
  they'll show up as literal text, not markup.
- Links render with `target="_blank" rel="noopener noreferrer nofollow"` automatically; no
  need to author that yourself.
- Every Milestone must cite at least one Reference (separate field, not inline in body) —
  this is the platform's only defence against invented material and is never relaxed.

## Mermaid diagrams

The body now supports diagrams: a fenced code block with the `mermaid` language tag renders
as an actual diagram, not a code block.

````markdown
```mermaid
graph TD;
  A[Start] --> B[Read the docs];
  B --> C{Understood?};
  C -->|Yes| D[Move on];
  C -->|No| B;
```
````

Constraints to write within (ADR-0007, `securityLevel: 'strict'`):

- **No clickable nodes and no embedded HTML in node labels.** Mermaid's default/`loose`
  mode allows both; strict mode sanitizes them away for the same reason raw HTML is off in
  the rest of the body. Don't author `click` bindings or HTML tags inside labels — they will
  be stripped or simply won't work.
- **Keep label text plain.** Prefer plain words/short phrases in node labels over markup or
  special characters that could be mistaken for Mermaid syntax.
- **A malformed diagram fails silently to a plain code block** — the Learner sees your raw
  Mermaid source as text, not an error. Since there is no validation round-trip back to you,
  write syntactically careful Mermaid the first time: stick to diagram types and syntax you
  are confident are valid (flowchart/`graph`, `sequenceDiagram`, `classDiagram`,
  `stateDiagram-v2`, `erDiagram`, `gantt`, `pie`, `mindmap` are all standard Mermaid and
  supported — nothing platform-specific is disabled beyond the strict-mode HTML/click
  sanitization above).
- Use a diagram when it actually clarifies structure or flow a Learner would otherwise have
  to reconstruct from prose (a process, a state machine, a sequence of calls, a data shape) —
  not as decoration. A well-labeled bullet list beats a diagram with cramped, cryptic labels.

## Things never to write into a body

- Confidence ratings — self-reported by the Learner only, never inferred or written by an
  Agent.
- Quiz answer keys or quiz content — that lives in the separate Quiz/`get_quiz`/
  `update_quiz_question` tools, not the Milestone body.
