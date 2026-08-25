/**
 * Mock implementations of every endpoint in docs/api-contract.md.
 *
 * These stand in for the Go backend until it exists. Four rules are enforced
 * here exactly as they must be enforced there:
 *
 *   1. `GET .../quiz` never emits `is_correct`, `accepted_answers` or
 *      `explanation`.
 *   2. Attempts are append-only — an existing one is never updated.
 *   3. A Learner who is not signed in gets 401 from every data endpoint.
 *   4. Resetting an Enrollment clears progress and keeps Attempts.
 */

import { HttpResponse, delay, http } from "msw";

import type {
  AttemptHistoryItem,
  AuthorizationDecisionInput,
  AuthorizationRequest,
  Confidence,
  Credentials,
  MarkedAnswer,
  MarkedAttempt,
  MilestoneEditInput,
  MilestoneListItem,
  MilestoneQuizSummary,
  MilestoneStatus,
  Quiz,
  QuizQuestion,
  Reference,
  RoadmapSummary,
  SharedRoadmapDetail,
  SubmitAttemptInput,
} from "@/lib/api/types";
import { findMockAuthorization, mockDecisionRedirect } from "./authorizations";
import {
  MOCK_ROADMAPS,
  MOCK_SHARED_ROADMAP,
  findRoadmap,
  type MockMilestone,
  type MockQuestion,
  type MockRoadmap,
} from "./content";
import {
  applyMilestoneEdit,
  attemptsFor,
  createAccount,
  currentLearner,
  db,
  enrollmentFor,
  findAttempt,
  isDeleted,
  isPinned,
  latestPublished,
  milestoneEditFor,
  mutate,
  pinnedEnrollmentFor,
  progressFor,
  publishRoadmap,
  resetDemo,
  revisionFor,
  setPasswordAndSignIn,
  setProgress,
  signIn,
  signOut,
  simulateAgentConnected,
  softDeleteRoadmap,
} from "./db";

const BASE = "/api";
const MIN_PASSWORD_LENGTH = 8;

/**
 * Stands in for "this recovery token is older than an hour, already spent, or
 * superseded by a newer email". The real endpoint learns that from Supabase; a
 * mock has no clock to consult, so the demo says it with a prefix and the tests
 * override this handler outright when they want the failure.
 */
const SPENT_TOKEN_PREFIX = "expired";

function fail(status: number, code: string, message: string) {
  return HttpResponse.json({ error: { code, message } }, { status });
}

/**
 * Stands in for the session middleware. The real one resolves the `lp_session`
 * cookie against `web_sessions`; this one checks a flag, but the observable
 * behaviour — 401 with the standard error envelope — is the same.
 */
function unauthenticated() {
  if (db().signed_in) return null;
  return fail(401, "unauthenticated", "Sign in to continue.");
}

/** Enough latency that loading states are real, not a flash. */
async function think() {
  await delay(220 + Math.random() * 260);
}

/** Roadmaps only exist once an Agent has authored them, and only until hidden. */
function visibleRoadmaps() {
  if (!db().content_authored) return [];
  return MOCK_ROADMAPS.filter((roadmap) => !isDeleted(roadmap.id));
}

function liveRoadmap(roadmapId: string) {
  if (!db().content_authored || isDeleted(roadmapId)) return undefined;
  return findRoadmap(roadmapId);
}

/**
 * Resolves a Roadmap id for study — milestone, progress, quiz and Attempt
 * routes — regardless of whether this account owns it. The mock's one
 * pre-published `MOCK_SHARED_ROADMAP` is reachable this way exactly like the
 * real backend reaches a pinned Learner's content: through the Published
 * snapshot, not gated on `content_authored`, which only ever describes this
 * account's own material.
 */
function studyRoadmap(roadmapId: string): MockRoadmap | undefined {
  return liveRoadmap(roadmapId) ?? (roadmapId === MOCK_SHARED_ROADMAP.id ? MOCK_SHARED_ROADMAP : undefined);
}

function studyMilestone(roadmapId: string, milestoneId: string) {
  const roadmap = studyRoadmap(roadmapId);
  const milestone = roadmap?.milestones.find((item) => item.id === milestoneId);
  if (!roadmap || !milestone) return undefined;
  return { roadmap, milestone };
}

