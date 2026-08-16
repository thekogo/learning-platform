import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { RoadmapDetail } from "./roadmap-detail";
import { RoadmapList } from "./roadmap-list";
import { server } from "@/test/setup";
import { INDEXING_ROADMAP, renderWithProviders, seedSignedInWithContent } from "@/test/utils";
import { routes } from "@/lib/routes";

const push = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push }),
  usePathname: () => "/roadmaps",
}));

describe("Roadmap detail", () => {
  beforeEach(() => {
    push.mockClear();
    seedSignedInWithContent();
  });

  it("lists every Milestone in its suggested order with a status", async () => {
    renderWithProviders(<RoadmapDetail roadmapId={INDEXING_ROADMAP.id} />);

    expect(
      await screen.findByRole("heading", { name: INDEXING_ROADMAP.title, level: 1 }),
    ).toBeInTheDocument();

    const items = screen.getAllByRole("listitem");
    expect(items).toHaveLength(INDEXING_ROADMAP.milestones.length);

    // In the Agent's order, top to bottom.
    const titles = INDEXING_ROADMAP.milestones.map((milestone) => milestone.title);
    titles.forEach((title, index) => {
      expect(items[index]).toHaveTextContent(title);
    });

    expect(screen.getAllByText("Not started")).toHaveLength(titles.length);
  });

  /*
   * Milestone order is a suggestion and nothing is gated on it (Q23). The
   * failure this guards against is someone turning the list into a stepper.
   */
  it("leaves every Milestone open regardless of progress", async () => {
    renderWithProviders(<RoadmapDetail roadmapId={INDEXING_ROADMAP.id} />);

    await screen.findByRole("heading", { name: INDEXING_ROADMAP.title, level: 1 });

    for (const milestone of INDEXING_ROADMAP.milestones) {
      const link = screen.getByRole("link", { name: new RegExp(milestone.title) });
      expect(link).toHaveAttribute(
        "href",
        routes.milestone(INDEXING_ROADMAP.id, milestone.id),
      );
      expect(link).not.toHaveAttribute("aria-disabled");
    }

    // The rule is stated to the Learner, not merely implemented.
    expect(screen.getByText(/order below is a suggestion/i)).toBeInTheDocument();
    expect(screen.getByText(/Nothing is locked/i)).toBeInTheDocument();
  });

  it("does not offer a progress reset before there is progress to reset", async () => {
    renderWithProviders(<RoadmapDetail roadmapId={INDEXING_ROADMAP.id} />);

    await screen.findByRole("heading", { name: INDEXING_ROADMAP.title, level: 1 });
    expect(screen.queryByRole("button", { name: /reset my progress/i })).not.toBeInTheDocument();
  });

  describe("deleting a Roadmap", () => {
    it("asks for confirmation before doing anything", async () => {
      const user = userEvent.setup();
      renderWithProviders(<RoadmapDetail roadmapId={INDEXING_ROADMAP.id} />);

      await screen.findByRole("heading", { name: INDEXING_ROADMAP.title, level: 1 });

      // It says what it does — hides rather than erases — before it is pressed.
      const panel = screen.getByRole("heading", { name: /delete this roadmap/i }).parentElement!;
      expect(panel).toHaveTextContent(/Nothing is erased/i);
      expect(panel).toHaveTextContent(/your Quiz Attempts are kept/i);

      await user.click(screen.getByRole("button", { name: /^delete this roadmap$/i }));

      // One click is not enough.
      expect(screen.getByText("Delete this Roadmap?")).toBeInTheDocument();
      const confirm = screen.getByRole("button", { name: /yes, delete it/i });
      expect(confirm).toHaveFocus();

      // And it is escapable.
      await user.click(screen.getByRole("button", { name: /cancel/i }));
      expect(screen.queryByRole("button", { name: /yes, delete it/i })).not.toBeInTheDocument();
    });

    it("soft-deletes the Roadmap and leaves the list", async () => {
      const user = userEvent.setup();
      renderWithProviders(<RoadmapDetail roadmapId={INDEXING_ROADMAP.id} />);

      await screen.findByRole("heading", { name: INDEXING_ROADMAP.title, level: 1 });
      await user.click(screen.getByRole("button", { name: /^delete this roadmap$/i }));
      await user.click(screen.getByRole("button", { name: /yes, delete it/i }));

      await waitFor(() => expect(push).toHaveBeenCalledWith("/roadmaps"));

      // It is gone from the Learner's Roadmaps, but only hidden: the backend
      // still holds it, along with the Enrollment and every Attempt.
      renderWithProviders(<RoadmapList />);
      await waitFor(() =>
        expect(
          screen.queryByRole("link", { name: new RegExp(INDEXING_ROADMAP.title) }),
        ).not.toBeInTheDocument(),
      );
    });

    it("reports a failed delete and stays on the Roadmap", async () => {
      const user = userEvent.setup();
      server.use(
        http.delete("/api/roadmaps/:roadmapId", () =>
          HttpResponse.json(
            { error: { code: "internal", message: "Could not delete it just now." } },
            { status: 500 },
          ),
        ),
      );

      renderWithProviders(<RoadmapDetail roadmapId={INDEXING_ROADMAP.id} />);

      await screen.findByRole("heading", { name: INDEXING_ROADMAP.title, level: 1 });
      await user.click(screen.getByRole("button", { name: /^delete this roadmap$/i }));
      await user.click(screen.getByRole("button", { name: /yes, delete it/i }));

      const alert = await screen.findByRole("alert");
      expect(alert).toHaveTextContent("Could not delete it just now.");
      expect(push).not.toHaveBeenCalled();
      expect(
        screen.getByRole("heading", { name: INDEXING_ROADMAP.title, level: 1 }),
      ).toBeInTheDocument();
    });
  });

  describe("sharing", () => {
    it("publishes and shows a share link, then flips the button to publish again", async () => {
      const user = userEvent.setup();
      renderWithProviders(<RoadmapDetail roadmapId={INDEXING_ROADMAP.id} />);

      await screen.findByRole("heading", { name: INDEXING_ROADMAP.title, level: 1 });
      expect(screen.queryByRole("button", { name: /copy link/i })).not.toBeInTheDocument();

      await user.click(screen.getByRole("button", { name: /^publish$/i }));

      expect(await screen.findByRole("button", { name: /copy link/i })).toBeInTheDocument();
      const shareLinkInput = screen.getByLabelText(/share link/i) as HTMLInputElement;
      expect(shareLinkInput.value).toContain(routes.shared(INDEXING_ROADMAP.id));
      expect(screen.getByRole("button", { name: /publish again/i })).toBeInTheDocument();
    });
  });

  it("explains a Roadmap that is not there", async () => {
    renderWithProviders(<RoadmapDetail roadmapId="00000000-0000-4000-8000-00000000dead" />);

    expect(
      await screen.findByRole("heading", { name: /that Roadmap is not here/i }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /back to your roadmaps/i })).toHaveAttribute(
      "href",
      "/roadmaps",
    );
  });
});
