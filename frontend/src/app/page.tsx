"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { RouteFallback } from "@/components/route-params";
import { routes } from "@/lib/routes";

/**
 * The entry point sends the Learner to their Roadmaps.
 *
 * This redirects on the client rather than with `redirect()` from a Server
 * Component. In a static export there is no server to answer with a 307: the
 * redirect would be encoded into the prerendered payload and left to the
 * client runtime to interpret, which is a lot of machinery to trust for one
 * hop. `replace` keeps it out of the back-button history either way.
 */
export default function Home() {
  const router = useRouter();

  useEffect(() => {
    router.replace(routes.roadmaps());
  }, [router]);

  return <RouteFallback />;
}
