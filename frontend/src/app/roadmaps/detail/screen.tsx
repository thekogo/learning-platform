"use client";

import { useSearchParams } from "next/navigation";

import { MissingAddress, useRequiredParams } from "@/components/route-params";
import { RoadmapDetail } from "@/components/roadmaps/roadmap-detail";

export function RoadmapDetailScreen() {
  const params = useRequiredParams(useSearchParams(), ["id"]);
  if (!params) return <MissingAddress />;
  return <RoadmapDetail roadmapId={params.id} />;
}
