import type { Metadata } from "next";
import { Suspense } from "react";

import { RouteFallback } from "@/components/route-params";

import { MilestoneScreen } from "./screen";

export const metadata: Metadata = {
  title: "Milestone",
};

/** The Milestone reader, addressed as `/milestones?id=…&mid=…` — see lib/routes.ts. */
export default function MilestonePage() {
  return (
    <Suspense fallback={<RouteFallback />}>
      <MilestoneScreen />
    </Suspense>
  );
}
