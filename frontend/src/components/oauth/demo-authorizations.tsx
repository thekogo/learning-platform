"use client";

import Link from "next/link";

import { IS_MOCK } from "@/lib/env";
import { MOCK_AUTHORIZATIONS } from "@/mocks/authorizations";
import { routes } from "@/lib/routes";

/**
 * Mock mode only. In production Supabase mints the `authorization_id` and sends
 * the browser here holding it; there is no OAuth server behind the demo, so the
 * mock handlers know a fixed set instead. These open them.
 */
export function DemoAuthorizations() {
  if (!IS_MOCK) return null;

  return (
    <aside className="mt-6 rounded-xl border border-dashed border-warning/50 bg-warning-soft/60 p-4">
      <h2 className="text-sm font-semibold text-warning">Demo controls</h2>
      <p className="mt-1 text-xs leading-relaxed text-foreground/75">
        There is no OAuth server here, so nothing can hand you a real request. These are the
        requests the mock backend knows about.
      </p>
      <ul className="mt-3 flex flex-wrap gap-2">
        {MOCK_AUTHORIZATIONS.map((authorization) => (
          <li key={authorization.authorization_id}>
            <Link
              href={routes.consent(authorization.authorization_id)}
              className="inline-flex rounded-lg border border-input bg-card px-2.5 py-1 text-xs font-medium hover:bg-background"
            >
              {authorization.label}
            </Link>
          </li>
        ))}
      </ul>
    </aside>
  );
}
