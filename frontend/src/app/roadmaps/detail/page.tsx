import type { Metadata } from "next";
import { Suspense } from "react";

import { RouteFallback } from "@/components/route-params";

import { RoadmapDetailScreen } from "./screen";

export const metadata: Metadata = {
  title: "Roadmap",
};

/**
 * One Roadmap, addressed as `/roadmaps/detail?id=…`.
 *
 * The id is a query parameter rather than a path segment because this app is
 * built as a static export; `lib/routes.ts` carries the reasoning. The page
 * stays a Server Component so it keeps its metadata, and the Suspense boundary
 * is what lets the client read the query string under static rendering.
 */
export default function RoadmapDetailPage() {
  return (
    <Suspense fallback={<RouteFallback />}>
      <RoadmapDetailScreen />
    </Suspense>
  );
}
