import type { ApiErrorBody } from "./types";

/**
 * Every non-2xx from the Go API arrives here. The contract guarantees
 * `{"error": {"code", "message"}}`; anything else is treated as a transport
 * fault and given a synthetic code.
 */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }

  get isUnauthorized(): boolean {
    return this.status === 401 || this.status === 403;
  }

  get isNotFound(): boolean {
    return this.status === 404;
  }

  /** A stale `expected_revision` — Editor Mode's save must reload, not retry blindly. */
  get isConflict(): boolean {
    return this.status === 409;
  }

  /** 5xx and network faults are worth retrying; 4xx is not. */
  get isRetryable(): boolean {
    return this.status === 0 || this.status >= 500;
  }
}

export function isApiError(value: unknown): value is ApiError {
  return value instanceof ApiError;
}

function isApiErrorBody(value: unknown): value is ApiErrorBody {
  if (typeof value !== "object" || value === null) return false;
  const candidate = (value as { error?: unknown }).error;
  if (typeof candidate !== "object" || candidate === null) return false;
  const { code, message } = candidate as { code?: unknown; message?: unknown };
  return typeof code === "string" && typeof message === "string";
}

export async function apiErrorFromResponse(response: Response): Promise<ApiError> {
  let body: unknown;
  try {
    body = await response.json();
  } catch {
    body = undefined;
  }

  if (isApiErrorBody(body)) {
    return new ApiError(response.status, body.error.code, body.error.message);
  }

  return new ApiError(
    response.status,
    `http_${response.status}`,
    response.statusText || `Request failed with status ${response.status}`,
  );
}

/** A message safe to show a Learner, whatever went wrong. */
export function readableError(error: unknown): string {
  if (isApiError(error)) {
    if (error.status === 0) {
      return "Could not reach the server. Check your connection and try again.";
    }
    if (error.isUnauthorized) {
      // A 401 on the sign-in form means bad credentials, not an expired
      // session, so the server's own message wins whenever there is one.
      return error.message || "Your session has expired. Sign in again to continue.";
    }
    return error.message;
  }
  if (error instanceof Error && error.message) return error.message;
  return "Something went wrong.";
}
