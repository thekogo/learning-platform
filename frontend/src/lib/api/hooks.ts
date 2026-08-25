"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api } from "./client";
import { isApiError } from "./errors";
import { queryKeys } from "./keys";
import type {
  AttemptHistoryResponse,
  AuthorizationDecisionInput,
  AuthorizationDecisionResult,
  AuthorizationRequest,
  ConnectionStatus,
  Credentials,
  Learner,
  MarkedAttempt,
  MilestoneDetail,
  MilestoneEditInput,
  MilestoneProgress,
  MilestoneProgressInput,
  Enrollment,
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

/* ------------------------------------------------------------------ auth */

/**
 * The single source of truth for "is this Learner signed in".
 *
 * A 401 is not an error condition here — it is the answer, and it resolves to
 * `null`. Anything else stays an error so a broken backend is not mistaken for
 * a signed-out Learner.
 */
export function useSession() {
  return useQuery<Learner | null>({
    queryKey: queryKeys.session(),
    queryFn: async ({ signal }) => {
      try {
        return await api.getSession(signal);
      } catch (error) {
        if (isApiError(error) && error.status === 401) return null;
        throw error;
      }
    },
    staleTime: 60_000,
    retry: false,
  });
}

export function useLogin() {
  const queryClient = useQueryClient();
  return useMutation<Learner, Error, Credentials>({
    mutationFn: (credentials) => api.login(credentials),
    onSuccess: (learner) => {
      queryClient.setQueryData(queryKeys.session(), learner);
      void queryClient.invalidateQueries();
    },
  });
}

export function useSignup() {
  const queryClient = useQueryClient();
  return useMutation<SignupResult, Error, Credentials>({
    mutationFn: (credentials) => api.signup(credentials),
    onSuccess: (result) => {
      // Signup establishes a session only when it says it did.
      if (result.signed_in) {
        queryClient.setQueryData(queryKeys.session(), result.learner);
        void queryClient.invalidateQueries();
      }
    },
  });
}

/**
 * Sets a new password using the token from a recovery email.
 *
 * A reset normally sets `lp_session` too, and seeding the session query with
 * the Learner it returns is what carries them straight into the app with no
 * second sign-in. `signed_in: false` is still a success — the password did
 * change — but every session was revoked and none opened, so the session query
 * is told the truth rather than left holding a Learner who is not signed in.
 *
 * Nothing about the token is cached. It only ever exists as an argument.
 */
export function useResetPassword() {
  const queryClient = useQueryClient();
  return useMutation<PasswordResetResult, Error, PasswordResetInput>({
    mutationFn: (input) => api.resetPassword(input),
    onSuccess: (result) => {
      if (!result?.signed_in) {
        queryClient.setQueryData(queryKeys.session(), null);
        return;
      }
      queryClient.setQueryData(queryKeys.session(), result.learner);
      void queryClient.invalidateQueries();
    },
  });
}

export function useLogout() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => api.logout(),
    onSettled: () => {
      queryClient.setQueryData(queryKeys.session(), null);
      queryClient.clear();
    },
  });
}

/* ------------------------------------------------ agent authorization */

/**
 * What an Agent is asking for, for the consent screen.
 *
 * An authorization request is short-lived and answered once, so this never
 * refetches on its own: re-reading it behind the Learner's back could swap the
 * question underneath a decision they have already started making. An empty
 * `authorizationId` disables the query, which is how a missing or malformed
 * one in the address bar avoids a pointless request.
 */
export function useAuthorizationRequest(authorizationId: Uuid) {
  return useQuery<AuthorizationRequest>({
    queryKey: queryKeys.authorizationRequest(authorizationId),
    queryFn: ({ signal }) => api.getAuthorizationRequest(authorizationId, signal),
    enabled: Boolean(authorizationId),
    staleTime: Infinity,
    refetchOnWindowFocus: false,
    refetchOnMount: false,
  });
}

/**
 * Approve or deny. Nothing is invalidated because nothing stays: both answers
 * end with the browser leaving for the Agent's `redirect_url`.
 */
