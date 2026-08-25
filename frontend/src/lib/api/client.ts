/**
 * The single typed client for the Go API.
 *
 * Every network call the web app makes goes through `request` below. Components
 * never call `fetch`. Paths, methods and payloads are exactly those in
 * docs/api-contract.md.
 *
 * Authentication is the `lp_session` cookie. It is `HttpOnly`, so this code
 * neither reads nor sets it — it only has to send it, which is what
 * `credentials: "include"` does. There is no `Authorization` header anywhere in
 * this frontend.
 */

import { API_BASE_URL } from "@/lib/env";
import { ApiError, apiErrorFromResponse } from "./errors";
import type {
  AttemptHistoryResponse,
  AuthorizationDecisionInput,
  AuthorizationDecisionResult,
  AuthorizationRequest,
  Credentials,
  ConnectionStatus,
  Enrollment,
  EnrollmentResetResponse,
  Learner,
  MilestoneDetail,
  MilestoneEditInput,
  MilestoneProgress,
  MilestoneProgressInput,
  MarkedAttempt,
  PasswordResetInput,
  PasswordResetResult,
  PublishedVersion,
  Quiz,
  RoadmapDetail,
  RoadmapListResponse,
  SharedRoadmapDetail,
  SignupResult,
  SubmitAttemptInput,
  Uuid,
} from "./types";

interface RequestOptions {
  method?: "GET" | "POST" | "PUT" | "DELETE";
  body?: unknown;
  signal?: AbortSignal;
}

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { method = "GET", body, signal } = options;

  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";

  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal,
      // Sends `lp_session` and lets the backend set it on login.
      credentials: "include",
    });
  } catch (cause) {
    if (cause instanceof DOMException && cause.name === "AbortError") throw cause;
    throw new ApiError(0, "network_error", "Could not reach the server.");
  }

  if (!response.ok) throw await apiErrorFromResponse(response);

  if (response.status === 204) return undefined as T;

  const text = await response.text();
  if (!text) return undefined as T;

  try {
    return JSON.parse(text) as T;
  } catch {
    throw new ApiError(response.status, "invalid_response", "The server sent a malformed response.");
  }
}

const encode = encodeURIComponent;

/* -------------------------------------------------------------- endpoints */