/** Whether this account owns roadmapId — the same test `GET .../shared` uses. */
function isOwned(roadmapId: string): boolean {
  return Boolean(liveRoadmap(roadmapId));
}

/**
 * A Milestone's `title`/`body`/`references`, with any Editor Mode edit
 * layered on top of the static fixture — `content.ts` itself is never
 * mutated, so it stays a stable, reusable fixture across tests.
 */
function resolvedMilestone(milestone: MockMilestone): {
  title: string;
  body: string;
  references: Reference[];
} {
  const edit = milestoneEditFor(milestone.id);
  if (!edit) return milestone;
  return { title: edit.title, body: edit.body, references: edit.references };
}

function milestoneListItems(roadmap: MockRoadmap): MilestoneListItem[] {
  return roadmap.milestones.map((milestone) => {
    const resolved = resolvedMilestone(milestone);
    return {
      id: milestone.id,
      ordinal: milestone.ordinal,
      title: resolved.title,
      has_quiz: milestone.quiz != null,
      reference_count: resolved.references.length,
      progress: progressFor(milestone.id),
      quiz: milestone.quiz ? quizSummary(roadmap.id, milestone.id) : null,
    };
  });
}

function quizSummary(roadmapId: string, milestoneId: string): MilestoneQuizSummary {
  const attempts = attemptsFor(roadmapId, milestoneId);
  if (attempts.length === 0) {
    return {
      attempt_count: 0,
      latest_score: null,
      best_score: null,
      question_count: null,
      last_attempt_at: null,
    };
  }
  const latest = attempts[0];
  return {
    attempt_count: attempts.length,
    latest_score: latest.correct_count,
    best_score: Math.max(...attempts.map((attempt) => attempt.correct_count)),
    question_count: latest.question_count,
    last_attempt_at: latest.submitted_at,
  };
}

/** Strips every field the contract forbids before submission. */
function publicQuestion(question: MockQuestion): QuizQuestion {
  const safe: QuizQuestion = {
    id: question.id,
    ordinal: question.ordinal,
    question_type: question.question_type,
    prompt: question.prompt,
  };
  if (question.choices) {
    safe.choices = question.choices.map((choice) => ({
      id: choice.id,
      ordinal: choice.ordinal,
      body: choice.body,
    }));
  }
  return safe;
}

function correctAnswerText(question: MockQuestion): string {
  if (question.question_type === "multiple_choice") {
    return question.choices?.find((choice) => choice.is_correct)?.body ?? "";
  }
  return question.accepted_answers?.[0] ?? "";
}

const normalise = (value: string) => value.trim().toLowerCase();

