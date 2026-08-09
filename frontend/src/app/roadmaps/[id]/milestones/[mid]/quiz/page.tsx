import type { Metadata } from "next";

import { QuizRunner } from "@/components/quiz/quiz-runner";

export const metadata: Metadata = {
  title: "Quiz",
};

export default async function QuizPage({
  params,
}: {
  params: Promise<{ id: string; mid: string }>;
}) {
  const { id, mid } = await params;
  return <QuizRunner roadmapId={id} milestoneId={mid} />;
}
