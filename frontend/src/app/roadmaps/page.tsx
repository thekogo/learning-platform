import type { Metadata } from "next";

import { RoadmapList } from "@/components/roadmaps/roadmap-list";

export const metadata: Metadata = {
  title: "Your Roadmaps",
  description: "Every Roadmap your Agent has authored into this account, with your progress.",
};

export default function RoadmapsPage() {
  return <RoadmapList />;
}
