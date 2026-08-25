/**
 * Wire types for the Go API, `snake_case` exactly as sent.
 *
 * Source of truth: docs/api-contract.md. These types are canonical — the
 * contract was updated to match them and the backend builds against them, so a
 * change here is a change to the contract and needs agreeing on both sides.
 *
 * Rulings worth keeping in view while reading:
 *
 *   * Scores are counts of correct answers. Never percentages.
 *   * `correct_answer` is text — a choice's `body`, never its id.
 *   * `GET /api/me` no longer exists; `GET /api/auth/session` replaced it.
 *   * Per-question detail for a past Attempt comes from
 *     `GET .../attempts/{aid}`, not from the history list.
 */

export type Uuid = string;
/** RFC 3339 UTC. */
export type Timestamp = string;

/* ------------------------------------------------------------------ errors */

export interface ApiErrorBody {
  error: {
    /** Stable machine string. */
    code: string;
    /** For humans. */
    message: string;
  };
}

/* --------------------------------------------------------------------- auth */

/**
 * `POST /api/auth/signup` and `POST /api/auth/login`. Phase 1 is email and
 * password only — no verification, no social sign-in.
 *
 * There is a password reset, but it is not a form a Learner can reach: the
 * platform owner sends the recovery email, and its link is what opens the
 * screen. See `PasswordResetInput`.
 */
export interface Credentials {
  email: string;
  password: string;
}

/**
 * `POST /api/auth/reset-password` — the second half of a recovery email.
 *
 * `access_token` is the short-lived JWT Supabase leaves in the URL fragment
 * when it redirects the Learner back to the site root. It travels in the body
 * rather than in an `Authorization` header, because this frontend has none
 * (ADR-0004): the call goes through the same client as every other, with the
 * same `credentials: "include"`, and the response is what sets `lp_session`.
 *
 * The refresh token that arrives beside it in the fragment is never read, never
 * stored and never sent. Neither token is written to storage of any kind.
 */
export interface PasswordResetInput {
  access_token: string;
  password: string;
}

/**
 * `POST /api/auth/reset-password` — the same shape as `SignupResult`, and
 * deliberately its own type, because `signed_in` means something different.
 *
 * A completed reset normally sets `lp_session` and `signed_in` is true, which
 * is what lets the Learner straight into the app with no second sign-in. False
 * does **not** mean the reset failed: the backend changes the password first
 * and only then tries to open a session, so false means the password is
 * genuinely the new one and the provider would not sign them in — every session
 * the account had, this browser's included, has just been revoked. The only
 * honest thing to do then is say so and offer the sign-in form.
 */
export interface PasswordResetResult {
  learner: Learner;
  signed_in: boolean;
}

/**
 * `GET /api/auth/session` and `POST /api/auth/login` — the current Learner, or
 * 401. This is the only "who am I" endpoint; `/api/me` was removed as a
 * duplicate of it.
 */
export interface Learner {
  id: Uuid;
  email: string | null;
  created_at: Timestamp;
}

/**
 * `POST /api/auth/signup`.
 *
 * Signup does not always establish a session — `signed_in` says whether it did,
 * and the UI must not assume. When it is false the Learner has an account but
 * still has to sign in.
 */
export interface SignupResult {
  learner: Learner;
  signed_in: boolean;
}

/* ---------------------------------------------------- agent authorization */

/**
 * `GET /api/oauth/authorization?authorization_id=…` — the consent screen.
 *
 * Supabase's OAuth server has no consent UI of its own: it validates the
 * Agent's request and redirects the Learner here with an `authorization_id`.
 * The Go backend looks it up with the Learner's own token, so this is a session
 * route like the rest of `/api` — there is no `supabase-js` in this frontend
 * and no Supabase session in the browser (ADR-0004).
 *
 * `scopes` is Supabase's space-separated `scope` string split on spaces. It may
 * be empty, and the screen says so rather than implying full access.
 *
 * `already_approved` means this Learner has consented to this client before:
 * there is nothing to ask, and `redirect_url` is where the browser goes.
 */
export interface AuthorizationRequest {
  authorization_id: Uuid;
  client_name: string;
  redirect_uri: string;
  scopes: string[];
  already_approved: boolean;
  /** Present when `already_approved` is true. Null while a decision is owed. */
  redirect_url: string | null;
}

/** Denial is a normal outcome, not an error — both answers end in a redirect. */
export type AuthorizationDecision = "approve" | "deny";

/** The body of `POST /api/oauth/authorization/decision`. */
export interface AuthorizationDecisionInput {
  authorization_id: Uuid;
  decision: AuthorizationDecision;
}

