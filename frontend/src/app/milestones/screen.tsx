"use client";

import { useSearchParams } from "next/navigation";

import { MilestoneReader } from "@/components/milestone/milestone-reader";
import { MissingAddress, useRequiredParams } from "@/components/route-params";

export function MilestoneScreen() {
  const params = useRequiredParams(useSearchParams(), ["id", "mid"]);
  if (!params) return <MissingAddress />;
  return <MilestoneReader roadmapId={params.id} milestoneId={params.mid} />;
}