export function useAuthorizationDecision() {
  return useMutation<AuthorizationDecisionResult, Error, AuthorizationDecisionInput>({
    mutationFn: (input) => api.decideAuthorization(input),
  });
}

/* --------------------------------------------------------------- readers */

/**
 * The Connect page's heartbeat. Polls hard while the Learner is waiting and
 * backs off once an Agent has been seen — the fast poll only matters during the
 * minute where they are staring at the screen wondering if it worked.
 */
export function useConnectionStatus(enabled = true) {
  return useQuery<ConnectionStatus>({
    queryKey: queryKeys.connectionStatus(),
    queryFn: ({ signal }) => api.getConnectionStatus(signal),
    enabled,
    refetchInterval: (query) => (query.state.data?.connected ? 20_000 : 3_000),
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
    // A failed poll must not blank the indicator that is already on screen.
    placeholderData: (previous) => previous,
    retry: 2,
    staleTime: 0,
  });
}

export function useRoadmaps() {
  return useQuery<RoadmapListResponse>({
    queryKey: queryKeys.roadmaps(),
    queryFn: ({ signal }) => api.listRoadmaps(signal),
  });
}

export function useRoadmap(roadmapId: Uuid) {
  return useQuery<RoadmapDetail>({
    queryKey: queryKeys.roadmap(roadmapId),
    queryFn: ({ signal }) => api.getRoadmap(roadmapId, signal),
    enabled: Boolean(roadmapId),
  });
}

export function useMilestone(roadmapId: Uuid, milestoneId: Uuid) {
  return useQuery<MilestoneDetail>({
    queryKey: queryKeys.milestone(roadmapId, milestoneId),
    queryFn: ({ signal }) => api.getMilestone(roadmapId, milestoneId, signal),
    enabled: Boolean(roadmapId && milestoneId),
  });
}

/**
 * Fetched only on the Quiz screen and never on the reader, because the response
 * is the question set and there is no reason to have it in the cache earlier.
 */
export function useQuiz(roadmapId: Uuid, milestoneId: Uuid, enabled = true) {
  return useQuery<Quiz>({
    queryKey: queryKeys.quiz(roadmapId, milestoneId),
    queryFn: ({ signal }) => api.getQuiz(roadmapId, milestoneId, signal),
    enabled: enabled && Boolean(roadmapId && milestoneId),
    // Questions are stable between retakes; refetching mid-quiz would be rude.
    staleTime: 5 * 60_000,
    refetchOnWindowFocus: false,
  });
}

export function useAttempts(roadmapId: Uuid, milestoneId: Uuid) {
  return useQuery<AttemptHistoryResponse>({
    queryKey: queryKeys.attempts(roadmapId, milestoneId),
    queryFn: ({ signal }) => api.listAttempts(roadmapId, milestoneId, signal),
    enabled: Boolean(roadmapId && milestoneId),
  });
}

/**
 * One past Attempt in full. Enabled only when the Learner opens it, so a
 * Milestone with thirty Attempts costs one small list request and nothing more
 * until they ask.
 *
 * Attempts are append-only, so once fetched this can never go stale.
 */
export function useAttempt(
  roadmapId: Uuid,
  milestoneId: Uuid,
  attemptId: Uuid,
  enabled: boolean,
) {
  return useQuery<MarkedAttempt>({
    queryKey: queryKeys.attempt(roadmapId, milestoneId, attemptId),
    queryFn: ({ signal }) => api.getAttempt(roadmapId, milestoneId, attemptId, signal),
    enabled: enabled && Boolean(roadmapId && milestoneId && attemptId),
    staleTime: Infinity,
    gcTime: 10 * 60_000,
  });
}

/* -------------------------------------------------------------- writers */
/* The web app writes progress, Confidence and Attempts. Nothing else. */

