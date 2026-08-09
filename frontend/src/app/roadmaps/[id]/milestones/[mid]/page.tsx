import type { Metadata } from "next";

import { MilestoneReader } from "@/components/milestone/milestone-reader";

export const metadata: Metadata = {
  title: "Milestone",
};

export default async function MilestonePage({
  params,
}: {
  params: Promise<{ id: string; mid: string }>;
}) {
  const { id, mid } = await params;
  return <MilestoneReader roadmapId={id} milestoneId={mid} />;
}
