"use client";

import type { Confidence } from "@/lib/api/types";
import { cx } from "@/lib/format";

export const CONFIDENCE_VALUES: Confidence[] = [1, 2, 3, 4, 5];

/**
 * Confidence is the Learner's own rating of how well they understood a
 * Milestone. It is self-reported and the platform never infers it, so the
 * labels are written in the first person.
 */
export const CONFIDENCE_LABELS: Record<Confidence, string> = {
  1: "Lost — I would need to start this again",
  2: "Shaky — I followed it but could not use it",
  3: "Getting there — I could do it with the material open",
  4: "Solid — I could do it from memory",
  5: "I could teach this",
};

export function ConfidenceDots({ value }: { value: Confidence }) {
  return (
    <span className="inline-flex items-center gap-0.5" title={CONFIDENCE_LABELS[value]}>
      <span className="sr-only">Confidence {value} of 5</span>
      {CONFIDENCE_VALUES.map((step) => (
        <span
          key={step}
          aria-hidden="true"
          className={cx(
            "size-1.5 rounded-full",
            step <= value ? "bg-accent" : "bg-muted-foreground/25",
          )}
        />
      ))}
    </span>
  );
}

/**
 * A native radio group: arrow keys move between options, space selects, and the
 * whole thing is one tab stop. Nothing here needed to be reinvented.
 */
export function ConfidencePicker({
  value,
  onChange,
  disabled,
  name = "confidence",
}: {
  value: Confidence | null;
  onChange: (value: Confidence) => void;
  disabled?: boolean;
  name?: string;
}) {
  return (
    <fieldset disabled={disabled} className="min-w-0">
      <legend className="text-sm font-medium">How well did you understand this?</legend>
      <p className="mt-1 text-xs text-muted-foreground">
        Your own rating, 1 to 5. Your Agent reads it to decide what to revise — it is never guessed
        for you.
      </p>

      <div className="mt-3 flex flex-wrap gap-2">
        {CONFIDENCE_VALUES.map((step) => {
          const id = `${name}-${step}`;
          const selected = value === step;
          return (
            <div key={step}>
              <input
                type="radio"
                id={id}
                name={name}
                value={step}
                checked={selected}
                onChange={() => onChange(step)}
                className="peer sr-only"
              />
              <label
                htmlFor={id}
                title={CONFIDENCE_LABELS[step]}
                className={cx(
                  "flex size-11 cursor-pointer items-center justify-center rounded-lg border text-sm font-semibold transition-colors",
                  "peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ring",
                  selected
                    ? "border-accent bg-accent text-background"
                    : "border-input bg-card text-muted-foreground hover:border-accent/50 hover:text-foreground",
                  disabled && "cursor-not-allowed opacity-60",
                )}
              >
                {step}
                <span className="sr-only"> — {CONFIDENCE_LABELS[step]}</span>
              </label>
            </div>
          );
        })}
      </div>

      <p aria-live="polite" className="mt-2 min-h-5 text-xs text-muted-foreground">
        {value ? CONFIDENCE_LABELS[value] : "Not rated yet."}
      </p>
    </fieldset>
  );
}
