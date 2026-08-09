/**
 * In-browser state for the mock layer.
 *
 * Persisted to localStorage so a reload does not throw away the demo, and shaped
 * to mirror the real thing: an account starts with **no Agent and no Roadmaps**,
 * and content only appears once an Agent has connected and authored it.
 */

import type { Confidence, Enrollment, MarkedAnswer, MilestoneProgress, MilestoneStatus } from "@/lib/api/types";
import { MOCK_ROADMAPS } from "./content";

const STORAGE_KEY = "learning-platform.mock-state.v1";

export interface MockAttempt {
  attempt_id: string;
  roadmap_id: string;
  milestone_id: string;
  correct_count: number;
  question_count: number;
  submitted_at: string;
  answers: MarkedAnswer[];
}

export interface MockState {
  learner: {
    id: string;
    email: string;
    created_at: string;
  };
  /**
   * Stands in for `web_sessions` plus the identity provider. The real thing is
   * an `HttpOnly` cookie the browser cannot read, so nothing in the app may
   * consult this — only the mock handlers do.
   */
  account: { email: string; password: string } | null;
  signed_in: boolean;
  connection: {
    connected: boolean;
    last_seen_at: string | null;
    client_name: string | null;
  };
  /** True once an Agent has authored material. Before that the account is empty. */
  content_authored: boolean;
  /** Soft deletes, keyed by Roadmap id — mirrors `roadmaps.deleted_at`. */
  deleted_roadmaps: Record<string, string>;
  enrollments: Record<string, Enrollment>;
  progress: Record<string, MilestoneProgress>;
  attempts: MockAttempt[];
}

function initialState(): MockState {
  return {
    learner: {
      id: "0e7d5c40-1111-4c00-a000-000000000001",
      email: "learner@example.com",
      created_at: "2026-08-01T08:00:00Z",
    },
    account: null,
    signed_in: false,
    connection: { connected: false, last_seen_at: null, client_name: null },
    content_authored: false,
    deleted_roadmaps: {},
    enrollments: {},
    progress: {},
    attempts: [],
  };
}

let state: MockState = initialState();
let loaded = false;

function load(): void {
  if (loaded || typeof window === "undefined") return;
  loaded = true;
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (raw) state = { ...initialState(), ...(JSON.parse(raw) as MockState) };
  } catch {
    // A corrupt blob is not worth crashing a demo over.
    state = initialState();
  }
}

function persist(): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
  } catch {
    // Private mode, quota — the demo still works, it just will not survive a reload.
  }
}

export function db(): MockState {
  load();
  return state;
}

export function mutate(change: (draft: MockState) => void): void {
  load();
  change(state);
  persist();
}

/* ---------------------------------------------------------------- helpers */

export const DEFAULT_PROGRESS: MilestoneProgress = {
  status: "not_started",
  confidence: null,
  completed_at: null,
};

export function progressFor(milestoneId: string): MilestoneProgress {
  return db().progress[milestoneId] ?? DEFAULT_PROGRESS;
}

export function setProgress(
  milestoneId: string,
  status: MilestoneStatus,
  confidence: Confidence | null,
): MilestoneProgress {
  const next: MilestoneProgress = {
    status,
    confidence,
    completed_at:
      status === "done"
        ? (db().progress[milestoneId]?.completed_at ?? new Date().toISOString())
        : null,
  };
  mutate((draft) => {
    draft.progress[milestoneId] = next;
  });
  return next;
}

export function enrollmentFor(roadmapId: string): Enrollment {
  const existing = db().enrollments[roadmapId];
  if (existing) return existing;

  const created: Enrollment = {
    id: `enr-${roadmapId.slice(0, 8)}`,
    roadmap_id: roadmapId,
    started_at: new Date().toISOString(),
    last_reset_at: null,
  };
  mutate((draft) => {
    draft.enrollments[roadmapId] = created;
  });
  return created;
}

/** Sets `deleted_at`. The row survives, so Enrollments and Attempts do too. */
export function softDeleteRoadmap(roadmapId: string): void {
  mutate((draft) => {
    draft.deleted_roadmaps[roadmapId] ??= new Date().toISOString();
  });
}

export function isDeleted(roadmapId: string): boolean {
  return Boolean(db().deleted_roadmaps[roadmapId]);
}

export function attemptsFor(roadmapId: string, milestoneId: string): MockAttempt[] {
  return db()
    .attempts.filter(
      (attempt) => attempt.roadmap_id === roadmapId && attempt.milestone_id === milestoneId,
    )
    .sort((a, b) => b.submitted_at.localeCompare(a.submitted_at));
}

export function findAttempt(
  roadmapId: string,
  milestoneId: string,
  attemptId: string,
): MockAttempt | undefined {
  return attemptsFor(roadmapId, milestoneId).find(
    (attempt) => attempt.attempt_id === attemptId,
  );
}

/* ------------------------------------------------------- demo transitions */

/**
 * What an Agent connecting for the first time looks like from the web app's
 * side: a live connection, and then material appearing in the account.
 */
export function simulateAgentConnected(clientName: string): void {
  mutate((draft) => {
    draft.connection = {
      connected: true,
      last_seen_at: new Date().toISOString(),
      client_name: clientName,
    };
    draft.content_authored = true;
    for (const roadmap of MOCK_ROADMAPS) {
      draft.enrollments[roadmap.id] ??= {
        id: `enr-${roadmap.id.slice(0, 8)}`,
        roadmap_id: roadmap.id,
        started_at: new Date().toISOString(),
        last_reset_at: null,
      };
    }
  });
}

export function resetDemo(): void {
  const signedInAs = db().account;
  state = { ...initialState(), account: signedInAs, signed_in: Boolean(signedInAs) };
  if (signedInAs) state.learner.email = signedInAs.email;
  loaded = true;
  persist();
}

/** Back to a browser that has never seen this app. Used by the test suite. */
export function hardReset(): void {
  state = initialState();
  loaded = true;
  if (typeof window !== "undefined") {
    try {
      window.localStorage.removeItem(STORAGE_KEY);
    } catch {
      // Nothing to clear.
    }
  }
}

/* ------------------------------------------------------------------- auth */

/** A brand-new account: signed in, no Agent, no material. */
export function createAccount(email: string, password: string): void {
  state = initialState();
  loaded = true;
  state.account = { email, password };
  state.signed_in = true;
  state.learner.email = email;
  state.learner.created_at = new Date().toISOString();
  persist();
}

export function signIn(email: string, password: string): boolean {
  const account = db().account;
  // No account yet in this browser: treat the first sign-in as registration,
  // so the demo does not dead-end on a login screen with no way past it.
  if (!account) {
    createAccount(email, password);
    return true;
  }
  if (account.email.toLowerCase() !== email.toLowerCase() || account.password !== password) {
    return false;
  }
  mutate((draft) => {
    draft.signed_in = true;
    draft.learner.email = account.email;
  });
  return true;
}

export function signOut(): void {
  mutate((draft) => {
    draft.signed_in = false;
  });
}

export function currentLearner() {
  const state_ = db();
  return {
    id: state_.learner.id,
    email: state_.learner.email,
    created_at: state_.learner.created_at,
  };
}
