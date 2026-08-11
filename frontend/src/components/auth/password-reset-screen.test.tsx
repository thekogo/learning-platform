import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { AuthGate } from "./auth-gate";
import { server } from "@/test/setup";
import { renderWithProviders } from "@/test/utils";

/*
 * These tests are written against `<AuthGate>` rather than against
 * `<PasswordResetScreen>` on its own, because the part that matters most
 * happens before the screen exists: a live credential arrives in the URL
 * fragment and has to be off the address bar before anything else runs.
 * Rendering the screen with a token already in a prop would test the easy half.
 */

const ACCESS_TOKEN = "eyJhbGciOiJIUzI1NiJ9.recovery-access-token-not-a-real-jwt.c2ln";
const REFRESH_TOKEN = "zq7x2m9v4kd0-refresh-token";
const NEW_PASSWORD = "a long enough password";

function SignedInArea() {
  return <p>Your study lives here</p>;
}

/** The address Supabase actually drops the Learner on: site root, all fragment. */
function arriveFromRecoveryEmail(accessToken: string = ACCESS_TOKEN): void {
  window.location.hash =
    `#access_token=${accessToken}` +
    "&expires_at=1786000000&expires_in=3600" +
    `&refresh_token=${REFRESH_TOKEN}` +
    "&token_type=bearer&type=recovery";
}

function everythingIn(store: Storage): string {
  const written: string[] = [];
  for (let index = 0; index < store.length; index += 1) {
    const key = store.key(index);
    if (key === null) continue;
    written.push(key, store.getItem(key) ?? "");
  }
  return written.join("\n");
}

/*
 * One log, two sources. Ordering is the whole assertion in the first test, and
 * "the hash is gone by the time we look" would pass even if the token had
 * already been sent somewhere first.
 */
let log: string[];
let realReplaceState: typeof window.history.replaceState;

function noteRequest({ request }: { request: Request }) {
  log.push(`request ${new URL(request.url).pathname}`);
}

beforeEach(() => {
  log = [];
  realReplaceState = window.history.replaceState;
  window.history.replaceState = function replaceState(
    this: History,
    ...args: Parameters<History["replaceState"]>
  ) {
    log.push("fragment stripped");
    return realReplaceState.apply(this, args);
  };
  server.events.on("request:start", noteRequest);
});

afterEach(() => {
  window.history.replaceState = realReplaceState;
  server.events.removeListener("request:start", noteRequest);
});