export const api = {
  /* ------------------------------------------------------------- auth */

  /** `POST /api/auth/signup` — only sets a session when `signed_in` is true. */
  signup: (credentials: Credentials) =>
    request<SignupResult>("/auth/signup", { method: "POST", body: credentials }),

  /** `POST /api/auth/login` — the response sets the `lp_session` cookie. */
  login: (credentials: Credentials) =>
    request<Learner>("/auth/login", { method: "POST", body: credentials }),

  /**
   * `POST /api/auth/reset-password` — finishes a recovery email.
   *
   * The Supabase `access_token` from the link's fragment goes in the body; the
   * backend verifies it and, on success, normally sets `lp_session` on the
   * response, so a completed reset is also a sign-in. `signed_in` says whether
   * it managed to — see `PasswordResetResult`; false is still a success.
   *
   * A 401 here is not a lapsed session: it means the link itself is spent —
   * older than its hour, already used, or replaced by a newer recovery email.
   */
  resetPassword: (input: PasswordResetInput) =>
    request<PasswordResetResult>("/auth/reset-password", { method: "POST", body: input }),

  /** `POST /api/auth/logout` — revokes the session and clears the cookie. */
  logout: () => request<void>("/auth/logout", { method: "POST" }),

  /** `GET /api/auth/session` — the current Learner, or 401. */
  getSession: (signal?: AbortSignal) => request<Learner>("/auth/session", { signal }),

  /* ---------------------------------------------- agent authorization */

  /**
   * `GET /api/oauth/authorization?authorization_id=…` — what is asking, and
   * for what. A 404 means the request expired or was already answered.
   */
  getAuthorizationRequest: (authorizationId: Uuid, signal?: AbortSignal) =>
    request<AuthorizationRequest>(
      `/oauth/authorization?authorization_id=${encode(authorizationId)}`,
      { signal },
    ),

  /**
   * `POST /api/oauth/authorization/decision` — `approve` or `deny`. Both
   * answers come back with a `redirect_url` back to the Agent.
   */
  decideAuthorization: (input: AuthorizationDecisionInput) =>
    request<AuthorizationDecisionResult>("/oauth/authorization/decision", {
      method: "POST",
      body: input,
    }),

  /* ------------------------------------------------------------- data */

  /** `GET /api/connection-status` */
  getConnectionStatus: (signal?: AbortSignal) =>
    request<ConnectionStatus>("/connection-status", { signal }),

  /** `GET /api/roadmaps` */
  listRoadmaps: (signal?: AbortSignal) => request<RoadmapListResponse>("/roadmaps", { signal }),

  /** `GET /api/roadmaps/{id}` */
  getRoadmap: (roadmapId: Uuid, signal?: AbortSignal) =>
    request<RoadmapDetail>(`/roadmaps/${encode(roadmapId)}`, { signal }),

  /**
   * `DELETE /api/roadmaps/{id}` — soft delete, sets `deleted_at`. The Roadmap
   * stops being listed; Enrollments and Attempts outlive it.
   */
  deleteRoadmap: (roadmapId: Uuid) =>
    request<void>(`/roadmaps/${encode(roadmapId)}`, { method: "DELETE" }),

  /** `GET /api/roadmaps/{id}/milestones/{mid}` */
  getMilestone: (roadmapId: Uuid, milestoneId: Uuid, signal?: AbortSignal) =>
    request<MilestoneDetail>(
      `/roadmaps/${encode(roadmapId)}/milestones/${encode(milestoneId)}`,
      { signal },
    ),

  /**
   * `PUT /api/roadmaps/{id}/milestones/{mid}` — Editor Mode. Owner only; 409
   * on a stale `expected_revision`.
   */
  updateMilestone: (roadmapId: Uuid, milestoneId: Uuid, input: MilestoneEditInput) =>
    request<MilestoneDetail>(
      `/roadmaps/${encode(roadmapId)}/milestones/${encode(milestoneId)}`,
      { method: "PUT", body: input },
    ),

  /** `PUT /api/roadmaps/{id}/milestones/{mid}/progress` */
  putMilestoneProgress: (roadmapId: Uuid, milestoneId: Uuid, input: MilestoneProgressInput) =>
    request<MilestoneProgress>(
      `/roadmaps/${encode(roadmapId)}/milestones/${encode(milestoneId)}/progress`,
      { method: "PUT", body: input },
    ),

  /** `GET /api/roadmaps/{id}/milestones/{mid}/quiz` — questions without answer keys. */
  getQuiz: (roadmapId: Uuid, milestoneId: Uuid, signal?: AbortSignal) =>
    request<Quiz>(`/roadmaps/${encode(roadmapId)}/milestones/${encode(milestoneId)}/quiz`, {
      signal,
    }),

  /** `POST /api/roadmaps/{id}/milestones/{mid}/quiz/attempts` — submit and mark. */
  submitAttempt: (roadmapId: Uuid, milestoneId: Uuid, input: SubmitAttemptInput) =>
    request<MarkedAttempt>(
      `/roadmaps/${encode(roadmapId)}/milestones/${encode(milestoneId)}/quiz/attempts`,
      { method: "POST", body: input },
    ),

  /** `GET /api/roadmaps/{id}/milestones/{mid}/attempts` — counts only. */
  listAttempts: (roadmapId: Uuid, milestoneId: Uuid, signal?: AbortSignal) =>
    request<AttemptHistoryResponse>(
      `/roadmaps/${encode(roadmapId)}/milestones/${encode(milestoneId)}/attempts`,
      { signal },
    ),

  /**
   * `GET /api/roadmaps/{id}/milestones/{mid}/attempts/{aid}` — one past Attempt
   * in full, same body as the submission response. Fetched only when a Learner
   * asks to review it.
   */
  getAttempt: (roadmapId: Uuid, milestoneId: Uuid, attemptId: Uuid, signal?: AbortSignal) =>
    request<MarkedAttempt>(
      `/roadmaps/${encode(roadmapId)}/milestones/${encode(milestoneId)}/attempts/${encode(attemptId)}`,
      { signal },
    ),

  /** `POST /api/roadmaps/{id}/enrollment/reset` — clears progress; Attempts survive. */
  resetEnrollment: (roadmapId: Uuid) =>
    request<EnrollmentResetResponse>(`/roadmaps/${encode(roadmapId)}/enrollment/reset`, {
      method: "POST",
    }),

  /* ---------------------------------------------------------- sharing */

  /** `POST /api/roadmaps/{id}/publish` — owner only. Freezes the current Draft. */
  publishRoadmap: (roadmapId: Uuid) =>
    request<PublishedVersion>(`/roadmaps/${encode(roadmapId)}/publish`, { method: "POST" }),

  /**
   * `GET /api/roadmaps/{id}/shared` — the latest Published Version, owner or
   * not. 404 if the owner has never published.
   */
  getSharedRoadmap: (roadmapId: Uuid, signal?: AbortSignal) =>
    request<SharedRoadmapDetail>(`/roadmaps/${encode(roadmapId)}/shared`, { signal }),

  /**
   * `POST /api/roadmaps/{id}/enroll` — non-owner only, pins to the latest
   * Published Version. Sticky: repeat calls return the same Enrollment.
   */
  enrollInShared: (roadmapId: Uuid) =>
    request<Enrollment>(`/roadmaps/${encode(roadmapId)}/enroll`, { method: "POST" }),
};

export type Api = typeof api;
