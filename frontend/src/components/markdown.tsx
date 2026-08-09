"use client";

import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";

/**
 * Milestone bodies are markdown authored by someone's Agent.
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
        }}
      >
        {children}
      </ReactMarkdown>
    </div>
  );
}
