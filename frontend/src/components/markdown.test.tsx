import { render, screen, waitFor } from "@testing-library/react";
import { beforeAll, describe, expect, it } from "vitest";

import { Markdown } from "./markdown";

/*
 * Mermaid needs the DOM, so `MermaidDiagram` only ever renders client-side —
 * exactly the environment these tests already run in (jsdom via vitest).
 * Kept deliberately light: this is secondary to Editor Mode, and the point is
 * only that a valid diagram does not fall back, and a broken one does, never
 * that any particular SVG shape comes out.
 *
 * jsdom has no layout engine, so `SVGElement.getBBox` — which mermaid's
 * layout step calls while measuring node labels — does not exist there at
 * all. Real browsers have it; this stub only stands in for the one piece of
 * layout jsdom cannot do, not for mermaid itself.
 */
beforeAll(() => {
  if (!("getBBox" in SVGElement.prototype)) {
    Object.defineProperty(SVGElement.prototype, "getBBox", {
      value: () => ({ x: 0, y: 0, width: 100, height: 20 }),
      configurable: true,
    });
  }
});

describe("Markdown mermaid diagrams", () => {
  it("renders a valid mermaid block as a diagram rather than a fallback code block", async () => {
    const body = "```mermaid\ngraph TD;\n  A-->B;\n```";
    render(<Markdown>{body}</Markdown>);

    await waitFor(() => {
      expect(document.querySelector(".mermaid-diagram svg")).toBeTruthy();
    });
    // A fallback would print the raw diagram source as a code block.
    expect(screen.queryByText(/graph TD/)).not.toBeInTheDocument();
  });

  it("falls back to a plain code block, without throwing, when a diagram is invalid", async () => {
    const body = "```mermaid\nthis is not a real diagram at all ###\n```";
    render(<Markdown>{body}</Markdown>);

    expect(
      await screen.findByText(/this is not a real diagram at all/),
    ).toBeInTheDocument();
    expect(document.querySelector(".mermaid-diagram")).toBeNull();
  });

  it("still renders ordinary fenced code blocks untouched", async () => {
    const body = "```js\nconst x = 1;\n```";
    render(<Markdown>{body}</Markdown>);

    expect(await screen.findByText("const x = 1;")).toBeInTheDocument();
  });
});