describe("Password reset from a recovery email", () => {
  it("strips the fragment from the address before it issues a single request", async () => {
    arriveFromRecoveryEmail();
    expect(window.location.hash).toContain(ACCESS_TOKEN);

    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    expect(
      await screen.findByRole("heading", { name: /set a new password/i }),
    ).toBeInTheDocument();

    // The gate reads the session on mount whatever else it shows, so there is a
    // request to be beaten — wait for it before judging the order.
    await waitFor(() => expect(log.some((entry) => entry.startsWith("request"))).toBe(true));

    expect(log[0]).toBe("fragment stripped");
    expect(log.indexOf("fragment stripped")).toBeLessThan(
      log.findIndex((entry) => entry.startsWith("request")),
    );

    // And the end state, which is the easy half.
    expect(window.location.hash).toBe("");
    expect(window.location.href).not.toContain(ACCESS_TOKEN);
    expect(window.location.href).not.toContain(REFRESH_TOKEN);
  });

  it("never writes the access token to storage, a cookie or the address", async () => {
    const user = userEvent.setup();
    arriveFromRecoveryEmail();

    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    await screen.findByRole("heading", { name: /set a new password/i });
    await user.type(screen.getByLabelText(/^new password$/i), NEW_PASSWORD);
    await user.type(screen.getByLabelText(/confirm new password/i), NEW_PASSWORD);
    await user.click(screen.getByRole("button", { name: /set password and sign in/i }));

    // Checked after a completed reset, not just after mount: the token passes
    // through a form and a request in between, and either could have kept it.
    expect(await screen.findByText("Your study lives here")).toBeInTheDocument();

    // Not the new password: the mock backend keeps that in localStorage because
    // localStorage is the only database it has, and what it does with a
    // credential it was legitimately sent is the real backend's problem, not
    // this screen's. The tokens are this screen's problem.
    for (const store of [window.localStorage, window.sessionStorage]) {
      expect(everythingIn(store)).not.toContain(ACCESS_TOKEN);
      expect(everythingIn(store)).not.toContain(REFRESH_TOKEN);
    }
    expect(document.cookie).not.toContain(ACCESS_TOKEN);
    expect(window.location.href).not.toContain(ACCESS_TOKEN);
  });

  it("shows the new-password form in place of the sign-in form", async () => {
    arriveFromRecoveryEmail();

    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    await screen.findByRole("heading", { name: /set a new password/i });

    // Both fields, both passwords, and a stated minimum.
    expect(screen.getByLabelText(/^new password$/i)).toHaveAttribute("type", "password");
    expect(screen.getByLabelText(/confirm new password/i)).toHaveAttribute("type", "password");
    expect(screen.getByText(/at least 8 characters/i)).toBeInTheDocument();

    // Nothing of the sign-in screen is left on the page to be filled in instead.
    expect(screen.queryByLabelText(/email address/i)).not.toBeInTheDocument();
    expect(screen.queryByRole("tab", { name: /create account/i })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^sign in$/i })).not.toBeInTheDocument();
    expect(screen.queryByText("Your study lives here")).not.toBeInTheDocument();
  });

  it("leaves an ordinary anchor fragment alone and shows the sign-in form", async () => {
    window.location.hash = "#getting-started";

    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    expect(await screen.findByRole("button", { name: /^sign in$/i })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: /set a new password/i })).not.toBeInTheDocument();
    expect(window.location.hash).toBe("#getting-started");
    expect(log).not.toContain("fragment stripped");
  });

  it("sends the Learner straight into the app without a second sign-in", async () => {
    const user = userEvent.setup();
    arriveFromRecoveryEmail();

    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    await screen.findByRole("heading", { name: /set a new password/i });
    await user.type(screen.getByLabelText(/^new password$/i), NEW_PASSWORD);
    await user.type(screen.getByLabelText(/confirm new password/i), NEW_PASSWORD);
    await user.click(screen.getByRole("button", { name: /set password and sign in/i }));

    expect(await screen.findByText("Your study lives here")).toBeInTheDocument();

    // They were never asked to sign in with the password they had just set.
    expect(screen.queryByLabelText(/email address/i)).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^sign in$/i })).not.toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  /*
   * The backend changes the password before it tries to open a session, so it
   * can succeed at the first and fail at the second. That is a success, and
   * reporting it as a failure would send the Learner back to a reset link that
   * no longer works — the one thing they must not be told to do.
   */
  it("says the password changed when the reset could not also sign them in", async () => {
    const user = userEvent.setup();
    server.use(
      http.post("/api/auth/reset-password", () =>
        HttpResponse.json({
          learner: {
            id: "0e7d5c40-1111-4c00-a000-000000000001",
            email: "learner@example.com",
            created_at: "2026-08-01T08:00:00Z",
          },
          signed_in: false,
        }),
      ),
    );

    arriveFromRecoveryEmail();
    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    await screen.findByRole("heading", { name: /set a new password/i });
    await user.type(screen.getByLabelText(/^new password$/i), NEW_PASSWORD);
    await user.type(screen.getByLabelText(/confirm new password/i), NEW_PASSWORD);
    await user.click(screen.getByRole("button", { name: /set password and sign in/i }));

    // Told the new password is live, and put on the form that takes it.
    expect(
      await screen.findByText("Password changed. Sign in with your new password to continue."),
    ).toBeInTheDocument();
    expect(screen.getByLabelText(/email address/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^sign in$/i })).toBeInTheDocument();

    // Not reported as a failure, and not half-let into the app.
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.queryByText("Your study lives here")).not.toBeInTheDocument();

    // And above all not sent back to the link, which is spent either way. That
    // advice would be a dead end: the password already changed, so a second
    // visit to the same email can only fail.
    expect(
      screen.queryByRole("heading", { name: /this reset link no longer works/i }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText(/ask the platform owner/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/expired/i)).not.toBeInTheDocument();
  });

  /*
   * The common failure, not an edge case. The token lasts an hour and is
   * retired by the next recovery email, so this is the Learner who read the
   * mail the following morning or was sent two. They cannot ask for a new link
   * themselves in this phase, so the screen has to name who can.
   */
  it("tells the Learner who to ask when the link has expired or been used", async () => {
    const user = userEvent.setup();
    server.use(
      // Exactly what the API answers: 401 with the repo's stable
      // `unauthenticated` code. There is no `invalid_token` to match on.
      http.post("/api/auth/reset-password", () =>
        HttpResponse.json(
          {
            error: {
              code: "unauthenticated",
              message: "That reset token is not valid.",
            },
          },
          { status: 401 },
        ),
      ),
    );

    arriveFromRecoveryEmail();
    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    await screen.findByRole("heading", { name: /set a new password/i });
    await user.type(screen.getByLabelText(/^new password$/i), NEW_PASSWORD);
    await user.type(screen.getByLabelText(/confirm new password/i), NEW_PASSWORD);
    await user.click(screen.getByRole("button", { name: /set password and sign in/i }));

    expect(
      await screen.findByRole("heading", { name: /this reset link no longer works/i }),
    ).toBeInTheDocument();

    // Said plainly, with the one action left open to them.
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent(/your password has not been changed/i);
    expect(alert).toHaveTextContent(/ask the platform owner to send you a new password reset email/i);

    // A form that can never succeed is not left on screen to be retried.
    expect(screen.queryByLabelText(/^new password$/i)).not.toBeInTheDocument();

    // And it is not a dead end: the way back is one click.
    await user.click(screen.getByRole("button", { name: /back to sign in/i }));
    expect(await screen.findByRole("button", { name: /^sign in$/i })).toBeInTheDocument();
  });

  it("refuses to submit when the confirmation does not match", async () => {
    const user = userEvent.setup();
    const attempted = vi.fn();
    server.use(
      http.post("/api/auth/reset-password", () => {
        attempted();
        return new HttpResponse(null, { status: 204 });
      }),
    );

    arriveFromRecoveryEmail();
    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    await screen.findByRole("heading", { name: /set a new password/i });
    await user.type(screen.getByLabelText(/^new password$/i), NEW_PASSWORD);
    await user.type(screen.getByLabelText(/confirm new password/i), "a long enough passwerd");
    await user.click(screen.getByRole("button", { name: /set password and sign in/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent(/do not match/i);

    // Nothing was sent, and neither field was emptied out from under them.
    expect(attempted).not.toHaveBeenCalled();
    expect(log).not.toContain("request /api/auth/reset-password");
    expect(screen.getByLabelText(/^new password$/i)).toHaveValue(NEW_PASSWORD);
    expect(screen.getByRole("button", { name: /set password and sign in/i })).toBeEnabled();
  });

  it("refuses to submit a password shorter than eight characters", async () => {
    const user = userEvent.setup();
    const attempted = vi.fn();
    server.use(
      http.post("/api/auth/reset-password", () => {
        attempted();
        return new HttpResponse(null, { status: 204 });
      }),
    );

    arriveFromRecoveryEmail();
    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    await screen.findByRole("heading", { name: /set a new password/i });
    await user.type(screen.getByLabelText(/^new password$/i), "short");
    await user.type(screen.getByLabelText(/confirm new password/i), "short");
    await user.click(screen.getByRole("button", { name: /set password and sign in/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent(/at least 8 characters/i);
    expect(attempted).not.toHaveBeenCalled();
  });

  /*
   * The API has one code for every refusal that is not a spent link —
   * `bad_request` — so the reason has to come from the server's own message,
   * not from anything this frontend derives. The client's own eight-character
   * check catches the rule they currently share, which leaves this pinning the
   * case that matters: a server rule the client does not know about.
   */
  it("shows the server's own words when it refuses the new password", async () => {
    const user = userEvent.setup();
    server.use(
      http.post("/api/auth/reset-password", () =>
        HttpResponse.json(
          {
            error: {
              code: "bad_request",
              message: "Choose a password of at least 12 characters.",
            },
          },
          { status: 400 },
        ),
      ),
    );

    arriveFromRecoveryEmail();
    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    await screen.findByRole("heading", { name: /set a new password/i });
    await user.type(screen.getByLabelText(/^new password$/i), "password123");
    await user.type(screen.getByLabelText(/confirm new password/i), "password123");
    await user.click(screen.getByRole("button", { name: /set password and sign in/i }));

    // Verbatim, not paraphrased and not replaced by anything code-derived.
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Choose a password of at least 12 characters.",
    );

    // A bad password is not a spent link: the token still works, so the form
    // stays and a second try is worth making.
    expect(screen.getByLabelText(/^new password$/i)).toBeEnabled();
    expect(screen.getByRole("button", { name: /set password and sign in/i })).toBeEnabled();
    expect(
      screen.queryByRole("heading", { name: /this reset link no longer works/i }),
    ).not.toBeInTheDocument();
  });

  it("keeps the form usable when the request cannot reach the server", async () => {
    const user = userEvent.setup();
    server.use(http.post("/api/auth/reset-password", () => HttpResponse.error()));

    arriveFromRecoveryEmail();
    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    await screen.findByRole("heading", { name: /set a new password/i });
    await user.type(screen.getByLabelText(/^new password$/i), NEW_PASSWORD);
    await user.type(screen.getByLabelText(/confirm new password/i), NEW_PASSWORD);
    await user.click(screen.getByRole("button", { name: /set password and sign in/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent(/could not reach the server/i);

    // A network fault says nothing about the link, so nothing is given up on.
    expect(screen.getByRole("button", { name: /set password and sign in/i })).toBeEnabled();
    expect(
      screen.queryByRole("heading", { name: /this reset link no longer works/i }),
    ).not.toBeInTheDocument();
  });
});