export function useSaveMilestoneProgress(roadmapId: Uuid, milestoneId: Uuid) {
  const queryClient = useQueryClient();

  return useMutation<MilestoneProgress, Error, MilestoneProgressInput>({
    mutationFn: (input) => api.putMilestoneProgress(roadmapId, milestoneId, input),
    onSuccess: (progress) => {
      queryClient.setQueryData<MilestoneDetail>(
        queryKeys.milestone(roadmapId, milestoneId),
        (previous) => (previous ? { ...previous, progress } : previous),
      );
      void queryClient.invalidateQueries({ queryKey: queryKeys.roadmap(roadmapId) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.roadmaps() });
    },
  });
}

/**
 * Editor Mode's save. The server's response is the fresh `MilestoneDetail` —
 * new `revision` included — and it is written straight into the `useMilestone`
 * cache rather than merely invalidated, the same "the server's own value is
 * the one shown" rule `useSaveMilestoneProgress` follows above.
 */
export function useUpdateMilestone(roadmapId: Uuid, milestoneId: Uuid) {
  const queryClient = useQueryClient();

  return useMutation<MilestoneDetail, Error, MilestoneEditInput>({
    mutationFn: (input) => api.updateMilestone(roadmapId, milestoneId, input),
    onSuccess: (detail) => {
      queryClient.setQueryData(queryKeys.milestone(roadmapId, milestoneId), detail);
      void queryClient.invalidateQueries({ queryKey: queryKeys.roadmap(roadmapId) });
    },
  });
}

export function useSubmitAttempt(roadmapId: Uuid, milestoneId: Uuid) {
  const queryClient = useQueryClient();

  return useMutation<MarkedAttempt, Error, SubmitAttemptInput>({
    mutationFn: (input) => api.submitAttempt(roadmapId, milestoneId, input),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.attempts(roadmapId, milestoneId) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.roadmap(roadmapId) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.roadmaps() });
    },
  });
}

/**
 * Hides a Roadmap the Learner owns. Account management rather than content
 * editing — the web app still never creates or edits material.
 */
export function useDeleteRoadmap(roadmapId: Uuid) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: () => api.deleteRoadmap(roadmapId),
    onSuccess: () => {
      // Drop the Roadmap and everything under it, then re-read the list.
      queryClient.removeQueries({ queryKey: queryKeys.roadmap(roadmapId) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.roadmaps() });
    },
  });
}

export function useResetEnrollment(roadmapId: Uuid) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: () => api.resetEnrollment(roadmapId),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.roadmap(roadmapId) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.roadmaps() });
    },
  });
}

/* ---------------------------------------------------------------- sharing */

/** Freezes the current Draft into a new Published Version. Owner only. */
export function usePublishRoadmap(roadmapId: Uuid) {
  const queryClient = useQueryClient();

  return useMutation<PublishedVersion, Error, void>({
    mutationFn: () => api.publishRoadmap(roadmapId),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.roadmap(roadmapId) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.sharedRoadmap(roadmapId) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.roadmaps() });
    },
  });
}

/**
 * The latest Published Version of a Roadmap — what a share link resolves to.
 * Works for the owner (previewing) and for anyone else (deciding whether to
 * enroll, or already pinned). 404 means never published.
 */
export function useSharedRoadmap(roadmapId: Uuid) {
  return useQuery<SharedRoadmapDetail>({
    queryKey: queryKeys.sharedRoadmap(roadmapId),
    queryFn: ({ signal }) => api.getSharedRoadmap(roadmapId, signal),
    enabled: Boolean(roadmapId),
    retry: false,
  });
}

/** Pins to the latest Published Version. Non-owner only; sticky. */
export function useEnrollInShared(roadmapId: Uuid) {
  const queryClient = useQueryClient();

  return useMutation<Enrollment, Error, void>({
    mutationFn: () => api.enrollInShared(roadmapId),
    onSuccess: (enrollment) => {
      queryClient.setQueryData<SharedRoadmapDetail>(
        queryKeys.sharedRoadmap(roadmapId),
        (previous) => (previous ? { ...previous, enrollment } : previous),
      );
      // Now that they are pinned, it belongs on their own Roadmap list too.
      void queryClient.invalidateQueries({ queryKey: queryKeys.roadmaps() });
    },
  });
}
