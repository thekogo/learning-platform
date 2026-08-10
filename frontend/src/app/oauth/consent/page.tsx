import type { Metadata } from "next";
import { Suspense } from "react";

import { RouteFallback } from "@/components/route-params";

import { ConsentRoute } from "./screen";

export const metadata: Metadata = {
  title: "Approve an Agent",
  description: "Decide whether an Agent may act as you on this account.",
};

/**
 * Where Supabase's OAuth server sends the Learner: Site URL + Authorization
 * Path, with an `authorization_id` query parameter (api-contract.md,
 * prerequisite 4). Set Site URL to this frontend's origin and Authorization
 * Path to `/oauth/consent`, or a Learner lands on a 404 mid-connection.
 *
 * There is no route guard here and none is wanted. The root layout wraps every
 * route in `<AuthGate>`, which swaps the whole tree for the sign-in screen when
 * there is no session and swaps it back when there is — without navigating, so
 * the address bar keeps this URL and its `authorization_id` across signing in.
 */
export default function ConsentPage() {
  return (
    <Suspense fallback={<RouteFallback />}>
      <ConsentRoute />
    </Suspense>
  );
}
