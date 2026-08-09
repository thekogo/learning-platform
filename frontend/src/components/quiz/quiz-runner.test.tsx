import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { QuizRunner } from "./quiz-runner";
import { server } from "@/test/setup";
import {
  FIRST_MILESTONE,
  INDEXING_ROADMAP,
  renderWithProviders,
  seedSignedInWithContent,
} from "@/test/utils";

/*
 * Milestone 1 of the indexing Roadmap: three multiple-choice questions and one
 * short answer. The strings below are the answer key, and the first assertion
 * in this file is that none of them reaches the DOM before submission.
 */
const CORRECT_CHOICE = "A B-tree index";
const CORRECT_ORDER_BY = "order by title";
const CORRECT_COST = "Slower writes and wasted disk, for no read benefit";
const SHORT_ANSWER = "EXPLAIN ANALYZE";
const AN_EXPLANATION = /B-tree is the default access method/;
const ANOTHER_EXPLANATION = /EXPLAIN ANALYZE runs the query/;

function renderQuiz() {
  return renderWithProviders(
    <QuizRunner roadmapId={INDEXING_ROADMAP.id} milestoneId={FIRST_MILESTONE.id} />,
  );
}

async function answerEverythingCorrectly(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("radio", { name: CORRECT_CHOICE }));
  await user.click(screen.getByRole("radio", { name: CORRECT_ORDER_BY }));
  await user.type(screen.getByLabelText(/Which SQL command shows you the plan/), SHORT_ANSWER);
  await user.click(screen.getByRole("radio", { name: CORRECT_COST }));
}

