import { describe, expect, it } from "vitest";
import { type CreatePostInput, summarizePost } from "../index.js";
import { MockPostMovo, type MockScenario } from "./index.js";

const input: CreatePostInput = {
  workspace_id: "ws",
  title: "Launch",
  content_profile: "short_text",
  source_text: "We shipped.",
  social_account_ids: ["a1", "a2", "a3"],
};
const start = async (scenario?: MockScenario) => {
  const mock = new MockPostMovo(scenario);
  return { mock, draft: await mock.posts.create(input) };
};
const once = { timeoutMs: 0 };

describe("publishing in each scenario", () => {
  it("immediate-success puts the post everywhere at once", async () => {
    const { mock, draft } = await start();
    const { job_id: job } = await mock.posts.publishNow(draft.id, draft.revision);
    expect(await mock.jobs.wait(job!, once)).toMatchObject({ id: "job-1", status: "completed" });
    const post = await mock.posts.wait(draft.id, once);
    expect(summarizePost(post)).toMatchObject({ status: "complete", published: 3 });
    expect(post.renditions?.[1]).toMatchObject({
      id: "pub-1-r1",
      platform: "mock",
      external_id: "mock-post-pub-1-1",
      external_url: "https://mock.test/posts/mock-post-pub-1-1",
      published_at: "2026-01-01T00:00:00.000Z",
    });
  });

  it("processing-then-success leaves post and job open until advance()", async () => {
    const { mock, draft } = await start("processing-then-success");
    const { job_id: job } = await mock.posts.publishNow(draft.id, draft.revision);
    await expect(mock.posts.wait(draft.id, once)).rejects.toMatchObject({ code: "timeout" });
    await expect(mock.jobs.wait(job!, once)).rejects.toMatchObject({ code: "timeout" });
    mock.advance();
    expect((await mock.posts.wait(draft.id, once)).status).toBe("published");
    expect((await mock.jobs.wait(job!, once)).status).toBe("completed");
  });

  it("mixed-success-failure publishes the first alone, and retryFailed the others", async () => {
    const { mock, draft } = await start("mixed-success-failure");
    const { job_id: job } = await mock.posts.publishNow(draft.id, draft.revision);
    await expect(mock.jobs.wait(job!, once)).rejects.toMatchObject({ code: "operation_failed" });
    const post = await mock.posts.wait(draft.id, once);
    expect(post.status).toBe("failed");
    const outcomes = summarizePost(post).outcomes.map(({ state, retryable }) => [state, retryable]);
    expect(outcomes).toEqual([
      ["published", false],
      ["failed", true],
      ["failed", true],
    ]);
    await mock.posts.retryFailed(draft.id);
    const after = await mock.posts.get(draft.id);
    expect(after.status).toBe("published");
    expect(summarizePost(after)).toMatchObject({ status: "complete", published: 3 });
  });

  it.each([
    ["rate-limited", { code: "rate_limited", retryAfterMs: 1_000 }],
    ["reconnect-required", { code: "unauthorized", disposition: "after-reconnect" }],
    ["ambiguous-accept", { code: "ambiguous", disposition: "reconcile-first" }],
  ] as const)("%s throws and changes nothing", async (scenario, error) => {
    const { mock, draft } = await start(scenario);
    await expect(mock.posts.publishNow(draft.id, draft.revision)).rejects.toMatchObject(error);
    expect(await mock.posts.get(draft.id)).toEqual(draft);
    expect(await mock.jobs.list()).toEqual([]);
    mock.setScenario("immediate-success");
    expect(mock.scenario).toBe("immediate-success");
    await mock.posts.publishNow(draft.id, draft.revision);
  });
});

