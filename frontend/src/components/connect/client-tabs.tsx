"use client";

import { useRef, useState } from "react";

import { CLIENT_GUIDES } from "@/lib/clients";
import { cx } from "@/lib/format";
import { CopyField } from "@/components/copy-field";
import { Card } from "@/components/ui";

/**
 * Per-client instructions as a real ARIA tablist: arrow keys move between tabs,
 * Home and End jump to the ends, and only the active tab is in the tab order.
 */
export function ClientTabs() {
  const [activeIndex, setActiveIndex] = useState(0);
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);

  function focusTab(index: number) {
    const bounded = (index + CLIENT_GUIDES.length) % CLIENT_GUIDES.length;
    setActiveIndex(bounded);
    tabRefs.current[bounded]?.focus();
  }

  function onKeyDown(event: React.KeyboardEvent<HTMLButtonElement>, index: number) {
    switch (event.key) {
      case "ArrowRight":
        event.preventDefault();
        focusTab(index + 1);
        break;
      case "ArrowLeft":
        event.preventDefault();
        focusTab(index - 1);
        break;
      case "Home":
        event.preventDefault();
        focusTab(0);
        break;
      case "End":
        event.preventDefault();
        focusTab(CLIENT_GUIDES.length - 1);
        break;
      default:
        break;
    }
  }

  const active = CLIENT_GUIDES[activeIndex];

  return (
    <Card className="overflow-hidden">
      <div
        role="tablist"
        aria-label="Choose your client"
        className="flex gap-1 overflow-x-auto border-b border-border bg-muted/40 p-1.5"
      >
        {CLIENT_GUIDES.map((guide, index) => {
          const selected = index === activeIndex;
          return (
            <button
              key={guide.id}
              ref={(node) => {
                tabRefs.current[index] = node;
              }}
              role="tab"
              id={`tab-${guide.id}`}
              aria-selected={selected}
              aria-controls={`panel-${guide.id}`}
              tabIndex={selected ? 0 : -1}
              onClick={() => setActiveIndex(index)}
              onKeyDown={(event) => onKeyDown(event, index)}
              className={cx(
                "rounded-lg px-3.5 py-2 text-sm font-medium whitespace-nowrap transition-colors",
                selected
                  ? "bg-card text-foreground shadow-[0_1px_2px_rgb(0_0_0/0.06)]"
                  : "text-muted-foreground hover:text-foreground",
              )}
            >
              {guide.name}
            </button>
          );
        })}
      </div>

      <div
        role="tabpanel"
        id={`panel-${active.id}`}
        aria-labelledby={`tab-${active.id}`}
        tabIndex={0}
        className="p-5 sm:p-6"
      >
        <p className="text-sm text-muted-foreground">{active.tagline}</p>

        <div className="mt-4">
          <CopyField
            value={active.snippet}
            label={active.snippetLabel}
            multiline={active.snippet.includes("\n")}
          />
        </div>

        <ol className="mt-5 space-y-2.5">
          {active.steps.map((step, index) => (
            <li key={step} className="flex gap-3 text-sm leading-relaxed">
              <span
                aria-hidden="true"
                className="mt-0.5 grid size-5 shrink-0 place-items-center rounded-full bg-muted text-[11px] font-semibold text-muted-foreground"
              >
                {index + 1}
              </span>
              <span>{step}</span>
            </li>
          ))}
        </ol>

        {active.note ? (
          <p
            className={cx(
              "mt-5 rounded-lg border px-3 py-2 text-xs leading-relaxed",
              active.verified
                ? "border-border bg-muted text-muted-foreground"
                : "border-warning/30 bg-warning-soft text-warning",
            )}
          >
            {active.note}
          </p>
        ) : null}
      </div>
    </Card>
  );
}