/**
 * `POST /api/oauth/authorization/decision`.
 *
 * The URL belongs to the Agent, not to this app, so the browser is sent there
 * with `window.location.assign` rather than by the Next.js router. A denial
 * carries `error=access_denied` on the same field; the frontend does not read
 * it, it only follows it.
 */
export interface AuthorizationDecisionResult {
  redirect_url: string;
}

/* ------------------------------------------------------------------ learner */

/** `GET /api/connection-status`. */
export interface ConnectionStatus {
  connected: boolean;
  last_seen_at: Timestamp | null;
  client_name: string | null;
}

/* ------------------------------------------------------------------ progress */

export type MilestoneStatus = "not_started" | "in_progress" | "done";

export const MILESTONE_STATUSES: readonly MilestoneStatus[] = [
  "not_started",
  "in_progress",
  "done",
];

/** Self-reported 1-5. Null means not yet rated. Never inferred by the platform. */
export type Confidence = 1 | 2 | 3 | 4 | 5;

export interface MilestoneProgress {
  status: MilestoneStatus;
  confidence: Confidence | null;
  completed_at: Timestamp | null;
}

/** What `PUT .../progress` accepts. The contract states `{status, confidence}`. */
export interface MilestoneProgressInput {
  status: MilestoneStatus;
  confidence: Confidence | null;
}

/**
 * Per-Milestone Quiz roll-up. Names follow the contract's `get_progress` list.
 * `latest_score` / `best_score` are counts of correct answers out of
 * `question_count` — see the note in the report; the contract does not say.
 */
export interface MilestoneQuizSummary {
  attempt_count: number;
  latest_score: number | null;
  best_score: number | null;
  question_count: number | null;
  last_attempt_at: Timestamp | null;
}

/* ------------------------------------------------------------------ roadmaps */

/** One row of `GET /api/roadmaps`. */
export interface RoadmapSummary {
  id: Uuid;
  title: string;
  goal: string;
  /**
   * False when this Learner reached the Roadmap by sharing rather than
   * authoring it themselves — their Enrollment is pinned to a Published
   * Version, not the live Draft. `GET /api/roadmaps` lists both.
   */
  owned: boolean;
  /** Set when this Roadmap began as a Fork of someone else's. */
  forked_from_roadmap_id: Uuid | null;
  created_at: Timestamp;
  updated_at: Timestamp;
  milestone_count: number;
  completed_count: number;
  in_progress_count: number;
  /** Mean of the Learner's self-reported Confidence, or null if none rated. */
  average_confidence: number | null;
  attempt_count: number;
  last_activity_at: Timestamp | null;
}

export interface RoadmapListResponse {
  roadmaps: RoadmapSummary[];
}

/** A Milestone as it appears in `GET /api/roadmaps/{id}` — no body. */
export interface MilestoneListItem {
  id: Uuid;
  ordinal: number;
  title: string;
  has_quiz: boolean;
  reference_count: number;
  progress: MilestoneProgress;
  quiz: MilestoneQuizSummary | null;
}

export interface Enrollment {
  id: Uuid;
  roadmap_id: Uuid;
  started_at: Timestamp;
  last_reset_at: Timestamp | null;
}

/** `GET /api/roadmaps/{id}`. Owner only — see `SharedRoadmapDetail` for the
 * non-owner read path. */
export interface RoadmapDetail {
  id: Uuid;
  title: string;
  goal: string;
  owned: boolean;
  forked_from_roadmap_id: Uuid | null;
  created_at: Timestamp;
  updated_at: Timestamp;
  enrollment: Enrollment | null;
  milestones: MilestoneListItem[];
}

/* ------------------------------------------------------------- sharing */

/** `POST /api/roadmaps/{id}/publish` — a frozen snapshot of the Draft. */
export interface PublishedVersion {
  id: Uuid;
  roadmap_id: Uuid;
  title: string;
  goal: string;
  published_at: Timestamp;
}

/**
 * `GET /api/roadmaps/{id}/shared` — the Roadmap's latest Published Version,
 * viewable by its owner (previewing) or by anyone else (pinned, or about to
 * enroll). `milestones[].id` are opaque — study them through the exact same
 * milestone/progress/quiz/attempt routes an owned Roadmap uses.
 */
export interface SharedRoadmapDetail {
  id: Uuid;
  title: string;
  goal: string;
  published_at: Timestamp;
  owned: boolean;
  enrollment: Enrollment | null;
  milestones: MilestoneListItem[];
}

/* ---------------------------------------------------------------- milestone */

export interface Reference {
  id: Uuid;
  ordinal: number;
  url: string;
  title: string;
}

