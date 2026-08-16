"use client";

import { useSearchParams } from "next/navigation";

import { MissingAddress, useRequiredParams } from "@/components/route-params";
import { SharedRoadmap } from "@/components/roadmaps/shared-roadmap";

export function SharedRoadmapScreen() {
  const params = useRequiredParams(useSearchParams(), ["roadmap"]);
  if (!params) return <MissingAddress />;
  return <SharedRoadmap roadmapId={params.roadmap} />;
}
