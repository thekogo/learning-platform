import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import { RoadmapList } from "./roadmap-list";
import { SharedRoadmap } from "./shared-roadmap";
import { INDEXING_ROADMAP, renderWithProviders, seedSignedInWithContent } from "@/test/utils";
import { MOCK_SHARED_ROADMAP } from "@/mocks/content";
import { publishRoadmap } from "@/mocks/db";
import { routes } from "@/lib/routes";

describe("Shared roadmap", () => {
  beforeEach(() => {
    seedSignedInWithContent();
  });

  it("says the link is not live for a Roadmap that has never been published", async () => {
    renderWithProviders(<SharedRoadmap roadmapId={INDEXING_ROADMAP.id} />);

    expect(await screen.findByRole("heading", { name: /this link is not live/i })).toBeInTheDocument();
  });

  it("lets the owner preview what they published", async () => {
    publishRoadmap(INDEXING_ROADMAP.id, INDEXING_ROADMAP.title, INDEXING_ROADMAP.goal);
    renderWithProviders(<SharedRoadmap roadmapId={INDEXING_ROADMAP.id} />);

    expect(
      await screen.findByRole("heading", { name: INDEXING_ROADMAP.title, level: 1 }),
    ).toBeInTheDocument();
    expect(screen.getByText(/your roadmap/i)).toBeInTheDocument();
    expect(screen.getAllByRole("listitem")).toHaveLength(INDEXING_ROADMAP.milestones.length);
  });

  it("offers to enroll a non-owner who has not yet, then reveals the Milestones", async () => {
    const user = userEvent.setup();
    renderWithProviders(<SharedRoadmap roadmapId={MOCK_SHARED_ROADMAP.id} />);

    await screen.findByRole("heading", { name: MOCK_SHARED_ROADMAP.title, level: 1 });
    expect(screen.getByText(/shared with you/i)).toBeInTheDocument();
    expect(screen.queryByRole("listitem")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /^enroll$/i }));

    const items = await screen.findAllByRole("listitem");
    expect(items).toHaveLength(MOCK_SHARED_ROADMAP.milestones.length);
    for (const milestone of MOCK_SHARED_ROADMAP.milestones) {
      expect(
        screen.getByRole("link", { name: new RegExp(milestone.title) }),
      ).toHaveAttribute("href", routes.milestone(MOCK_SHARED_ROADMAP.id, milestone.id));
    }
  });

  it("shows a pinned Roadmap in the list, badged and linking to /shared", async () => {
    renderWithProviders(<SharedRoadmap roadmapId={MOCK_SHARED_ROADMAP.id} />);
    await screen.findByRole("heading", { name: MOCK_SHARED_ROADMAP.title, level: 1 });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: /^enroll$/i }));
    await screen.findAllByRole("listitem");

    renderWithProviders(<RoadmapList />);

    const link = await screen.findByRole("link", { name: new RegExp(MOCK_SHARED_ROADMAP.title) });
    expect(link).toHaveAttribute("href", routes.shared(MOCK_SHARED_ROADMAP.id));
    expect(screen.getByText("Shared")).toBeInTheDocument();
  });
});
