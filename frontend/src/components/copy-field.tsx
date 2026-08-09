"use client";

import { useCallback, useEffect, useRef, useState } from "react";

import { cx } from "@/lib/format";

/**
 * A full command the Learner can take away in one click.
 *
 * The command is never truncated with an ellipsis: a half-shown command is
 * worse than a scrollbar, because people retype what they can see.
 */
export function CopyField({
  value,
  label,
  multiline = false,
  className,
}: {
  value: string;
  label: string;
  multiline?: boolean;
  className?: string;
}) {
  const [copied, setCopied] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => () => {
    if (timer.current) clearTimeout(timer.current);
  }, []);

  const copy = useCallback(async () => {
    try {
      await navigator.clipboard.writeText(value);
    } catch {
      // Older browsers and insecure origins: fall back to a selection copy.
      const area = document.createElement("textarea");
      area.value = value;
      area.setAttribute("readonly", "");
      area.style.position = "fixed";
      area.style.opacity = "0";
      document.body.appendChild(area);
      area.select();
      try {
        document.execCommand("copy");
      } finally {
        document.body.removeChild(area);
      }
    }
    setCopied(true);
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => setCopied(false), 2200);
  }, [value]);

  return (
    <div className={className}>
      <div className="mb-1.5 flex items-baseline justify-between gap-3">
        <span className="text-xs font-medium tracking-wide text-muted-foreground uppercase">
          {label}
        </span>
      </div>
      <div className="relative overflow-hidden rounded-lg border border-border bg-muted">
        <pre
          className={cx(
            "overflow-x-auto p-3.5 pr-24 font-mono text-[13px] leading-relaxed",
            multiline ? "whitespace-pre" : "whitespace-pre",
          )}
        >
          <code>{value}</code>
        </pre>
        <button
          type="button"
          onClick={() => void copy()}
          className={cx(
            "absolute top-2.5 right-2.5 rounded-md border px-2.5 py-1 text-xs font-medium transition-colors",
            copied
              ? "border-success/40 bg-success-soft text-success"
              : "border-input bg-card text-foreground hover:bg-background",
          )}
        >
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
      <span aria-live="polite" className="sr-only">
        {copied ? `${label} copied to clipboard` : ""}
      </span>
    </div>
  );
}
