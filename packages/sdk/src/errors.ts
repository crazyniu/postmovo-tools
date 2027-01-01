export type PostMovoErrorCode =
  | "missing_config"
  | "unauthorized"
  | "payment_required"
  | "forbidden"
  | "not_found"
  | "conflict"
  | "validation"
  | "rate_limited"
  | "server"
  | "operation_failed"
  | "ambiguous"
  | "timeout"
  | "network";

/**
 * What an automation may do next: nothing, wait and repeat, connect the account
 * again, or read the state first because the request may have worked.
 */
export type PostMovoRetryDisposition =
  | "never"
  | "after-delay"
  | "after-reconnect"
  | "reconcile-first";

const DISPOSITIONS: Record<PostMovoErrorCode, PostMovoRetryDisposition> = {
  missing_config: "never",
  unauthorized: "after-reconnect",
  payment_required: "never",
  forbidden: "never",
  not_found: "never",
  conflict: "never",
  validation: "never",
  rate_limited: "after-delay",
  server: "after-delay",
  operation_failed: "never",
  ambiguous: "reconcile-first",
  timeout: "after-delay",
  network: "after-delay",
};

const CODES: Record<number, PostMovoErrorCode> = {
  401: "unauthorized",
  402: "payment_required",
  403: "forbidden",
  404: "not_found",
  // These two mean "ask again", unlike the rest of the 4xx.
  408: "network",
  409: "conflict",
  425: "network",
  429: "rate_limited",
};

export function dispositionFor(code: PostMovoErrorCode): PostMovoRetryDisposition {
  return DISPOSITIONS[code];
}

function codeFor(status: number | undefined): PostMovoErrorCode {
  if (status === undefined) return "network";
  const code = CODES[status];
  if (code) return code;
  if (status >= 500) return "server";
  return status >= 400 ? "validation" : "network";
}

export interface PostMovoErrorOptions {
  status?: number | undefined;
  /** Follows from the status when it is left out. */
  code?: PostMovoErrorCode | undefined;
  details?: unknown;
  retryAfterMs?: number | undefined;
  cause?: unknown;
}

/** Every failure of this package. `code` says what happened, `disposition` what may follow. */
export class PostMovoError extends Error {
  override readonly name = "PostMovoError";
  readonly status?: number;
  readonly code: PostMovoErrorCode;
  readonly details: unknown;
  /** How long the server asks to wait, at most 60 seconds. */
  readonly retryAfterMs?: number;

  constructor(message: string, options: PostMovoErrorOptions = {}) {
    super(message, options.cause === undefined ? undefined : { cause: options.cause });
    this.code = options.code ?? codeFor(options.status);
    this.details = options.details;
    if (options.status !== undefined) this.status = options.status;
    if (options.retryAfterMs !== undefined) this.retryAfterMs = options.retryAfterMs;
  }

  /** Whether the same request may be sent again after a pause. */
  get retryable(): boolean {
    return this.disposition === "after-delay";
  }

  get disposition(): PostMovoRetryDisposition {
    return dispositionFor(this.code);
  }

  toJSON(): Record<string, unknown> {
    const { name, message, code, status, retryAfterMs, disposition, details } = this;
    return { name, message, code, status, retryAfterMs, disposition, details };
  }
}

export const invalid = (message: string, details?: unknown): PostMovoError =>
  new PostMovoError(message, { code: "validation", details });
