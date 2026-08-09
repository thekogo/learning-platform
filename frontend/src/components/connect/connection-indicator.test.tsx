import { screen } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { describe, expect, it } from "vitest";

import { ConnectionIndicator } from "./connection-indicator";
import { server } from "@/test/setup";
import { renderWithProviders, seedSignedInEmpty } from "@/test/utils";
import { simulateAgentConnected } from "@/mocks/db";

/*
 * This is the highest-drop-off screen in the product and its only job is
 * telling a Learner whether what they just did worked. These tests hold it to
 * that: it must say plainly that nothing has happened, and it must change on
 * its own when something does — with no refresh and no user action.
 */
describe("Connect page indicator", () => {
  it("says plainly that no Agent has connected yet", async () => {
    seedSignedInEmpty();
    renderWithProviders(<ConnectionIndicator />);

    expect(await screen.findByRole("heading", { name: /no connection yet/i })).toBeInTheDocument();
    expect(screen.getByText(/it will change on its own/i)).toBeInTheDocument();
    expect(screen.getByText(/you do not need to refresh/i)).toBeInTheDocument();

    // Nothing claims success.
    expect(screen.queryByText(/connected from/i)).not.toBeInTheDocument();
  });

  it("moves to connected by itself once the endpoint reports a connection", async () => {
    seedSignedInEmpty();
    renderWithProviders(<ConnectionIndicator />);

    await screen.findByRole("heading", { name: /no connection yet/i });

    // The Agent connects. Nothing touches the UI — only the backend's answer
    // changes, and the page is left to notice.
    simulateAgentConnected("Cursor");

    const heading = await screen.findByRole(
      "heading",
      { name: /connected from Cursor/i },
      { timeout: 15_000 },
    );
    expect(heading).toBeInTheDocument();
    expect(screen.getByText(/last seen just now/i)).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: /no connection yet/i })).not.toBeInTheDocument();

    // And it offers the next step rather than leaving the Learner on a dead end.
    expect(screen.getByRole("link", { name: /go to your roadmaps/i })).toHaveAttribute(
      "href",
      "/roadmaps",
    );
  });

  it("announces the status in a live region so it is not a silent change", async () => {
    seedSignedInEmpty();
    renderWithProviders(<ConnectionIndicator />);

    // Wait past the loading skeleton, which is a live region of its own.
    await screen.findByRole("heading", { name: /no connection yet/i });

    const status = screen.getByRole("status");
    expect(status).toHaveAttribute("aria-live", "polite");
    expect(status).toHaveTextContent(/no connection yet/i);
  });

  it("keeps trying, and says so, when the check itself fails", async () => {
    seedSignedInEmpty();
    server.use(
      http.get("/api/connection-status", () =>
        HttpResponse.json(
          { error: { code: "internal", message: "Upstream is down." } },
          { status: 500 },
        ),
      ),
    );

    renderWithProviders(<ConnectionIndicator />);

    const alert = await screen.findByRole("alert", undefined, { timeout: 15_000 });
    expect(alert).toHaveTextContent(/cannot check the connection right now/i);
    expect(alert).toHaveTextContent("Upstream is down.");
    expect(screen.getByRole("button", { name: /check again/i })).toBeInTheDocument();
  });
});