/** `GET /api/roadmaps/{id}/milestones/{mid}`. */
export interface MilestoneDetail {
  id: Uuid;
  roadmap_id: Uuid;
  roadmap_title: string;
  ordinal: number;
  title: string;
  /** Markdown. */
  body: string;
  references: Reference[];
  has_quiz: boolean;
  progress: MilestoneProgress;
  /** Neighbours, so the reader can move without going back to the Roadmap. */
  previous_milestone_id: Uuid | null;
  next_milestone_id: Uuid | null;
  /**
   * Checked by `PUT .../milestones/{mid}` as `expected_revision`, so a stale
   * Editor Mode edit is rejected (409) instead of silently overwriting a
   * newer one. 0 on a pinned/Published view — there is no Draft row to
   * revision there (ADR-0005).
   */
  revision: number;
  /**
   * Whether this Learner owns the Roadmap this Milestone belongs to. Gates
   * the Editor Mode toggle: only an owner may write `title`/`body`/
   * `references` directly (ADR-0006). False on a pinned Enrollment.
   */
  is_owner: boolean;
}

/**
 * The body of `PUT /api/roadmaps/{id}/milestones/{mid}` — Editor Mode.
 *
 * Always a full replace, never a partial one, so all four fields are
 * required every time. `expected_revision` is the `revision` the Learner
 * started editing from; a mismatch means the Milestone changed underneath
 * them and the backend answers 409 rather than silently overwriting it.
 */
export interface MilestoneEditInput {
  title: string;
  body: string;
  references: { url: string; title: string }[];
  expected_revision: number;
}

/* --------------------------------------------------------------------- quiz */

export type QuestionType = "multiple_choice" | "short_answer";

/** A choice as delivered before submission — no `is_correct`, ever. */
export interface QuizChoice {
  id: Uuid;
  ordinal: number;
  body: string;
}

/**
 * A question as delivered before submission.
 *
 * The contract is explicit: `is_correct`, `accepted_answers` and `explanation`
 * must never appear here. This type has no fields for them, so nothing in the
 * UI can read them even if a buggy backend sends them.
 */
export interface QuizQuestion {
  id: Uuid;
  ordinal: number;
  question_type: QuestionType;
  prompt: string;
  /** Multiple choice only. */
  choices?: QuizChoice[];
}

/** `GET /api/roadmaps/{id}/milestones/{mid}/quiz`. */
export interface Quiz {
  quiz_id: Uuid;
  milestone_id: Uuid;
  milestone_title: string;
  questions: QuizQuestion[];
}

/* ----------------------------------------------------------------- attempts */

export type AnswerInput =
  | { question_id: Uuid; choice_id: Uuid }
  | { question_id: Uuid; text: string };

export interface SubmitAttemptInput {
  answers: AnswerInput[];
}

/** One marked answer. Returned only after an Attempt has been submitted. */
export interface MarkedAnswer {
  /**
   * Null once the Agent has rewritten that Quiz — the expected case, not an
   * error, since a low mark is exactly what provokes a rewrite. Never key UI
   * off it; `ordinal` is what identifies an answer within its Attempt.
   */
  question_id: Uuid | null;
  ordinal: number;
  is_correct: boolean;
  /** What the Learner gave, as text. */
  given: string;
  /** Text of the correct answer — a choice's `body`, never its id. */
  correct_answer: string;
  explanation: string;
}

/**
 * The body of both `POST .../quiz/attempts` and
 * `GET .../attempts/{aid}`. One shape, so a past Attempt reviews exactly like
 * the one just submitted.
 */
export interface MarkedAttempt {
  attempt_id: Uuid;
  /** Count of correct answers out of `question_count`. Not a percentage. */
  correct_count: number;
  question_count: number;
  submitted_at: Timestamp;
  answers: MarkedAnswer[];
}

/**
 * One row of `GET .../attempts` — counts only. Per-question detail is a
 * separate call, so the history list stays cheap however many Attempts there
 * are.
 */
export interface AttemptHistoryItem {
  attempt_id: Uuid;
  correct_count: number;
  question_count: number;
  submitted_at: Timestamp;
}

export interface AttemptHistoryResponse {
  attempts: AttemptHistoryItem[];
}

/* ------------------------------------------------------------------- reset */

/**
 * `POST /api/roadmaps/{id}/enrollment/reset` returns the Enrollment **bare**,
 * not wrapped in `{enrollment}`. This was typed as a wrapper and the mock
 * agreed with it, so nothing caught it until the Go structs were read.
 */
export type EnrollmentResetResponse = Enrollment;
