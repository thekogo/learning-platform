import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import { routes } from "@/lib/routes";
import { MilestoneReader } from "./milestone-reader";
import {
  FIRST_MILESTONE,
  INDEXING_ROADMAP,
  LAST_MILESTONE,
  renderWithProviders,
  seedSignedInWithContent,
} from "@/test/utils";

function renderReader(milestoneId: string) {
  return renderWithProviders(
    <MilestoneReader roadmapId={INDEXING_ROADMAP.id} milestoneId={milestoneId} />,
  );
}

describe("Milestone reader", () => {
  beforeEach(() => {
    seedSignedInWithContent();
  });

  it("renders the material and every Reference it cites", async () => {
    renderReader(FIRST_MILESTONE.id);

    expect(await screen.findByRole("heading", { name: FIRST_MILESTONE.title })).toBeInTheDocument();

    // Markdown is rendered, not printed as source.
    expect(screen.getByRole("heading", { name: "The default: a B-tree" })).toBeInTheDocument();
    expect(screen.getByRole("table")).toBeInTheDocument();

    const references = screen.getByRole("region", { name: /references/i });
    expect(references).toBeInTheDocument();
    for (const reference of FIRST_MILESTONE.references) {
      expect(screen.getByRole("link", { name: new RegExp(reference.title) })).toHaveAttribute(
        "href",
        reference.url,
      );
    }
  });

  describe("Confidence", () => {
    it("is settable 1-5, saved through the API, and read back from it", async () => {
      const user = userEvent.setup();
      const first = renderReader(FIRST_MILESTONE.id);

      await screen.findByRole("heading", { name: FIRST_MILESTONE.title });

      const group = screen.getByRole("group", { name: /how well did you understand this/i });
      expect(group).toBeInTheDocument();
      expect(screen.getByText("Not rated yet.")).toBeInTheDocument();

      // All five ratings are offered.
      expect(screen.getAllByRole("radio")).toHaveLength(5);

      const three = screen.getByRole("radio", { name: /Getting there/ });
      await user.click(three);

      expect(await screen.findByText("Saved")).toBeInTheDocument();
      await waitFor(() => expect(three).toBeChecked());

      // Remount with a cold cache: whatever shows now came back from the API.
      first.unmount();
      renderReader(FIRST_MILESTONE.id);

      await screen.findByRole("heading", { name: FIRST_MILESTONE.title });
      await waitFor(() =>
        expect(screen.getByRole("radio", { name: /Getting there/ })).toBeChecked(),
      );
      expect(screen.queryByText("Not rated yet.")).not.toBeInTheDocument();
    });

    it("is operable from the keyboard", async () => {
      const user = userEvent.setup();
      renderReader(FIRST_MILESTONE.id);

      await screen.findByRole("heading", { name: FIRST_MILESTONE.title });

      const five = screen.getByRole("radio", { name: /I could teach this/ });
      five.focus();
      expect(five).toHaveFocus();

      await user.keyboard(" ");
      await waitFor(() => expect(five).toBeChecked());
    });
  });

  describe("completion", () => {
    it("marks a Milestone done and lets it be un-done", async () => {
      const user = userEvent.setup();
      renderReader(FIRST_MILESTONE.id);

      await screen.findByRole("heading", { name: FIRST_MILESTONE.title });

      const markDone = screen.getByRole("button", { name: /mark as done/i });
      expect(markDone).toHaveAttribute("aria-pressed", "false");

      await user.click(markDone);

      // The badge in the header only appears once the server has confirmed it,
      // so waiting for that is waiting for a real round trip.
      expect(await screen.findByText("Done", undefined, { timeout: 5000 })).toBeInTheDocument();
      expect(screen.getByRole("button", { name: /✓ done/i })).toHaveAttribute(
        "aria-pressed",
        "true",
      );

      await user.click(screen.getByRole("button", { name: /✓ done/i }));
      await waitFor(() => expect(screen.queryByText("Done")).not.toBeInTheDocument(), {
        timeout: 5000,
      });
      expect(screen.getByRole("button", { name: /mark as done/i })).toHaveAttribute(
        "aria-pressed",
        "false",
      );
    });
  });

  describe("Milestone order", () => {
    /*
     * Order is a suggestion and nothing is locked (Q23). The easiest way to
     * regress this is to turn the Roadmap into a stepper, so it is asserted
     * from the reader's side too: the last Milestone opens fully while the
     * first has never been touched.
     */
    it("opens the last Milestone while the first is untouched", async () => {
      renderReader(LAST_MILESTONE.id);

      expect(await screen.findByRole("heading", { name: LAST_MILESTONE.title })).toBeInTheDocument();

      // Its material is really there, not a "complete the earlier ones" notice.
      expect(
        screen.getByRole("heading", { name: "1. Find out what is slow" }),
      ).toBeInTheDocument();

      // And its controls are live.
      expect(screen.getByRole("button", { name: /mark as done/i })).toBeEnabled();
      expect(screen.getAllByRole("radio")).toHaveLength(5);
      expect(screen.queryByText(/locked/i)).not.toBeInTheDocument();
    });
  });

  describe("failure", () => {
    it("explains a missing Milestone instead of showing a blank page", async () => {
      renderReader("00000000-0000-4000-8000-00000000dead");

      expect(
        await screen.findByRole("heading", { name: /that Milestone is not here/i }),
      ).toBeInTheDocument();
      expect(screen.getByRole("link", { name: /back to the roadmap/i })).toHaveAttribute(
        "href",
        routes.roadmap(INDEXING_ROADMAP.id),
      );
    });
  });
});
