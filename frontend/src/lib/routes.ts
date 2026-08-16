/**
 * Every in-app URL, built in one place.
 *
 * The ids live in the query string rather than the path — `/roadmaps/detail?id=…`
 * and not `/roadmaps/{id}` — because this app is deployed as a static export
 * (`output: 'export'`), and a static export cannot serve a dynamic segment it
 * could not enumerate at build time. Roadmap and Milestone ids belong to one
 * Learner and do not exist when the build runs, so there is nothing to
 * enumerate. Next.js refuses such a route outright rather than half-working.
 *
 * Keeping the shape here means the trade is paid once. Nothing else in the app
 * writes a URL by hand, so moving back to path segments — if this ever runs on
 * a server again — is an edit to this file and to the route folders, not a
 * search across components.
 */

const q = (params: Record<string, string>) =>
  new URLSearchParams(params).toString();

export const routes = {
  /** The Roadmap list. The Learner's home. */
  roadmaps: () => "/roadmaps",

  /** One Roadmap with its Milestones. */
  roadmap: (roadmapId: string) => `/roadmaps/detail?${q({ id: roadmapId })}`,

  /**
   * A shared Roadmap: its latest Published Version, viewable by its owner
   * (previewing what they published) or by anyone else (deciding whether to
   * enroll, or already pinned). This is the page a share link opens to.
   */
  shared: (roadmapId: string) => `/shared?${q({ roadmap: roadmapId })}`,

  /** The Milestone reader. */
  milestone: (roadmapId: string, milestoneId: string) =>
    `/milestones?${q({ id: roadmapId, mid: milestoneId })}`,

  /** The Quiz for a Milestone. */
  quiz: (roadmapId: string, milestoneId: string) =>
    `/quiz?${q({ id: roadmapId, mid: milestoneId })}`,

  /** Onboarding: how to point an Agent at this account. */
  connect: () => "/connect",

  /**
   * Where Supabase's OAuth server sends the Learner. This one is not ours to
   * choose freely: it must match the Authorization Path configured on the
   * project (api-contract.md, prerequisite 4).
   */
  consent: (authorizationId: string) =>
    `/oauth/consent?${q({ authorization_id: authorizationId })}`,
} as const;
