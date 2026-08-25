/**
 * In-browser state for the mock layer.
 *
 * Persisted to localStorage so a reload does not throw away the demo, and shaped
 * to mirror the real thing: an account starts with **no Agent and no Roadmaps**,
 * and content only appears once an Agent has connected and authored it.
 */

import type {
  Confidence,
  Enrollment,
  MarkedAnswer,
  MilestoneProgress,
  MilestoneStatus,
  PublishedVersion,
  Reference,
} from "@/lib/api/types";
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
  /**
   * Published Versions, keyed by Roadmap id — mirrors `published_versions`,
   * collapsed to "the latest one", which is all the mock ever needs: nothing
   * here demonstrates an Enrollment staying pinned to an older Version.
   */
  published: Record<string, PublishedVersion>;
  /**
   * Roadmap ids this account is enrolled in without owning — mirrors an
   * Enrollment whose `published_version_id` is set. `enrollments` alone
   * cannot say this, because the owner's own Roadmap also has one.
   */
  pinned_roadmap_ids: string[];
  /**
   * Editor Mode's revision counter, keyed by Milestone id — mirrors the
   * Draft's `revision` column (ADR-0005). Starts at 1 the first time it is
   * read; only ever bumped by a successful `PUT .../milestones/{mid}`.
   */
  milestone_revisions: Record<string, number>;
  /**
   * Editor Mode's overlay of `title`/`body`/`references` on top of the static
   * fixture in `content.ts`, keyed by Milestone id. Absent means "unedited —
   * read straight from the fixture".
   */
  milestone_edits: Record<string, { title: string; body: string; references: Reference[] }>;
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
    published: {},
    pinned_roadmap_ids: [],
    milestone_revisions: {},
    milestone_edits: {},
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

/* --------------------------------------------------------------- sharing */

let publishCounter = 0;

/** Freezes a new Published Version, replacing whatever the "latest" one was. */
export function publishRoadmap(roadmapId: string, title: string, goal: string): PublishedVersion {
  publishCounter += 1;
  const version: PublishedVersion = {
    id: `pv-${roadmapId.slice(0, 8)}-${publishCounter}`,
    roadmap_id: roadmapId,
    title,
    goal,
    published_at: new Date().toISOString(),
  };
  mutate((draft) => {
    draft.published[roadmapId] = version;
  });
  return version;
}

export function latestPublished(roadmapId: string): PublishedVersion | undefined {
  return db().published[roadmapId];
}

/** True once this account has pinned to a Roadmap it does not own. */
export function isPinned(roadmapId: string): boolean {
  return db().pinned_roadmap_ids.includes(roadmapId);
}

/**
 * The pinned-side counterpart of `enrollmentFor`: creates the Enrollment on
 * first contact — explicit enroll or lazy, the first progress touch — and
 * marks the Roadmap as pinned so it surfaces, unowned, in `GET /api/roadmaps`.
 * Sticky, like every Enrollment: repeat calls return the same one.
 */
export function pinnedEnrollmentFor(roadmapId: string): Enrollment {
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
    if (!draft.pinned_roadmap_ids.includes(roadmapId)) draft.pinned_roadmap_ids.push(roadmapId);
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

/* ------------------------------------------------------------ editor mode */

/** A Milestone starts at revision 1, exactly like a freshly created row. */
export function revisionFor(milestoneId: string): number {
  return db().milestone_revisions[milestoneId] ?? 1;
}

/** The Editor Mode overlay for one Milestone, or undefined if never edited. */
export function milestoneEditFor(
  milestoneId: string,
): { title: string; body: string; references: Reference[] } | undefined {
  return db().milestone_edits[milestoneId];
}

let editedReferenceCounter = 0;

/**
 * Applies a full-body Editor Mode replace and bumps the revision — the mock
 * counterpart of the Agent's `UpdateMilestone` write path (ADR-0006), minus
 * the fork-on-write an Agent's edit would trigger for a non-owner.
 */
export function applyMilestoneEdit(
  milestoneId: string,
  input: { title: string; body: string; references: { url: string; title: string }[] },
): number {
  const references: Reference[] = input.references.map((reference, index) => {
    editedReferenceCounter += 1;
    return {
      id: `ref-edit-${milestoneId.slice(0, 8)}-${editedReferenceCounter}`,
      ordinal: index + 1,
      url: reference.url,
      title: reference.title,
    };
  });

  const nextRevision = revisionFor(milestoneId) + 1;
  mutate((draft) => {
    draft.milestone_edits[milestoneId] = { title: input.title, body: input.body, references };
    draft.milestone_revisions[milestoneId] = nextRevision;
  });
  return nextRevision;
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

/**
 * What finishing a recovery email looks like from the web app's side: the
 * account's password becomes the new one and the browser ends up signed in,
 * exactly as the real endpoint's `lp_session` cookie leaves it.
 *
 * A browser that has never signed up here has no account to change. The demo
 * cannot know which one the email was for, so it adopts the same forgiving rule
 * `signIn` uses and creates it, rather than dead-ending on a link that works.
 */
export function setPasswordAndSignIn(password: string): void {
  const account = db().account;
  if (!account) {
    createAccount(db().learner.email, password);
    return;
  }
  mutate((draft) => {
    draft.account = { email: account.email, password };
    draft.signed_in = true;
    draft.learner.email = account.email;
  });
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
