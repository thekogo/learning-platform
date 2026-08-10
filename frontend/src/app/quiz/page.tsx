import type { Metadata } from "next";
import { Suspense } from "react";

import { RouteFallback } from "@/components/route-params";

import { QuizScreen } from "./screen";

export const metadata: Metadata = {
  title: "Quiz",
};

/** The Quiz, addressed as `/quiz?id=…&mid=…` — see lib/routes.ts. */
export default function QuizPage() {
  return (
    <Suspense fallback={<RouteFallback />}>
      <QuizScreen />
    </Suspense>
  );
}
