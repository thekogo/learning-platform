import type { Metadata } from "next";
import { Suspense } from "react";

import { RouteFallback } from "@/components/route-params";

import { SharedRoadmapScreen } from "./screen";

export const metadata: Metadata = {
  title: "Shared Roadmap",
};

/** A shared Roadmap, addressed as `/shared?roadmap=…` — see lib/routes.ts. */
export default function SharedRoadmapPage() {
  return (
    <Suspense fallback={<RouteFallback />}>
      <SharedRoadmapScreen />
    </Suspense>
  );
}
