import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ConsentScreen } from "./consent-screen";
import { MOCK_AUTHORIZATIONS } from "@/mocks/authorizations";
import { server } from "@/test/setup";
import { renderWithProviders, seedSignedInEmpty } from "@/test/utils";

const [WITH_SCOPES, NO_SCOPES, ALREADY_APPROVED] = MOCK_AUTHORIZATIONS;
const UNKNOWN_ID = "zzzz1111aaaa2222bbbb3333cccc4444";

/*
 * Approving or denying ends by leaving this app for the Agent's redirect_uri,
 * which jsdom does not implement and will not let anyone spy on. Replacing the
 * whole `location` object is the only way to see where the browser was sent —
 * and where it was sent is the behaviour these tests care about.
 */
let sentTo: ReturnType<typeof vi.fn>;
let realLocation: Location;

beforeEach(() => {
  realLocation = window.location;
  sentTo = vi.fn();
  Object.defineProperty(window, "location", {
    configurable: true,
    writable: true,
    value: {
      ...realLocation,
      href: realLocation.href,
      origin: realLocation.origin,
      assign: sentTo,
    },
  });
});

afterEach(() => {
  Object.defineProperty(window, "location", {
    configurable: true,
    writable: true,
    value: realLocation,
  });
});

/*
 * This is the only screen where a Learner hands an Agent the ability to act as
 * them, so these tests hold it to reading like a decision: it must say what is
 * asking, where it will send them, and what approving really costs — and it
 * must never leave someone stuck on a blank page holding a URL that looks like
 * ours.
 */
