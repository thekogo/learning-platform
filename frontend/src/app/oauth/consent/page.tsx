import type { Metadata } from "next";

import { ConsentScreen } from "@/components/oauth/consent-screen";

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
export default async function ConsentPage({
  searchParams,
}: {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}) {
  const { authorization_id: value } = await searchParams;

  // A repeated `?authorization_id=` is ambiguous, and picking one of two
  // requests is not a guess worth making on the screen that grants access.
  const authorizationId = typeof value === "string" ? value : null;

  return <ConsentScreen authorizationId={authorizationId} />;
}
