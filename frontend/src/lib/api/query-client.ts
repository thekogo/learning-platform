import { MutationCache, QueryCache, QueryClient } from "@tanstack/react-query";

import { isApiError } from "./errors";
import { queryKeys } from "./keys";

/**
 * The app's real query client, in its own module so tests exercise the same
 * error handling the browser does rather than a simplified stand-in.
 */
export function makeQueryClient(): QueryClient {
  /**
   * A 401 from anywhere means the `lp_session` cookie is gone or expired.
   * Marking the session query as signed-out is all it takes: the auth gate is
   * driven by that one value, so the whole app falls back to the sign-in screen
   * without any route guard or redirect.
   */
  const onError = (error: unknown) => {
    if (isApiError(error) && error.status === 401) {
      client.setQueryData(queryKeys.session(), null);
    }
  };

  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        gcTime: 5 * 60_000,
        refetchOnWindowFocus: false,
        retry: (failureCount, error) => {
          // 4xx will not become 2xx by asking again.
          if (isApiError(error) && !error.isRetryable) return false;
          return failureCount < 2;
        },
      },
      mutations: { retry: false },
    },
  });

  return client;
}