describe("Quiz", () => {
  beforeEach(() => {
    seedSignedInWithContent();
  });

  it("never shows answer keys or explanations before submission", async () => {
    renderQuiz();

    await screen.findByRole("radio", { name: CORRECT_CHOICE });

    // Explanations belong to the marked Attempt, not the question set.
    expect(screen.queryByText(AN_EXPLANATION)).not.toBeInTheDocument();
    expect(screen.queryByText(ANOTHER_EXPLANATION)).not.toBeInTheDocument();

    // The short answer's accepted answer must not be anywhere on the page —
    // there is no choice list to hide behind.
    expect(screen.queryByText(new RegExp(SHORT_ANSWER, "i"))).not.toBeInTheDocument();

    // Nor may anything be flagged right or wrong yet.
    expect(screen.queryByText("Correct")).not.toBeInTheDocument();
    expect(screen.queryByText("Wrong")).not.toBeInTheDocument();
  });

  it("marks the Attempt on submission and explains what was asked", async () => {
    const user = userEvent.setup();
    renderQuiz();

    await screen.findByRole("radio", { name: CORRECT_CHOICE });
    await answerEverythingCorrectly(user);

    expect(screen.getByText("All questions answered.")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /submit and mark/i }));

    const result = await screen.findByRole("heading", { name: /4 out of 4 correct/i });
    expect(result).toBeInTheDocument();

    // Now — and only now — the explanations are on the page.
    expect(await screen.findByText(AN_EXPLANATION)).toBeInTheDocument();
    expect(screen.getByText(ANOTHER_EXPLANATION)).toBeInTheDocument();
  });

  it("shows which answers were wrong, with the correct answer and an explanation", async () => {
    const user = userEvent.setup();
    renderQuiz();

    await screen.findByRole("radio", { name: "A hash index" });
    await user.click(screen.getByRole("radio", { name: "A hash index" }));
    await user.click(screen.getByRole("button", { name: /submit and mark/i }));

    await screen.findByRole("heading", { name: /0 out of 4 correct/i });

    expect(screen.getAllByText("Wrong")).toHaveLength(4);
    // The correct answer appears only for the questions that were got wrong.
    expect(screen.getAllByText(CORRECT_CHOICE).length).toBeGreaterThan(0);
    expect(screen.getByText(AN_EXPLANATION)).toBeInTheDocument();
    // Unanswered questions are reported as blank rather than silently skipped.
    expect(screen.getAllByText("left blank").length).toBeGreaterThan(0);
  });

  it("warns about unanswered questions instead of blocking submission", async () => {
    const user = userEvent.setup();
    renderQuiz();

    await screen.findByRole("radio", { name: CORRECT_CHOICE });
    expect(screen.getByText(/4 unanswered/)).toBeInTheDocument();

    await user.click(screen.getByRole("radio", { name: CORRECT_CHOICE }));
    expect(await screen.findByText(/3 unanswered/)).toBeInTheDocument();

    expect(screen.getByRole("button", { name: /submit and mark/i })).toBeEnabled();
  });

  describe("retakes", () => {
    it("offers a retake after a perfect Attempt and after a failed one, and keeps both", async () => {
      const user = userEvent.setup();
      renderQuiz();

      await screen.findByRole("radio", { name: CORRECT_CHOICE });
      await answerEverythingCorrectly(user);
      await user.click(screen.getByRole("button", { name: /submit and mark/i }));

      await screen.findByRole("heading", { name: /4 out of 4 correct/i });

      // A pass is not the end of it — retaking is still offered.
      const retake = screen.getByRole("button", { name: /retake the quiz/i });
      expect(retake).toBeInTheDocument();
      await user.click(retake);

      // Back to a blank form, with no answer keys on show again.
      await screen.findByRole("radio", { name: CORRECT_CHOICE });
      expect(screen.queryByText(AN_EXPLANATION)).not.toBeInTheDocument();

      // Now fail it.
      await user.click(screen.getByRole("radio", { name: "A hash index" }));
      await user.click(screen.getByRole("button", { name: /submit and mark/i }));
      await screen.findByRole("heading", { name: /0 out of 4 correct/i });

      // A fail offers a retake too.
      expect(screen.getByRole("button", { name: /retake the quiz/i })).toBeInTheDocument();

      // Both Attempts survive. Neither overwrote the other.
      const history = screen.getByRole("region", { name: /attempt history/i });
      expect(
        await within(history).findByText("Attempt 2", undefined, { timeout: 5000 }),
      ).toBeInTheDocument();
      expect(within(history).getByText("Attempt 1")).toBeInTheDocument();
      expect(within(history).getAllByText("4/4").length).toBeGreaterThan(0);
      expect(within(history).getAllByText("0/4").length).toBeGreaterThan(0);
    });

    it("makes the change between Attempts legible", async () => {
      const user = userEvent.setup();
      renderQuiz();

      await screen.findByRole("radio", { name: CORRECT_CHOICE });
      await user.click(screen.getByRole("radio", { name: "A hash index" }));
      await user.click(screen.getByRole("button", { name: /submit and mark/i }));
      await screen.findByRole("heading", { name: /0 out of 4 correct/i });

      await user.click(screen.getByRole("button", { name: /retake the quiz/i }));
      await screen.findByRole("radio", { name: CORRECT_CHOICE });
      await answerEverythingCorrectly(user);
      await user.click(screen.getByRole("button", { name: /submit and mark/i }));
      await screen.findByRole("heading", { name: /4 out of 4 correct/i });

      const history = screen.getByRole("region", { name: /attempt history/i });
      expect(
        await within(history).findByText("+4 on the last one", undefined, { timeout: 5000 }),
      ).toBeInTheDocument();
      expect(within(history).getByText("+100 points")).toBeInTheDocument();
    });
  });

  describe("reviewing a past Attempt", () => {
    /*
     * The history list carries counts only. Opening an Attempt fetches
     * `GET .../attempts/{aid}`, which is the only way to see which answers were
     * wrong on anything other than the Attempt just submitted.
     */
    it("fetches the detail on demand and shows what was wrong", async () => {
      const user = userEvent.setup();
      renderQuiz();

      await screen.findByRole("radio", { name: CORRECT_CHOICE });
      await user.click(screen.getByRole("radio", { name: "A hash index" }));
      await user.click(screen.getByRole("button", { name: /submit and mark/i }));
      await screen.findByRole("heading", { name: /0 out of 4 correct/i });

      // Start again so the results view is off the screen entirely, leaving the
      // history as the only source of detail.
      await user.click(screen.getByRole("button", { name: /retake the quiz/i }));
      await screen.findByRole("radio", { name: CORRECT_CHOICE });
      expect(screen.queryByText(AN_EXPLANATION)).not.toBeInTheDocument();

      const history = screen.getByRole("region", { name: /attempt history/i });
      const review = await within(history).findByRole("button", { name: /review answers/i });

      // Collapsed, the detail has not been fetched.
      expect(review).toHaveAttribute("aria-expanded", "false");

      await user.click(review);

      expect(await within(history).findByText(AN_EXPLANATION)).toBeInTheDocument();
      expect(within(history).getByText(/Question 1 —/)).toBeInTheDocument();
      expect(within(history).getByText(CORRECT_CHOICE)).toBeInTheDocument();
      expect(within(history).getByText(/4 of 4 questions wrong/)).toBeInTheDocument();
      expect(review).toHaveAttribute("aria-expanded", "true");

      // And it collapses again.
      await user.click(within(history).getByRole("button", { name: /hide answers/i }));
      expect(within(history).queryByText(AN_EXPLANATION)).not.toBeInTheDocument();
    });

    it("reports a failure to load one Attempt without breaking the list", async () => {
      const user = userEvent.setup();
      renderQuiz();

      await screen.findByRole("radio", { name: CORRECT_CHOICE });
      await answerEverythingCorrectly(user);
      await user.click(screen.getByRole("button", { name: /submit and mark/i }));
      await screen.findByRole("heading", { name: /4 out of 4 correct/i });

      server.use(
        http.get("/api/roadmaps/:id/milestones/:mid/attempts/:aid", () =>
          HttpResponse.json(
            { error: { code: "internal", message: "That Attempt could not be read." } },
            { status: 500 },
          ),
        ),
      );

      const history = screen.getByRole("region", { name: /attempt history/i });
      await user.click(await within(history).findByRole("button", { name: /review answers/i }));

      const alert = await within(history).findByRole("alert", undefined, { timeout: 15_000 });
      expect(alert).toHaveTextContent("That Attempt could not be read.");

      // The row itself is still there, with its counts intact.
      expect(within(history).getByText("Attempt 1")).toBeInTheDocument();
    });
  });

  describe("accessibility", () => {
    it("gives every question control a real label", async () => {
      renderQuiz();
      await screen.findByRole("radio", { name: CORRECT_CHOICE });

      // Every choice is reachable by its visible text, not by a test id.
      expect(screen.getAllByRole("radio")).toHaveLength(12);
      // The short-answer field is found by its own prompt.
      expect(screen.getByLabelText(/Which SQL command shows you the plan/)).toHaveAttribute(
        "type",
        "text",
      );
      // Multiple-choice questions are grouped, so a screen reader reads the
      // prompt before the options.
      expect(
        screen.getByRole("group", { name: /What does Postgres give you/ }),
      ).toBeInTheDocument();
    });

    it("lets a keyboard select a choice without a pointer", async () => {
      const user = userEvent.setup();
      renderQuiz();

      const choice = await screen.findByRole("radio", { name: CORRECT_CHOICE });

      choice.focus();
      expect(choice).toHaveFocus();

      await user.keyboard(" ");
      await waitFor(() => expect(choice).toBeChecked());

      // And it can be submitted from the keyboard as well.
      const submit = screen.getByRole("button", { name: /submit and mark/i });
      submit.focus();
      await user.keyboard("{Enter}");

      expect(await screen.findByRole("heading", { name: /out of 4 correct/i })).toBeInTheDocument();
    });
  });
});