describe("a post of the mock", () => {
  it("takes over everything an update names, and keeps the rest", async () => {
    const { mock, draft } = await start();
    const time = "2027-03-01T09:00:00Z";
    const changed = await mock.posts.update(draft.id, {
      expected_revision: draft.revision,
      source_text: "We shipped more.",
      scheduled_at: time,
      goal: "announce",
    });
    expect(changed).toMatchObject({
      title: "Launch",
      source_text: "We shipped more.",
      scheduled_at: time,
      goal: "announce",
      revision: draft.revision + 1,
    });
    expect(changed.renditions?.map(({ body }) => body)).toEqual(Array(3).fill("We shipped more."));
    const cleared = await mock.posts.update(draft.id, { force: true, clear_schedule: true });
    expect(cleared.scheduled_at).toBeUndefined();
  });

  it("refuses a stale revision, unless an update is forced", async () => {
    const { mock, draft } = await start();
    const { id } = draft;
    const { revision } = await mock.posts.schedule(id, draft.revision);
    expect(revision).toBe(draft.revision + 1);
    const stale = [
      mock.posts.update(id, { expected_revision: draft.revision, title: "Late" }),
      mock.posts.publishNow(id, draft.revision),
      mock.posts.cancel(id, draft.revision),
      mock.posts.upsertVariants(id, draft.revision, []),
      mock.posts.remove(id, draft.revision),
    ];
    for (const call of stale) await expect(call).rejects.toMatchObject({ code: "conflict" });
    const forced = await mock.posts.update(id, { force: true, title: "Now" });
    expect(forced.title).toBe("Now");
  });

  it("goes from draft to scheduled and back, with its job", async () => {
    const { mock, draft } = await start();
    const { revision } = await mock.posts.schedule(draft.id, draft.revision);
    expect(await mock.jobs.list({ status: "pending" })).toHaveLength(1);
    await mock.posts.cancel(draft.id, revision!);
    expect(await mock.posts.get(draft.id)).toMatchObject({ status: "draft" });
    expect(await mock.jobs.list()).toEqual([]);
  });

  it("is a copy, so a test cannot change the mock by accident", async () => {
    const { mock, draft } = await start();
    draft.title = "Changed outside";
    draft.renditions!.length = 0;
    const [listed] = await mock.posts.list({ workspace_id: "ws" });
    expect(listed).toMatchObject({ title: "Launch" });
    expect(listed?.renditions).toHaveLength(3);
  });

  it("has one variant for the mock's own account when none is named", async () => {
    const mock = new MockPostMovo();
    const { renditions } = await mock.posts.create({ ...input, social_account_ids: [] });
    expect(renditions?.map((variant) => variant.social_account_id)).toEqual(["acc_mock"]);
  });

  it("gets the variants that are sent, with their own text", async () => {
    const { mock, draft } = await start();
    const post = await mock.posts.upsertVariants(draft.id, draft.revision, [
      { social_account_id: "a9", body: "Short." },
    ]);
    expect(post.renditions).toHaveLength(1);
    expect(post.renditions?.[0]).toMatchObject({ id: "pub-1-r0", body: "Short.", title: "Launch" });
  });

  it("that is not there is not_found, and lists show only what was asked for", async () => {
    const { mock, draft } = await start();
    await mock.posts.create({ ...input, workspace_id: "other" });
    await mock.posts.create({ ...input, title: "Second" });
    const titles = async (query: object) =>
      (await mock.posts.list({ workspace_id: "ws", ...query })).map(({ title }) => title);
    expect(await titles({})).toEqual(["Second", "Launch"]);
    expect(await titles({ limit: 1, offset: 1 })).toEqual(["Launch"]);
    expect(await titles({ status: "published" })).toEqual([]);
    await mock.posts.remove(draft.id, draft.revision);
    await expect(mock.posts.get(draft.id)).rejects.toMatchObject({ code: "not_found" });
    await expect(mock.jobs.get("job-9")).rejects.toMatchObject({ code: "not_found" });
  });
});

it("the history lists every operation and every read, and reset starts anew", async () => {
  const { mock, draft } = await start();
  await mock.posts.validate(draft.id);
  await mock.posts.publishNow(draft.id, draft.revision);
  await mock.posts.wait(draft.id, once);
  expect(mock.history()).toEqual([
    { sequence: 1, operation: "posts.create", postId: "pub-1" },
    { sequence: 2, operation: "posts.validate", postId: "pub-1" },
    { sequence: 3, operation: "posts.publishNow", postId: "pub-1" },
    { sequence: 4, operation: "posts.get", postId: "pub-1" },
  ]);
  const events = await mock.posts.events(draft.id);
  expect(events.map(({ type }) => type)).toEqual(["published", "created"]);
  mock.reset();
  expect(mock.history()).toEqual([]);
  expect((await mock.posts.create(input)).id).toBe("pub-1");
});

it("makes one draft of calls with the same idempotency key", async () => {
  const mock = new MockPostMovo();
  const first = await mock.posts.create(input, { idempotencyKey: "row-1" });
  expect(await mock.posts.create(input, { idempotencyKey: "row-1" })).toEqual(first);
  expect((await mock.posts.create(input, { idempotencyKey: "row-2" })).id).not.toBe(first.id);
});
