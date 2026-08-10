"use client";

import { useSearchParams } from "next/navigation";

import { QuizRunner } from "@/components/quiz/quiz-runner";
import { MissingAddress, useRequiredParams } from "@/components/route-params";

export function QuizScreen() {
  const params = useRequiredParams(useSearchParams(), ["id", "mid"]);
  if (!params) return <MissingAddress />;
  return <QuizRunner roadmapId={params.id} milestoneId={params.mid} />;
}
