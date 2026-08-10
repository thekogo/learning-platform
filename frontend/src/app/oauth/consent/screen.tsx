"use client";

import { useSearchParams } from "next/navigation";

import { ConsentScreen } from "@/components/oauth/consent-screen";

export function ConsentRoute() {
  // A repeated `?authorization_id=` is ambiguous, and picking one of two
  // requests is not a guess worth making on the screen that grants access.
  const values = useSearchParams().getAll("authorization_id");
  const authorizationId = values.length === 1 ? values[0] : null;

  return <ConsentScreen authorizationId={authorizationId} />;
}
