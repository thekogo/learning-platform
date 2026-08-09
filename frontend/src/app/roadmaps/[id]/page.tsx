import type { Metadata } from "next";

import { RoadmapDetail } from "@/components/roadmaps/roadmap-detail";

export const metadata: Metadata = {
  title: "Roadmap",
};

export default async function RoadmapPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <RoadmapDetail roadmapId={id} />;
}
