import "@testing-library/jest-dom/vitest";

import { cleanup } from "@testing-library/react";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, vi } from "vitest";

import { handlers } from "@/mocks/handlers";
import { hardReset } from "@/mocks/db";
import { resetRecoveryGrantForTests } from "@/lib/auth/recovery";

/**
 * The tests run against the same mock handlers the browser uses, so what they
 * assert is the behaviour the demo actually has — not a second, friendlier
 * fake written to make the tests pass.
 */
export const server = setupServer(...handlers);

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));

afterEach(() => {
  cleanup();
  server.resetHandlers();
  hardReset();

  // A recovery fragment is read once per page load, and each test is a new
  // page load. Both halves of that have to be put back: the address, and the
  // reader's memory of having already looked at it.
  window.history.replaceState(null, "", "/");
  resetRecoveryGrantForTests();
});

afterAll(() => server.close());

// jsdom implements neither of these, and both are used by the reader and the
// results view.
if (!window.matchMedia) {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: vi.fn(),
    removeListener: vi.fn(),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    dispatchEvent: vi.fn(),
  }));
}

if (!window.requestAnimationFrame) {
  window.requestAnimationFrame = ((callback: FrameRequestCallback) =>
    setTimeout(() => callback(performance.now()), 0) as unknown as number) as typeof requestAnimationFrame;
}
