"use client";

import {
  isValidElement,
  useEffect,
  useId,
  useRef,
  useState,
  type ReactElement,
  type ReactNode,
} from "react";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";

/**
 * Milestone bodies are markdown authored by someone's Agent, or — with Editor
 * Mode — by the Learner themselves.
 *
 * Raw HTML is deliberately not enabled (no `rehype-raw`), so a body cannot
 * inject markup into the page. Typography lives in the `.reader` rules in
 * globals.css rather than in utility classes, because a reading surface wants
 * one coherent stylesheet and not forty class names.
 */
export function Markdown({ children }: { children: string }) {
  return (
    <div className="reader">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          a: ({ href, children: content }) => (
            <a href={href} target="_blank" rel="noopener noreferrer nofollow">
              {content}
            </a>
          ),
          pre: (props) => {
            const child = firstElementChild(props.children);
            const language = languageOf(child);
            if (language === "mermaid") {
              return <MermaidDiagram code={textOf(child?.props?.children)} />;
            }
            return <pre>{props.children}</pre>;
          },
        }}
      >
        {children}
      </ReactMarkdown>
    </div>
  );
}

/* ------------------------------------------------------------- mermaid --- */

function firstElementChild(
  children: ReactNode,
): ReactElement<{ className?: string; children?: ReactNode }> | null {
  const child = Array.isArray(children) ? children[0] : children;
  return isValidElement<{ className?: string; children?: ReactNode }>(child) ? child : null;
}

function languageOf(element: ReturnType<typeof firstElementChild>): string | null {
  const className = element?.props?.className;
  if (typeof className !== "string") return null;
  const match = /language-(\S+)/.exec(className);
  return match ? match[1] : null;
}

/** Flattens a fenced code block's children back into the source text mermaid needs. */
function textOf(node: ReactNode): string {
  if (typeof node === "string") return node;
  if (typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(textOf).join("");
  if (isValidElement(node)) return textOf((node.props as { children?: ReactNode }).children);
  return "";
}

/**
 * Renders one ```mermaid fence as a diagram.
 *
 * mermaid needs the DOM, so rendering only ever happens client-side, inside
 * `useEffect`, behind a dynamic `import("mermaid")` — nothing about it runs
 * during a static export build.
 *
 * `securityLevel: 'strict'` (ADR-0007) is the mermaid counterpart of this
 * file's `rehype-raw` omission above: a Milestone body is untrusted, Agent- or
 * Learner-authored text, and mermaid's default/`loose` level allows embedded
 * HTML and `click` bindings inside a node's label. Strict sanitizes both away.
 *
 * `mermaid.render` is async and throws on invalid diagram syntax — plausible,
 * since this is free-form authored text, not a validated schema — so a
 * failure here falls back to a plain fenced code block rather than blanking
 * the section or throwing past this component.
 */
function MermaidDiagram({ code }: { code: string }) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  // `useId` rather than a random string: stable across renders, and — unlike
  // `Math.random` — pure, so it is safe to compute during render.
  const id = `mermaid-${useId().replace(/[^a-zA-Z0-9_-]/g, "")}`;
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;

    async function render() {
      try {
        const { default: mermaid } = await import("mermaid");
        const dark =
          typeof window !== "undefined" &&
          typeof window.matchMedia === "function" &&
          window.matchMedia("(prefers-color-scheme: dark)").matches;

        mermaid.initialize({
          startOnLoad: false,
          securityLevel: "strict",
          theme: dark ? "dark" : "default",
        });

        const { svg } = await mermaid.render(id, code);
        if (cancelled) return;
        if (containerRef.current) containerRef.current.innerHTML = svg;
        setFailed(false);
      } catch {
        if (!cancelled) setFailed(true);
      }
    }

    void render();
    return () => {
      cancelled = true;
    };
  }, [code, id]);

  if (failed) {
    return (
      <pre>
        <code>{code}</code>
      </pre>
    );
  }

  return <div ref={containerRef} className="mermaid-diagram" role="img" aria-label="Diagram" />;
}
