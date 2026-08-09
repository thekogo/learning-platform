import { QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import type { ReactElement, ReactNode } from "react";

import { makeQueryClient } from "@/lib/api/query-client";
import { MOCK_ROADMAPS } from "@/mocks/content";
import { createAccount, simulateAgentConnected } from "@/mocks/db";

export const TEST_EMAIL = "learner@example.com";
export const TEST_PASSWORD = "correct horse";

/** A signed-in Learner whose Agent has already authored material. */
export function seedSignedInWithContent(): void {
  createAccount(TEST_EMAIL, TEST_PASSWORD);
  simulateAgentConnected("Claude Code");
}

/** A signed-in Learner with an empty account — no Agent, no Roadmaps. */
export function seedSignedInEmpty(): void {
  createAccount(TEST_EMAIL, TEST_PASSWORD);
}

export const INDEXING_ROADMAP = MOCK_ROADMAPS[0];
export const FIRST_MILESTONE = INDEXING_ROADMAP.milestones[0];
export const LAST_MILESTONE = INDEXING_ROADMAP.milestones[INDEXING_ROADMAP.milestones.length - 1];

/**
 * Renders under the app's real query client, so 401 handling and retry policy
 * behave in tests exactly as they do in the browser.
 */
export function renderWithProviders(ui: ReactElement) {
  const queryClient = makeQueryClient();

  function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
  }

  return { ...render(ui, { wrapper: Wrapper }), queryClient };
}
