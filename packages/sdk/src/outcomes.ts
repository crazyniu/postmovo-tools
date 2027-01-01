import type { Post, PostVariant } from "./api.generated.js";
import type { PostMovoRetryDisposition } from "./errors.js";

/** `unknown`: what happened at the network is not certain, look before repeating. */
export type VariantOutcomeState =
  | "draft"
  | "ready"
  | "scheduled"
  | "publishing"
  | "published"
  | "failed"
  | "unknown";

export interface VariantOutcome {
  state: VariantOutcomeState;
  variantId: string;
  socialAccountId: string;
  platform: string;
  externalId?: string;
  externalUrl?: string;
  errorMessage?: string;
  retryable: boolean;
  disposition: PostMovoRetryDisposition;
}

export type PostOutcomeStatus = "pending" | "complete" | "partial";

export interface PostOutcomeSummary {
  status: PostOutcomeStatus;
  total: number;
  published: number;
  failed: number;
  pending: number;
  unknown: number;
  outcomes: VariantOutcome[];
}

type Verdict = Pick<VariantOutcome, "state" | "retryable" | "disposition">;

const UNCERTAIN: Verdict = { state: "unknown", retryable: false, disposition: "reconcile-first" };

/** What became of a post at one destination. */
export function describeVariant(variant: PostVariant): VariantOutcome {
  return {
    ...verdict(variant),
    variantId: variant.id,
    socialAccountId: variant.social_account_id,
    platform: variant.platform,
    ...(variant.external_id ? { externalId: variant.external_id } : {}),
    ...(variant.external_url ? { externalUrl: variant.external_url } : {}),
    ...(variant.error_message ? { errorMessage: variant.error_message } : {}),
  };
}

/** What became of a post at all of its destinations. */
export function summarizePost(post: Post): PostOutcomeSummary {
  const outcomes = (post.renditions ?? []).map(describeVariant);
  const count = (state: VariantOutcomeState) =>
    outcomes.filter((outcome) => outcome.state === state).length;
  const total = outcomes.length;
  const [published, failed, unknown] = [count("published"), count("failed"), count("unknown")];
  const pending = total - published - failed - unknown;
  let status: PostOutcomeStatus = pending === total ? "pending" : "partial";
  if (total > 0 && published === total) status = "complete";
  return { status, total, published, failed, pending, unknown, outcomes };
}

function verdict(variant: PostVariant): Verdict {
  switch (variant.status) {
    case "draft":
    case "ready":
    case "scheduled":
    case "publishing":
      return {
        state: variant.status as VariantOutcomeState,
        retryable: false,
        disposition: "never",
      };
    case "published":
      return variant.external_id
        ? { state: "published", retryable: false, disposition: "never" }
        : UNCERTAIN;
    case "failed":
      return failure(variant);
    default:
      return UNCERTAIN;
  }
}

function failure(variant: PostVariant): Verdict {
  if (!variant.error_message && !variant.error_code && !variant.error_kind) return UNCERTAIN;
  if (variant.error_http_status === 401) {
    return { state: "failed", retryable: false, disposition: "after-reconnect" };
  }
  return variant.error_retryable
    ? { state: "failed", retryable: true, disposition: "after-delay" }
    : { state: "failed", retryable: false, disposition: "never" };
}
