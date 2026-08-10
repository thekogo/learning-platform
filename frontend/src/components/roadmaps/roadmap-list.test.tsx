import { screen, waitFor } from "@testing-library/react";
import { HttpResponse, delay, http } from "msw";
import { describe, expect, it } from "vitest";

import { RoadmapList } from "./roadmap-list";
import { server } from "@/test/setup";
import { routes } from "@/lib/routes";
import {
  INDEXING_ROADMAP,
  renderWithProviders,
  seedSignedInEmpty,
  seedSignedInWithContent,
} from "@/test/utils";

describe("Roadmap list", () => {
  it("lists the Learner's Roadmaps with a progress summary", async () => {
    seedSignedInWithContent();
    renderWithProviders(<RoadmapList />);

    expect(
      await screen.findByRole("link", { name: new RegExp(INDEXING_ROADMAP.title) }),
    ).toHaveAttribute("href", routes.roadmap(INDEXING_ROADMAP.id));

    expect(screen.getByText(`0 of ${INDEXING_ROADMAP.milestones.length} Milestones done`))
      .toBeInTheDocument();
    expect(screen.getAllByRole("progressbar").length).toBeGreaterThan(0);
  });

  describe("empty state", () => {
    it("explains that an Agent authors the content and sends the Learner to Connect", async () => {
      seedSignedInEmpty();
      renderWithProviders(<RoadmapList />);

      expect(
        await screen.findByRole("heading", { name: /nothing here yet/i }),
      ).toBeInTheDocument();

      // The point of the empty state: this website does not write material.
      expect(screen.getByText(/This website does not write study material/i)).toBeInTheDocument();
      expect(screen.getByText(/your own AI Agent does/i)).toBeInTheDocument();

      // And there is exactly one thing to do next.
      const [cta] = screen.getAllByRole("link", { name: /connect your agent/i });
      expect(cta).toHaveAttribute("href", "/connect");
    });

    it("says something different once an Agent is connected but has authored nothing", async () => {
      seedSignedInWithContent();
      // Connected, but the account has no material.
      server.use(
        http.get("/api/roadmaps", async () => {
          await delay(50);
          return HttpResponse.json({ roadmaps: [] });
        }),
      );

      renderWithProviders(<RoadmapList />);

      expect(
        await screen.findByRole("heading", { name: /your Agent has not authored anything yet/i }),
      ).toBeInTheDocument();
      expect(screen.getByText(/ask it for one/i)).toBeInTheDocument();
    });
  });

  describe("loading and failure", () => {
    it("shows a loading state and then the content, never an endless spinner", async () => {
      seedSignedInWithContent();
      renderWithProviders(<RoadmapList />);

      expect(screen.getByText("Loading your Roadmaps")).toBeInTheDocument();

      await screen.findByRole("link", { name: new RegExp(INDEXING_ROADMAP.title) });
      await waitFor(() =>
        expect(screen.queryByText("Loading your Roadmaps")).not.toBeInTheDocument(),
      );
    });

    it("shows an error with a retry when the endpoint fails, not a blank page", async () => {
      seedSignedInWithContent();
      server.use(
        http.get("/api/roadmaps", () =>
          HttpResponse.json(
            { error: { code: "internal", message: "The database is unreachable." } },
            { status: 500 },
          ),
        ),
      );

      renderWithProviders(<RoadmapList />);

      // 500 is retried before giving up, so this waits out the retry policy.
      const alert = await screen.findByRole("alert", undefined, { timeout: 15_000 });
      expect(alert).toHaveTextContent("Could not load your Roadmaps");
      expect(alert).toHaveTextContent("The database is unreachable.");
      expect(screen.getByRole("button", { name: /try again/i })).toBeInTheDocument();

      // The spinner is gone: a failure is a destination, not a waiting room.
      expect(screen.queryByText("Loading your Roadmaps")).not.toBeInTheDocument();
    });
  });
});