describe("Agent consent screen", () => {
  it("shows what is asking, where it will send you, and what it asked for", async () => {
    seedSignedInEmpty();
    renderWithProviders(<ConsentScreen authorizationId={WITH_SCOPES.authorization_id} />);

    expect(
      await screen.findByRole("heading", { name: /allow Claude Code to act as you\?/i }),
    ).toBeInTheDocument();

    expect(screen.getByText("What is asking")).toBeInTheDocument();
    expect(screen.getByText(WITH_SCOPES.redirect_uri)).toBeInTheDocument();

    // Every scope the Agent asked for, verbatim — nothing summarised away.
    for (const scope of WITH_SCOPES.scopes) {
      expect(screen.getByText(scope)).toBeInTheDocument();
    }

    // And an honest account of what approving actually grants.
    expect(
      screen.getByText(/can read and write your Roadmaps, Milestones and Quizzes/i),
    ).toBeInTheDocument();
    expect(screen.getByText(/every Attempt, every score and every Confidence rating/i)).toBeInTheDocument();
    expect(screen.getByText(/acts as you/i)).toBeInTheDocument();

    expect(screen.getByRole("button", { name: /approve/i })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /deny/i })).toBeInTheDocument();
    expect(sentTo).not.toHaveBeenCalled();
  });

  it("says plainly that nothing specific was asked for when there are no scopes", async () => {
    seedSignedInEmpty();
    renderWithProviders(<ConsentScreen authorizationId={NO_SCOPES.authorization_id} />);

    await screen.findByRole("heading", { name: /allow Cursor to act as you\?/i });

    expect(screen.getByText(/no specific permissions were requested/i)).toBeInTheDocument();
    // It must not read as though asking for nothing means getting nothing.
    expect(screen.getByText(/does not narrow what Cursor can do/i)).toBeInTheDocument();

    // No empty list is rendered in place of the permissions: the only list on
    // the page is the one spelling out what approving means.
    expect(screen.getAllByRole("list")).toHaveLength(1);

    // The decision is still on offer.
    expect(screen.getByRole("button", { name: /approve/i })).toBeInTheDocument();
  });

  it("approves, then sends the browser back to the Agent", async () => {
    const user = userEvent.setup();
    seedSignedInEmpty();
    renderWithProviders(<ConsentScreen authorizationId={WITH_SCOPES.authorization_id} />);

    await screen.findByRole("heading", { name: /allow Claude Code to act as you\?/i });
    await user.click(screen.getByRole("button", { name: /approve/i }));

    expect(
      await screen.findByRole("heading", { name: /approved\. sending you back to Claude Code/i }),
    ).toBeInTheDocument();

    await waitFor(() => expect(sentTo).toHaveBeenCalledTimes(1));
    const destination = new URL(sentTo.mock.calls[0][0] as string);
    expect(destination.origin + destination.pathname).toBe(WITH_SCOPES.redirect_uri);
    expect(destination.searchParams.get("code")).toBeTruthy();
    expect(destination.searchParams.get("error")).toBeNull();

    // Nothing is left to press: the decision has been made.
    expect(screen.queryByRole("button", { name: /approve/i })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /deny/i })).not.toBeInTheDocument();
  });

  it("treats denying as a normal answer and sends the browser back too", async () => {
    const user = userEvent.setup();
    seedSignedInEmpty();
    renderWithProviders(<ConsentScreen authorizationId={WITH_SCOPES.authorization_id} />);

    await screen.findByRole("heading", { name: /allow Claude Code to act as you\?/i });
    await user.click(screen.getByRole("button", { name: /deny/i }));

    expect(
      await screen.findByRole("heading", { name: /denied\. sending you back to Claude Code/i }),
    ).toBeInTheDocument();
    expect(screen.getByText(/nothing was granted/i)).toBeInTheDocument();

    // A denial is an outcome, not a failure — nothing is reported as an error.
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    await waitFor(() => expect(sentTo).toHaveBeenCalledTimes(1));
    const destination = new URL(sentTo.mock.calls[0][0] as string);
    expect(destination.searchParams.get("error")).toBe("access_denied");
  });

  it("does not ask again when the Agent was already approved", async () => {
    seedSignedInEmpty();
    renderWithProviders(<ConsentScreen authorizationId={ALREADY_APPROVED.authorization_id} />);

    expect(
      await screen.findByRole("heading", { name: /you have already approved Claude Desktop/i }),
    ).toBeInTheDocument();

    await waitFor(() => expect(sentTo).toHaveBeenCalledWith(ALREADY_APPROVED.redirect_url));

    // No decision was ever put to the Learner.
    expect(screen.queryByRole("button", { name: /approve/i })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /deny/i })).not.toBeInTheDocument();
  });

  it("explains itself when the address carries no authorization_id", async () => {
    seedSignedInEmpty();
    renderWithProviders(<ConsentScreen authorizationId={null} />);

    expect(
      await screen.findByRole("heading", { name: /there is no request to approve here/i }),
    ).toBeInTheDocument();
    expect(screen.getByText(/carries no authorization_id/i)).toBeInTheDocument();
    expect(screen.getByText(/start from your Agent rather than from here/i)).toBeInTheDocument();

    // Not a dead end.
    expect(screen.getByRole("link", { name: /connect your Agent/i })).toHaveAttribute(
      "href",
      "/connect",
    );
    expect(sentTo).not.toHaveBeenCalled();
  });

  // Not "is not a UUID": the provider mints base32, so the only thing worth
  // refusing here is something that could not be an id in a URL at all.
  it("explains itself when the authorization_id is not an id at all", async () => {
    seedSignedInEmpty();
    renderWithProviders(<ConsentScreen authorizationId="../../logout?x=1" />);

    expect(
      await screen.findByRole("heading", { name: /there is no request to approve here/i }),
    ).toBeInTheDocument();
    expect(screen.getByText(/is not a valid id/i)).toBeInTheDocument();
  });

  it("says the request has expired when the platform does not know it", async () => {
    seedSignedInEmpty();
    renderWithProviders(<ConsentScreen authorizationId={UNKNOWN_ID} />);

    expect(
      await screen.findByRole("heading", { name: /this request is no longer valid/i }),
    ).toBeInTheDocument();
    expect(screen.getByText(/expired or has already been answered/i)).toBeInTheDocument();
    expect(screen.getByText(/nothing was granted/i)).toBeInTheDocument();

    expect(screen.queryByRole("button", { name: /approve/i })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: /connect your Agent/i })).toBeInTheDocument();
  });

  it("keeps the decision on offer when sending it fails", async () => {
    const user = userEvent.setup();
    seedSignedInEmpty();
    server.use(
      http.post("/api/oauth/authorization/decision", () =>
        HttpResponse.json(
          { error: { code: "internal", message: "The authorization server is unreachable." } },
          { status: 502 },
        ),
      ),
    );

    renderWithProviders(<ConsentScreen authorizationId={WITH_SCOPES.authorization_id} />);

    await screen.findByRole("heading", { name: /allow Claude Code to act as you\?/i });
    await user.click(screen.getByRole("button", { name: /approve/i }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("The authorization server is unreachable.");
    expect(alert).toHaveTextContent(/nothing was granted/i);

    // The browser stayed here, and both answers are still available.
    expect(sentTo).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: /approve/i })).toBeEnabled();
    expect(screen.getByRole("button", { name: /deny/i })).toBeEnabled();
  });

  it("offers a retry when the request itself cannot be loaded", async () => {
    seedSignedInEmpty();
    server.use(
      http.get("/api/oauth/authorization", () =>
        HttpResponse.json(
          { error: { code: "internal", message: "Upstream is down." } },
          { status: 500 },
        ),
      ),
    );

    renderWithProviders(<ConsentScreen authorizationId={WITH_SCOPES.authorization_id} />);

    const alert = await screen.findByRole("alert", undefined, { timeout: 15_000 });
    expect(alert).toHaveTextContent(/could not load this request/i);
    expect(alert).toHaveTextContent("Upstream is down.");
    expect(alert).toHaveTextContent(/nothing has been granted/i);
    expect(screen.getByRole("button", { name: /try again/i })).toBeInTheDocument();
  });
});
