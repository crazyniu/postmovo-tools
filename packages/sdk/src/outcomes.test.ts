import { describe, expect, it } from "vitest";
import type { Post, PostVariant } from "./api.generated.js";
import { describeVariant, summarizePost } from "./outcomes.js";

const variant = (fields: Partial<PostVariant>) =>
  ({
    id: "v1",
    social_account_id: "a1",
    platform: "x",
    error_retryable: false,
    ...fields,
  }) as PostVariant;
const live = { status: "published", external_id: "77" };
const refused = { status: "failed", error_message: "Too long" };

describe("the outcome at one destination", () => {
  it.each([
    [{ status: "draft" }, "draft", "never", false],
    [{ status: "ready" }, "ready", "never", false],
    [{ status: "scheduled" }, "scheduled", "never", false],
    [{ status: "publishing" }, "publishing", "never", false],
    [live, "published", "never", false],
    [{ status: "published" }, "unknown", "reconcile-first", false],
    [refused, "failed", "never", false],
    [{ status: "failed", error_code: "gone" }, "failed", "never", false],
    [{ ...refused, error_retryable: true }, "failed", "after-delay", true],
    [
      { status: "failed", error_kind: "auth", error_http_status: 401 },
      "failed",
      "after-reconnect",
      false,
    ],
    [{ status: "failed", error_retryable: true }, "unknown", "reconcile-first", false],
    [{ status: "paused_by_network" }, "unknown", "reconcile-first", false],
  ])("%j is %s", (fields, state, disposition, retryable) => {
    expect(describeVariant(variant(fields))).toMatchObject({ state, disposition, retryable });
  });

  it("names the destination, the published post and the reason, only where there is one", () => {
    const address = "https://x.example/77";
    expect(describeVariant(variant({ ...live, external_url: address }))).toEqual({
      state: "published",
      variantId: "v1",
      socialAccountId: "a1",
      platform: "x",
      externalId: "77",
      externalUrl: address,
      retryable: false,
      disposition: "never",
    });
    expect(describeVariant(variant(refused)).errorMessage).toBe("Too long");
  });
});

describe("the outcome of a post", () => {
  const summary = (...fields: Partial<PostVariant>[]) =>
    summarizePost({ renditions: fields.map(variant) } as Post);

  it("is complete only when every destination has the post", () => {
    expect(summary(live, live)).toMatchObject({ status: "complete", total: 2, published: 2 });
    expect(summary(live, refused, { status: "published" }, { status: "ready" })).toMatchObject({
      status: "partial",
      total: 4,
      published: 1,
      failed: 1,
      unknown: 1,
      pending: 1,
    });
    expect(summary(refused).status).toBe("partial");
    expect(summary({ status: "publishing" }).status).toBe("pending");
    expect(summarizePost({ renditions: null } as Post)).toMatchObject({
      status: "pending",
      total: 0,
      outcomes: [],
    });
  });
});
