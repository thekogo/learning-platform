import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  resolve: { tsconfigPaths: true },
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/test/setup.ts"],
    include: ["src/**/*.test.{ts,tsx}"],
    // The Connect page's indicator is genuinely time-based: it polls every
    // three seconds, and the test waits for a real poll rather than faking one.
    testTimeout: 20_000,
    restoreMocks: true,
  },
});
