import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { describe, expect, it, vi } from "vitest";

import { AuthGate } from "./auth-gate";
import { AppShell } from "@/components/app-shell";
import { RoadmapList } from "@/components/roadmaps/roadmap-list";
import { server } from "@/test/setup";
import {
  TEST_EMAIL,
  TEST_PASSWORD,
  renderWithProviders,
  seedSignedInWithContent,
} from "@/test/utils";

vi.mock("next/navigation", () => ({
  usePathname: () => "/roadmaps",
}));

function SignedInArea() {
  return <p>Your study lives here</p>;
}

describe("Auth gate", () => {
  it("shows the sign-in screen when there is no session", async () => {
    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    expect(await screen.findByRole("button", { name: /^sign in$/i })).toBeInTheDocument();
    expect(screen.queryByText("Your study lives here")).not.toBeInTheDocument();

    // Real labels, not placeholders standing in for them.
    expect(screen.getByLabelText(/email address/i)).toHaveAttribute("type", "email");
    expect(screen.getByLabelText(/^password$/i)).toHaveAttribute("type", "password");
  });

  it("signs in, shows the app, and signs back out", async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <AuthGate>
        <AppShell>
          <SignedInArea />
        </AppShell>
      </AuthGate>,
    );

    await screen.findByRole("button", { name: /^sign in$/i });

    await user.type(screen.getByLabelText(/email address/i), TEST_EMAIL);
    await user.type(screen.getByLabelText(/^password$/i), TEST_PASSWORD);
    await user.click(screen.getByRole("button", { name: /^sign in$/i }));

    expect(await screen.findByText("Your study lives here")).toBeInTheDocument();
    expect(await screen.findByText(TEST_EMAIL)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /sign out/i }));

    expect(await screen.findByRole("button", { name: /^sign in$/i })).toBeInTheDocument();
    expect(screen.queryByText("Your study lives here")).not.toBeInTheDocument();
  });

  it("reports bad credentials without leaving the form", async () => {
    const user = userEvent.setup();
    seedSignedInWithContent();
    server.use(
      http.post("/api/auth/login", () =>
        HttpResponse.json(
          {
            error: {
              code: "invalid_credentials",
              message: "That email and password do not match an account.",
            },
          },
          { status: 401 },
        ),
      ),
      http.get("/api/auth/session", () =>
        HttpResponse.json(
          { error: { code: "unauthenticated", message: "Sign in to continue." } },
          { status: 401 },
        ),
      ),
    );

    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    await screen.findByRole("button", { name: /^sign in$/i });
    await user.type(screen.getByLabelText(/email address/i), TEST_EMAIL);
    await user.type(screen.getByLabelText(/^password$/i), "wrong password");
    await user.click(screen.getByRole("button", { name: /^sign in$/i }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("That email and password do not match an account.");
    expect(screen.getByLabelText(/email address/i)).toHaveValue(TEST_EMAIL);
  });

  /*
   * The likely path in production, not an edge case: Supabase confirms email
   * addresses by default, so signup succeeds without establishing a session and
   * `signed_in` comes back false. The Learner must be told plainly, and must not
   * be half-let into the app.
   */
  it("keeps the Learner signed out when signup does not establish a session", async () => {
    const user = userEvent.setup();
    server.use(
      http.post("/api/auth/signup", () =>
        HttpResponse.json(
          {
            learner: {
              id: "0e7d5c40-1111-4c00-a000-000000000001",
              email: "new@example.com",
              created_at: "2026-08-10T00:00:00Z",
            },
            signed_in: false,
          },
          { status: 201 },
        ),
      ),
    );

    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    await screen.findByRole("button", { name: /^sign in$/i });
    await user.click(screen.getByRole("tab", { name: /create account/i }));

    await user.type(screen.getByLabelText(/email address/i), "new@example.com");
    await user.type(screen.getByLabelText(/^password$/i), "a long enough password");
    await user.click(screen.getByRole("button", { name: /create account/i }));

    // Told what happened and what to do next.
    expect(await screen.findByText("Account created. Sign in to continue.")).toBeInTheDocument();

    // Still outside the app — no half-entry.
    expect(screen.queryByText("Your study lives here")).not.toBeInTheDocument();
    expect(screen.getByRole("tab", { name: /sign in/i })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("button", { name: /^sign in$/i })).toBeInTheDocument();

    // Put on the login tab with the email kept and the password cleared.
    expect(screen.getByLabelText(/email address/i)).toHaveValue("new@example.com");
    expect(screen.getByLabelText(/^password$/i)).toHaveValue("");

    // Nothing was reported as an error — the account really was created.
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    // And it is not a dead end: signing in from here gets them in.
    await user.type(screen.getByLabelText(/^password$/i), "a long enough password");
    await user.click(screen.getByRole("button", { name: /^sign in$/i }));
    expect(await screen.findByText("Your study lives here")).toBeInTheDocument();
  });

  it("creates an account from the same screen", async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    await screen.findByRole("button", { name: /^sign in$/i });
    await user.click(screen.getByRole("tab", { name: /create account/i }));

    await user.type(screen.getByLabelText(/email address/i), "new@example.com");
    await user.type(screen.getByLabelText(/^password$/i), "a long enough password");
    await user.click(screen.getByRole("button", { name: /create account/i }));

    expect(await screen.findByText("Your study lives here")).toBeInTheDocument();
  });

  /*
   * A 401 from any endpoint means the lp_session cookie is gone. There is no
   * route guard — the session query is the single source of truth, so a 401
   * anywhere collapses the app back to sign-in.
   */
  it("routes to sign-in when any endpoint answers 401", async () => {
    seedSignedInWithContent();
    server.use(
      http.get("/api/roadmaps", () =>
        HttpResponse.json(
          { error: { code: "unauthenticated", message: "Sign in to continue." } },
          { status: 401 },
        ),
      ),
    );

    renderWithProviders(
      <AuthGate>
        <RoadmapList />
      </AuthGate>,
    );

    // It starts signed in — the session endpoint is still happy.
    await screen.findByText("Loading your Roadmaps");

    // Then the 401 from the data endpoint takes over.
    await waitFor(
      () => expect(screen.getByRole("button", { name: /^sign in$/i })).toBeInTheDocument(),
      { timeout: 10_000 },
    );
    expect(screen.queryByText("Loading your Roadmaps")).not.toBeInTheDocument();
  });

  it("surfaces a broken backend as an error rather than as being signed out", async () => {
    server.use(
      http.get("/api/auth/session", () =>
        HttpResponse.json(
          { error: { code: "internal", message: "Session store unavailable." } },
          { status: 500 },
        ),
      ),
    );

    renderWithProviders(
      <AuthGate>
        <SignedInArea />
      </AuthGate>,
    );

    const alert = await screen.findByRole("alert", undefined, { timeout: 15_000 });
    expect(alert).toHaveTextContent(/could not reach the platform/i);
    expect(screen.queryByRole("button", { name: /^sign in$/i })).not.toBeInTheDocument();
  });
});