export const handlers = [
  /* --------------------------------------------------------------- auth */

  http.post(`${BASE}/auth/signup`, async ({ request }) => {
    await think();
    const body = (await request.json().catch(() => ({}))) as Partial<Credentials>;
    const email = body.email?.trim() ?? "";
    const password = body.password ?? "";

    if (!email.includes("@")) {
      return fail(400, "bad_request", "Enter a valid email address.");
    }
    if (password.length < MIN_PASSWORD_LENGTH) {
      return fail(
        400,
        "bad_request",
        `Password must be at least ${MIN_PASSWORD_LENGTH} characters.`,
      );
    }
    if (db().account && db().account?.email.toLowerCase() === email.toLowerCase()) {
      return fail(409, "conflict", "An account already exists for that email address.");
    }

    createAccount(email, password);
    // This backend signs you in as part of signup; the frontend still has to
    // cope with `signed_in: false`, which is why the flag is on the wire.
    return HttpResponse.json({ learner: currentLearner(), signed_in: true }, { status: 201 });
  }),

  http.post(`${BASE}/auth/login`, async ({ request }) => {
    await think();
    const body = (await request.json().catch(() => ({}))) as Partial<Credentials>;
    const email = body.email?.trim() ?? "";
    const password = body.password ?? "";

    if (!email || password.length < MIN_PASSWORD_LENGTH) {
      return fail(401, "unauthenticated", "That email and password do not match an account.");
    }
    if (!signIn(email, password)) {
      return fail(401, "unauthenticated", "That email and password do not match an account.");
    }
    return HttpResponse.json(currentLearner());
  }),

  /**
   * The second half of a recovery email.
   *
   * Supabase verifies the emailed link itself and redirects the Learner to the
   * site root with an `access_token` in the URL fragment; the browser hands that
   * token straight here and keeps none of it. Verifying it is the real
   * endpoint's job — it then sets `lp_session`, which makes a successful reset a
   * sign-in too, and that is the part worth mirroring here.
   *
   * `signed_in` is on the wire for the same reason it is on signup: the real
   * backend changes the password first and only then tries to open a session,
   * so it can honestly answer false. This mock always manages it.
   */
  http.post(`${BASE}/auth/reset-password`, async ({ request }) => {
    await think();
    const body = (await request.json().catch(() => ({}))) as {
      access_token?: string;
      password?: string;
    };
    const accessToken = body.access_token ?? "";
    const password = body.password ?? "";

    // A missing token is a malformed request; a spent one is a refused
    // credential. The real backend separates them by status and gives both its
    // standard `apierr` code, so this does too — there is no `invalid_token`
    // or `weak_password` anywhere in the API and inventing one here would let
    // the frontend match on a code that never arrives.
    if (!accessToken) {
      return fail(
        400,
        "bad_request",
        "This request needs the `access_token` the reset link put in the page's URL fragment.",
      );
    }
    if (accessToken.startsWith(SPENT_TOKEN_PREFIX)) {
      return fail(
        401,
        "unauthenticated",
        "That reset link is no longer valid: it has expired, has already been used, or a newer one has replaced it.",
      );
    }
    if (password.length < MIN_PASSWORD_LENGTH) {
      return fail(
        400,
        "bad_request",
        `Choose a password of at least ${MIN_PASSWORD_LENGTH} characters.`,
      );
    }

    setPasswordAndSignIn(password);
    return HttpResponse.json({ learner: currentLearner(), signed_in: true });
  }),

  http.post(`${BASE}/auth/logout`, async () => {
    await delay(120);
    signOut();
    return new HttpResponse(null, { status: 204 });
  }),

  http.get(`${BASE}/auth/session`, async () => {
    await delay(120);
    const denied = unauthenticated();
    if (denied) return denied;
    return HttpResponse.json(currentLearner());
  }),

  /* ------------------------------------------ agent authorization ---
   * Supabase validates the Agent's request and redirects the Learner to
   * /oauth/consent with an `authorization_id`. Both routes underneath are
   * session routes: an Agent token is never accepted here, which from the
   * frontend's side simply means they 401 like everything else.
   */

  http.get(`${BASE}/oauth/authorization`, async ({ request }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    const authorizationId = new URL(request.url).searchParams.get("authorization_id") ?? "";
    if (!authorizationId) {
      return fail(400, "bad_request", "`authorization_id` is required.");
    }

    const found = findMockAuthorization(authorizationId);
    // Unknown, expired and already-answered are one case on the wire.
    if (!found) {
      return fail(
        404,
        "not_found",
        "That authorization request has expired or has already been answered.",
      );
    }

    const body: AuthorizationRequest = {
      authorization_id: found.authorization_id,
      client_name: found.client_name,
      redirect_uri: found.redirect_uri,
      scopes: found.scopes,
      already_approved: found.already_approved,
      redirect_url: found.redirect_url,
    };
    return HttpResponse.json(body);
  }),

  http.post(`${BASE}/oauth/authorization/decision`, async ({ request }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    const body = (await request.json().catch(() => ({}))) as Partial<AuthorizationDecisionInput>;
    const decision = body.decision;
    if (decision !== "approve" && decision !== "deny") {
      return fail(400, "bad_request", "`decision` must be approve or deny.");
    }

    const found = findMockAuthorization(body.authorization_id ?? "");
    if (!found) {
      return fail(
        404,
        "not_found",
        "That authorization request has expired or has already been answered.",
      );
    }

    // Approving is the moment an Agent gains access, so the demo shows the
    // consequence: the connection the Connect page watches for goes live.
    if (decision === "approve") simulateAgentConnected(found.client_name);

    // A denial is answered, not refused — same shape, different query string.
    return HttpResponse.json({ redirect_url: mockDecisionRedirect(found, decision) });
  }),

  /* ------------------------------------------------------------ learner */

  http.get(`${BASE}/connection-status`, async () => {
    const denied = unauthenticated();
    if (denied) return denied;
    // Deliberately quick: this one is polled.
    await delay(90 + Math.random() * 90);

    const { connected, last_seen_at, client_name } = db().connection;
    return HttpResponse.json({ connected, last_seen_at, client_name });
  }),

  /* ----------------------------------------------------------- roadmaps */

  http.get(`${BASE}/roadmaps`, async () => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    function summarize(roadmap: MockRoadmap, owned: boolean): RoadmapSummary {
      const statuses = roadmap.milestones.map((milestone) => progressFor(milestone.id));
      const rated = statuses
        .map((progress) => progress.confidence)
        .filter((value): value is Confidence => value != null);
      const attempts = db().attempts.filter((attempt) => attempt.roadmap_id === roadmap.id);
      const activity = [
        ...attempts.map((attempt) => attempt.submitted_at),
        ...statuses
          .map((progress) => progress.completed_at)
          .filter((value): value is string => Boolean(value)),
      ].sort();

      return {
        id: roadmap.id,
        title: roadmap.title,
        goal: roadmap.goal,
        owned,
        forked_from_roadmap_id: null,
        created_at: roadmap.created_at,
        updated_at: roadmap.updated_at,
        milestone_count: roadmap.milestones.length,
        completed_count: statuses.filter((progress) => progress.status === "done").length,
        in_progress_count: statuses.filter((progress) => progress.status === "in_progress").length,
        average_confidence:
          rated.length === 0
            ? null
            : Math.round((rated.reduce((sum, value) => sum + value, 0) / rated.length) * 10) / 10,
        attempt_count: attempts.length,
        last_activity_at: activity.at(-1) ?? null,
      };
    }

    const roadmaps: RoadmapSummary[] = [
      ...visibleRoadmaps().map((roadmap) => summarize(roadmap, true)),
      // Pinned via sharing: this is the only place a Learner finds a shared
      // Roadmap again after enrolling — there is no separate endpoint for it.
      ...(isPinned(MOCK_SHARED_ROADMAP.id) ? [summarize(MOCK_SHARED_ROADMAP, false)] : []),
    ];

    return HttpResponse.json({ roadmaps });
  }),

  http.get(`${BASE}/roadmaps/:roadmapId`, async ({ params }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    const roadmapId = String(params.roadmapId);
    const roadmap = liveRoadmap(roadmapId);
    if (!roadmap) return fail(404, "not_found", "That Roadmap does not exist.");

    return HttpResponse.json({
      id: roadmap.id,
      title: roadmap.title,
      goal: roadmap.goal,
      owned: true,
      forked_from_roadmap_id: null,
      created_at: roadmap.created_at,
      updated_at: roadmap.updated_at,
      enrollment: enrollmentFor(roadmap.id),
      milestones: milestoneListItems(roadmap),
    });
  }),

  http.delete(`${BASE}/roadmaps/:roadmapId`, async ({ params }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    const roadmapId = String(params.roadmapId);
    if (!liveRoadmap(roadmapId)) {
      return fail(404, "not_found", "That Roadmap does not exist.");
    }

    // Soft delete: the Roadmap stops being listed, and the Enrollment and
    // every Attempt under it stay exactly where they were.
    softDeleteRoadmap(roadmapId);
    return new HttpResponse(null, { status: 204 });
  }),

  /* ---------------------------------------------------------- milestone */

  http.get(`${BASE}/roadmaps/:roadmapId/milestones/:milestoneId`, async ({ params }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    const roadmapId = String(params.roadmapId);
    const milestoneId = String(params.milestoneId);
    const found = studyMilestone(roadmapId, milestoneId);
    if (!found) return fail(404, "not_found", "That Milestone does not exist.");

    const { roadmap, milestone } = found;
    const index = roadmap.milestones.findIndex((item) => item.id === milestone.id);
    const resolved = resolvedMilestone(milestone);
    const owner = isOwned(roadmapId);

    return HttpResponse.json({
      id: milestone.id,
      roadmap_id: roadmap.id,
      roadmap_title: roadmap.title,
      ordinal: milestone.ordinal,
      title: resolved.title,
      body: resolved.body,
      references: resolved.references,
      has_quiz: milestone.quiz != null,
      progress: progressFor(milestone.id),
      previous_milestone_id: index > 0 ? roadmap.milestones[index - 1].id : null,
      next_milestone_id:
        index < roadmap.milestones.length - 1 ? roadmap.milestones[index + 1].id : null,
      // No Draft row to revision on a pinned/Published view (ADR-0005).
      revision: owner ? revisionFor(milestone.id) : 0,
      is_owner: owner,
    });
  }),

  /**
   * Editor Mode. Owner only — a non-owner never gets the Agent's
   * fork-on-write behaviour here (ADR-0006), just the same `not_found` a
   * missing Milestone would give. Always a full replace, so all four fields
   * are required, and `expected_revision` is checked exactly as the Agent's
   * `update_milestone` tool checks it.
   */
  http.put(`${BASE}/roadmaps/:roadmapId/milestones/:milestoneId`, async ({ params, request }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    const roadmapId = String(params.roadmapId);
    const milestoneId = String(params.milestoneId);
    const found = studyMilestone(roadmapId, milestoneId);
    if (!found || !isOwned(roadmapId)) {
      return fail(404, "not_found", "That Milestone does not exist.");
    }

    const body = (await request.json().catch(() => ({}))) as Partial<MilestoneEditInput>;
    const title = typeof body.title === "string" ? body.title.trim() : "";
    const bodyText = typeof body.body === "string" ? body.body : "";
    const references = Array.isArray(body.references) ? body.references : [];
    const expectedRevision = body.expected_revision;

    if (!title) return fail(400, "validation_failed", "A Milestone needs a title.");
    if (references.length === 0) {
      return fail(
        400,
        "validation_failed",
        "Every Milestone must cite at least one Reference — the anti-hallucination rule.",
      );
    }
    if (typeof expectedRevision !== "number") {
      return fail(400, "bad_request", "`expected_revision` is required.");
    }

    const currentRevision = revisionFor(milestoneId);
    if (expectedRevision !== currentRevision) {
      return fail(
        409,
        "conflict",
        "expected_revision does not match the Milestone's current revision — call get_milestone again and retry the edit against the latest revision.",
      );
    }

    applyMilestoneEdit(milestoneId, { title, body: bodyText, references });

    const { roadmap, milestone } = found;
    const index = roadmap.milestones.findIndex((item) => item.id === milestone.id);
    const resolved = resolvedMilestone(milestone);

    return HttpResponse.json({
      id: milestone.id,
      roadmap_id: roadmap.id,
      roadmap_title: roadmap.title,
      ordinal: milestone.ordinal,
      title: resolved.title,
      body: resolved.body,
      references: resolved.references,
      has_quiz: milestone.quiz != null,
      progress: progressFor(milestone.id),
      previous_milestone_id: index > 0 ? roadmap.milestones[index - 1].id : null,
      next_milestone_id:
        index < roadmap.milestones.length - 1 ? roadmap.milestones[index + 1].id : null,
      revision: revisionFor(milestoneId),
      is_owner: true,
    });
  }),

  http.put(
    `${BASE}/roadmaps/:roadmapId/milestones/:milestoneId/progress`,
    async ({ params, request }) => {
      const denied = unauthenticated();
      if (denied) return denied;
      await think();

      const roadmapId = String(params.roadmapId);
      const milestoneId = String(params.milestoneId);
      if (!studyMilestone(roadmapId, milestoneId)) {
        return fail(404, "not_found", "That Milestone does not exist.");
      }

      const body = (await request.json()) as {
        status?: MilestoneStatus;
        confidence?: Confidence | null;
      };

      const status = body.status ?? "not_started";
      if (!["not_started", "in_progress", "done"].includes(status)) {
        return fail(400, "bad_request", "`status` must be not_started, in_progress or done.");
      }
      const confidence = body.confidence ?? null;
      if (confidence !== null && (confidence < 1 || confidence > 5)) {
        return fail(400, "bad_request", "`confidence` must be between 1 and 5, or null.");
      }

      if (isOwned(roadmapId)) enrollmentFor(roadmapId);
      else pinnedEnrollmentFor(roadmapId);
      return HttpResponse.json(setProgress(milestoneId, status, confidence));
    },
  ),

  /* --------------------------------------------------------------- quiz */

  http.get(`${BASE}/roadmaps/:roadmapId/milestones/:milestoneId/quiz`, async ({ params }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    const found = studyMilestone(String(params.roadmapId), String(params.milestoneId));
    if (!found) return fail(404, "not_found", "That Milestone does not exist.");
    if (!found.milestone.quiz) {
      return fail(404, "not_found", "This Milestone has no Quiz.");
    }

    const quiz: Quiz = {
      quiz_id: found.milestone.quiz.quiz_id,
      milestone_id: found.milestone.id,
      milestone_title: found.milestone.title,
      questions: found.milestone.quiz.questions.map(publicQuestion),
    };
    return HttpResponse.json(quiz);
  }),

  http.post(
    `${BASE}/roadmaps/:roadmapId/milestones/:milestoneId/quiz/attempts`,
    async ({ params, request }) => {
      const denied = unauthenticated();
      if (denied) return denied;
      await think();

      const roadmapId = String(params.roadmapId);
      const milestoneId = String(params.milestoneId);
      const found = studyMilestone(roadmapId, milestoneId);
      if (!found?.milestone.quiz) {
        return fail(404, "not_found", "This Milestone has no Quiz.");
      }

      const payload = (await request.json()) as SubmitAttemptInput;
      const given = new Map<string, { choice_id?: string; text?: string }>();
      for (const answer of payload.answers ?? []) {
        given.set(answer.question_id, answer as { choice_id?: string; text?: string });
      }

      const answers: MarkedAnswer[] = found.milestone.quiz.questions.map((question) => {
        const supplied = given.get(question.id);
        let isCorrect = false;
        let givenText = "";

        if (question.question_type === "multiple_choice") {
          const choice = question.choices?.find((option) => option.id === supplied?.choice_id);
          isCorrect = Boolean(choice?.is_correct);
          givenText = choice?.body ?? "";
        } else {
          const text = supplied?.text ?? "";
          givenText = text;
          isCorrect =
            text.trim().length > 0 &&
            (question.accepted_answers ?? []).some(
              (accepted) => normalise(accepted) === normalise(text),
            );
        }

        return {
          question_id: question.id,
          ordinal: question.ordinal,
          is_correct: isCorrect,
          given: givenText,
          correct_answer: correctAnswerText(question),
          explanation: question.explanation,
        };
      });

      const attempt: MarkedAttempt = {
        attempt_id: `att-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 7)}`,
        correct_count: answers.filter((answer) => answer.is_correct).length,
        question_count: answers.length,
        submitted_at: new Date().toISOString(),
        answers,
      };

      // Append-only, exactly as the schema demands.
      if (isOwned(roadmapId)) enrollmentFor(roadmapId);
      else pinnedEnrollmentFor(roadmapId);
      mutate((draft) => {
        draft.attempts.push({ ...attempt, roadmap_id: roadmapId, milestone_id: milestoneId });
      });

      return HttpResponse.json(attempt, { status: 201 });
    },
  ),

  /** Counts only — per-question detail is a separate call. */
  http.get(`${BASE}/roadmaps/:roadmapId/milestones/:milestoneId/attempts`, async ({ params }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    const attempts: AttemptHistoryItem[] = attemptsFor(
      String(params.roadmapId),
      String(params.milestoneId),
    ).map((attempt) => ({
      attempt_id: attempt.attempt_id,
      correct_count: attempt.correct_count,
      question_count: attempt.question_count,
      submitted_at: attempt.submitted_at,
    }));
    return HttpResponse.json({ attempts });
  }),

  /**
   * One past Attempt in full. Same body as the submission response, and it
   * survives the Quiz being rewritten because the prompts and answers were
   * copied into the Attempt when it was marked.
   */
  http.get(
    `${BASE}/roadmaps/:roadmapId/milestones/:milestoneId/attempts/:attemptId`,
    async ({ params }) => {
      const denied = unauthenticated();
      if (denied) return denied;
      await think();

      const attempt = findAttempt(
        String(params.roadmapId),
        String(params.milestoneId),
        String(params.attemptId),
      );
      if (!attempt) return fail(404, "not_found", "That Attempt does not exist.");

      const detail: MarkedAttempt = {
        attempt_id: attempt.attempt_id,
        correct_count: attempt.correct_count,
        question_count: attempt.question_count,
        submitted_at: attempt.submitted_at,
        answers: attempt.answers,
      };
      return HttpResponse.json(detail);
    },
  ),

  /* --------------------------------------------------------- enrollment */

  http.post(`${BASE}/roadmaps/:roadmapId/enrollment/reset`, async ({ params }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    const roadmapId = String(params.roadmapId);
    const roadmap = liveRoadmap(roadmapId);
    if (!roadmap) return fail(404, "not_found", "That Roadmap does not exist.");

    const now = new Date().toISOString();
    enrollmentFor(roadmapId);
    mutate((draft) => {
      for (const milestone of roadmap.milestones) delete draft.progress[milestone.id];
      // Attempts survive a reset. They are never erased.
      draft.enrollments[roadmapId] = { ...draft.enrollments[roadmapId], last_reset_at: now };
    });

    // Bare, exactly as the backend sends it — not wrapped in `{enrollment}`.
    return HttpResponse.json(db().enrollments[roadmapId]);
  }),

  /* ---------------------------------------------------------- sharing */

  http.post(`${BASE}/roadmaps/:roadmapId/publish`, async ({ params }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    const roadmapId = String(params.roadmapId);
    const roadmap = liveRoadmap(roadmapId);
    if (!roadmap) return fail(404, "not_found", "That Roadmap does not exist.");

    return HttpResponse.json(publishRoadmap(roadmapId, roadmap.title, roadmap.goal), {
      status: 201,
    });
  }),

  http.get(`${BASE}/roadmaps/:roadmapId/shared`, async ({ params }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    const roadmapId = String(params.roadmapId);

    // The mock's one account owns MOCK_ROADMAPS and can preview them here once
    // published. MOCK_SHARED_ROADMAP stands in for someone else's material —
    // pre-published, since there is no second account in this browser to have
    // authored and published it.
    if (roadmapId === MOCK_SHARED_ROADMAP.id) {
      const body: SharedRoadmapDetail = {
        id: MOCK_SHARED_ROADMAP.id,
        title: MOCK_SHARED_ROADMAP.title,
        goal: MOCK_SHARED_ROADMAP.goal,
        published_at: MOCK_SHARED_ROADMAP.updated_at,
        owned: false,
        // A GET must not create rows: only reflect an Enrollment that already
        // exists, same rule as everywhere else in this contract.
        enrollment: db().enrollments[roadmapId] ?? null,
        milestones: milestoneListItems(MOCK_SHARED_ROADMAP),
      };
      return HttpResponse.json(body);
    }

    const roadmap = liveRoadmap(roadmapId);
    const published = roadmap ? latestPublished(roadmapId) : undefined;
    if (!roadmap || !published) {
      return fail(404, "not_found", "This Roadmap has never been published.");
    }

    const body: SharedRoadmapDetail = {
      id: roadmap.id,
      title: published.title,
      goal: published.goal,
      published_at: published.published_at,
      owned: true,
      enrollment: db().enrollments[roadmapId] ?? null,
      milestones: milestoneListItems(roadmap),
    };
    return HttpResponse.json(body);
  }),

  http.post(`${BASE}/roadmaps/:roadmapId/enroll`, async ({ params }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await think();

    const roadmapId = String(params.roadmapId);
    if (isOwned(roadmapId)) {
      return fail(409, "conflict", "You already own this Roadmap.");
    }
    if (roadmapId !== MOCK_SHARED_ROADMAP.id) {
      return fail(404, "not_found", "This Roadmap has never been published.");
    }

    return HttpResponse.json(pinnedEnrollmentFor(roadmapId), { status: 201 });
  }),

  /* ------------------------------------------------------- demo-only ---
   * Not part of the contract. These exist so the Connect page can be shown
   * working without a real Agent, and are only ever registered in mock mode.
   */

  http.post(`${BASE}/__mock__/agent-connect`, async ({ request }) => {
    const denied = unauthenticated();
    if (denied) return denied;
    await delay(400);

    const body = (await request.json().catch(() => ({}))) as { client_name?: string };
    simulateAgentConnected(body.client_name ?? "Claude Code");
    return HttpResponse.json(db().connection);
  }),

  http.post(`${BASE}/__mock__/reset`, async () => {
    const denied = unauthenticated();
    if (denied) return denied;
    await delay(150);

    resetDemo();
    return new HttpResponse(null, { status: 204 });
  }),
];
