import type { Uuid } from "./types";

/** One place where every cache key is spelled, so invalidation is not guesswork. */
export const queryKeys = {
  session: () => ["auth", "session"] as const,
  authorizationRequest: (authorizationId: Uuid) =>
    ["oauth", "authorization", authorizationId] as const,
  connectionStatus: () => ["connection-status"] as const,
  roadmaps: () => ["roadmaps"] as const,
  roadmap: (roadmapId: Uuid) => ["roadmaps", roadmapId] as const,
  milestone: (roadmapId: Uuid, milestoneId: Uuid) =>
    ["roadmaps", roadmapId, "milestones", milestoneId] as const,
  quiz: (roadmapId: Uuid, milestoneId: Uuid) =>
    ["roadmaps", roadmapId, "milestones", milestoneId, "quiz"] as const,
  attempts: (roadmapId: Uuid, milestoneId: Uuid) =>
    ["roadmaps", roadmapId, "milestones", milestoneId, "attempts"] as const,
  attempt: (roadmapId: Uuid, milestoneId: Uuid, attemptId: Uuid) =>
    ["roadmaps", roadmapId, "milestones", milestoneId, "attempts", attemptId] as const,
  sharedRoadmap: (roadmapId: Uuid) => ["roadmaps", roadmapId, "shared"] as const,
};
