import { screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { MilestoneScreen } from "@/app/milestones/screen";
import { QuizScreen } from "@/app/quiz/screen";
import { RoadmapDetailScreen } from "@/app/roadmaps/detail/screen";
import { routes } from "@/lib/routes";
import {
  FIRST_MILESTONE,
  INDEXING_ROADMAP,
  renderWithProviders,
  seedSignedInWithContent,
} from "@/test/utils";

/**
 * The ids arrive in the query string because this is a static export, so these
 * three wrappers are the only thing standing between a truncated link and a
 * screen asking the API for `undefined`.
 */
const search = vi.hoisted(() => ({ value: new URLSearchParams() }));

vi.mock("next/navigation", async () => {
  const actual = await vi.importActual<typeof import("next/navigation")>("next/navigation");
  return {
    ...actual,
    useSearchParams: () => search.value,
    // These screens are rendered outside the App Router here, so the real
    // useRouter has no context to read. Nothing under test navigates.
    useRouter: () => ({ push: vi.fn(), replace: vi.fn(), refresh: vi.fn(), back: vi.fn() }),
  };
});

function addressed(url: string) {
  search.value = new URLSearchParams(url.slice(url.indexOf("?") + 1));
}

describe("Screens addressed by query string", () => {
  beforeEach(() => {
    seedSignedInWithContent();
    search.value = new URLSearchParams();
  });

  it("opens the Roadmap the address names", async () => {
    addressed(routes.roadmap(INDEXING_ROADMAP.id));
    renderWithProviders(<RoadmapDetailScreen />);

    expect(
      await screen.findByRole("heading", { name: new RegExp(INDEXING_ROADMAP.title, "i") }),
    ).toBeInTheDocument();
  });

  it("opens the Milestone the address names", async () => {
    addressed(routes.milestone(INDEXING_ROADMAP.id, FIRST_MILESTONE.id));
    renderWithProviders(<MilestoneScreen />);

    expect(
      await screen.findByRole("heading", { name: new RegExp(FIRST_MILESTONE.title, "i") }),
    ).toBeInTheDocument();
  });

  it.each([
    ["the Roadmap", <RoadmapDetailScreen key="roadmap" />],
    ["the Milestone", <MilestoneScreen key="milestone" />],
    ["the Quiz", <QuizScreen key="quiz" />],
  ])("says the address is incomplete rather than opening %s with nothing", async (_name, ui) => {
    renderWithProviders(ui);

    expect(
      await screen.findByRole("heading", { name: /this address is incomplete/i }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /go to your roadmaps/i })).toHaveAttribute(
      "href",
      routes.roadmaps(),
    );
  });

  it("treats a half-complete address as incomplete", async () => {
    // The Milestone reader needs both ids. One of them is not most of the way
    // there — it is a request the API cannot answer.
    search.value = new URLSearchParams({ id: INDEXING_ROADMAP.id });
    renderWithProviders(<MilestoneScreen />);

    expect(
      await screen.findByRole("heading", { name: /this address is incomplete/i }),
    ).toBeInTheDocument();
  });
});
