import { describe, expect, test } from "bun:test";

import { RESOURCES } from "../../../../nodes/PostMovo/v1/actions/table";
import { PostMovoV1 } from "../../../../nodes/PostMovo/v1/PostMovoV1.node";
import { fakeContext, ORIGIN } from "../../../fakeContext";

const id = (value: string) => ({ __rl: true, mode: "id", value });
const workspaceId = id("ws 1");
const linkId = id("l/1");
const postId = id("p1");
const link = { destination: "https://example.org/a" };

interface Example {
  given: Record<string, unknown>;
  sends: string;
  qs?: Record<string, unknown>;
  body?: unknown;
}

const examples: Record<string, Example> = {
  "account.getDestinationOptions": {
    given: { workspaceId, accountId: id("a/1"), regionCode: "TW" },
    sends: "GET /accounts/a%2F1/destination-options",
    qs: { region_code: "TW" },
  },
  "account.getMany": {
    given: { workspaceId },
    sends: "GET /accounts",
    qs: { workspace_id: "ws 1" },
  },
  "account.getProviderReadiness": {
    given: { workspaceId: "ws-from-expression" },
    sends: "GET /provider-readiness",
    qs: { workspace_id: "ws-from-expression" },
  },
  "account.lookupMentions": {
    given: { workspaceId, accountId: id("a1"), query: "ada" },
    sends: "GET /accounts/a1/mentions",
    qs: { query: "ada" },
  },
  "socialSet.get": { given: { workspaceId, socialSetId: id("s1") }, sends: "GET /social-sets/s1" },
  "socialSet.getMany": {
    given: { workspaceId },
    sends: "GET /social-sets",
    qs: { workspace_id: "ws 1" },
  },
  "job.get": { given: { jobId: "j1" }, sends: "GET /jobs/j1" },
  "media.getMany": {
    given: { workspaceId, search: "cover", limit: 7 },
    sends: "GET /media",
    qs: { workspace_id: "ws 1", search: "cover", limit: 7 },
  },
  "post.cancel": {
    given: { workspaceId, postId, expectedRevision: 3 },
    sends: "POST /publications/p1/cancel",
    body: { expected_revision: 3 },
  },
  "post.create": {
    given: {
      workspaceId,
      title: "Launch",
      sourceText: "We shipped.",
      accountIds: " a1, ,a2,",
      mediaIds: "m2,m1",
      sourceUrl: "",
      scheduledAt: "2027-01-09T10:00:00Z",
      advancedJson: '{"goal":"announce","title":"Loses","metadata":{"from":"n8n"}}',
    },
    sends: "POST /publications",
    body: {
      workspace_id: "ws 1",
      title: "Launch",
      source_text: "We shipped.",
      content_profile: "short_text",
      creation_preset: "post",
      social_account_ids: ["a1", "a2"],
      media: [{ media_id: "m2" }, { media_id: "m1" }],
      scheduled_at: "2027-01-09T10:00:00Z",
      goal: "announce",
      metadata: { from: "n8n" },
    },
  },
  "post.get": { given: { workspaceId, postId }, sends: "GET /publications/p1" },
  "post.getEvents": {
    given: { workspaceId, postId },
    sends: "GET /publications/p1/events",
    qs: { limit: 50 },
  },
  "post.getMany": {
    given: { workspaceId, status: "failed", search: "sale" },
    sends: "GET /publications",
    qs: { workspace_id: "ws 1", status: "failed", search: "sale", limit: 50 },
  },
  "post.publishNow": {
    given: { workspaceId, postId, expectedRevision: "3" },
    sends: "POST /publications/p1/publish-now",
    body: { expected_revision: 3 },
  },
  "post.retryFailedVariants": {
    given: { workspaceId, postId },
    sends: "POST /publications/p1/retry-failed",
  },
  "post.schedule": {
    given: { workspaceId, postId, expectedRevision: 3 },
    sends: "POST /publications/p1/schedule",
    body: { expected_revision: 3 },
  },
  "post.setVariants": {
    given: {
      workspaceId,
      postId,
      expectedRevision: 3,
      variantsJson: [{ social_account_id: "a1", body: "Short." }],
    },
    sends: "PUT /publications/p1",
    body: { expected_revision: 3, renditions: [{ social_account_id: "a1", body: "Short." }] },
  },
  "post.update": {
    given: { workspaceId, postId, expectedRevision: 3, title: "New", advancedJson: { goal: "g" } },
    sends: "PUT /publications/p1",
    body: { expected_revision: 3, title: "New", goal: "g" },
  },
  "post.validate": { given: { workspaceId, postId }, sends: "POST /publications/p1/validate" },
  "postingSchedule.getNextAvailableSlot": {
    given: { workspaceId },
    sends: "GET /posting-schedules/next-slot",
    qs: { workspace_id: "ws 1" },
  },
  "trackedLink.create": {
    given: {
      workspaceId,
      ...link,
      tags: "spring, sale",
      targetsJson: "[]",
      idempotencyKey: "row-7",
    },
    sends: "POST /workspaces/ws%201/links",
    body: { request_id: "row-7", links: [{ ...link, tags: ["spring", "sale"] }] },
  },
  "trackedLink.getMany": {
    given: { workspaceId, search: "spring" },
    sends: "GET /workspaces/ws%201/links",
    qs: { q: "spring", limit: 50 },
  },
  "trackedLink.getQrCode": {
    given: { workspaceId, linkId, format: "svg" },
    sends: "GET /workspaces/ws%201/links/l%2F1/qr",
    qs: { format: "svg" },
  },
  "trackedLink.getReport": {
    given: { workspaceId, postId },
    sends: "GET /workspaces/ws%201/links/report",
    qs: { publication_id: "p1", days: 30 },
  },
  "trackedLink.update": {
    given: {
      workspaceId,
      linkId,
      revision: 2,
      ...link,
      title: "",
      targetsJson: '[{"url":"https://example.org/b","weight":1}]',
    },
    sends: "PATCH /workspaces/ws%201/links/l%2F1",
    body: {
      revision: 2,
      status: "active",
      ...link,
      targets: [{ url: "https://example.org/b", weight: 1 }],
    },
  },
  "workspace.getMany": { given: {}, sends: "GET /workspaces" },
};

const run = async (action: string, given: Record<string, unknown>) => {
  const [resource, operation] = action.split(".");
  const list = RESOURCES.flatMap(({ value, actions }) =>
    value === resource ? actions.filter((entry) => entry.operation === operation) : [],
  )[0]?.list;
  const one = { id: "x", workspace_id: "ws 1" };
  const body = typeof list === "string" ? { [list]: [], total: 0 } : list ? [] : one;
  const { context, sent } = fakeContext({
    parameters: { resource, operation, ...given },
    answers: () => ({ body }),
  });
  await new PostMovoV1().execute.call(context);
  return sent;
};
const changesPost = /^post\.(cancel|publishNow|retryFailedVariants|schedule|setVariants|update)$/;

describe("the request of each action", () => {
  for (const [action, { given, sends, qs, body }] of Object.entries(examples)) {
    test(action, async () => {
      const sent = await run(action, given);
      const request = sent.pop()!;
      expect(sent.map(({ method, url }) => `${method} ${url}`)).toEqual(
        changesPost.test(action) ? [`GET ${ORIGIN}/api/v1/publications/p1`] : [],
      );
      expect(`${request.method} ${request.url}`).toBe(sends.replace(" /", ` ${ORIGIN}/api/v1/`));
      expect(request.qs).toEqual(qs);
      expect(request.body).toEqual(body);
      expect(request.options).toMatchObject({
        json: true,
        sendCredentialsOnCrossOriginRedirect: false,
      });
    });
  }

  test("is listed here for every action", () => {
    const actions = RESOURCES.flatMap(({ value, actions: entries }) =>
      entries.map(({ operation }) => `${value}.${operation}`),
    );
    // Uploading is several requests, see upload.test.ts.
    expect(Object.keys(examples).sort()).toEqual(
      actions.filter((action) => action !== "media.uploadBinary").sort(),
    );
  });
});

test("a new post has the delay of the workspace, or the one that was given", async () => {
  const delays = [undefined, -1, "-1", 0, 15];
  const sent = await Promise.all(
    delays.map((randomDelayMinutes) => run("post.create", { workspaceId, randomDelayMinutes })),
  );
  expect(sent.map(([{ body }]) => body.random_delay_minutes)).toEqual([
    undefined,
    undefined,
    undefined,
    0,
    15,
  ]);
});

describe("a field that cannot be right stops the action before anything is sent", () => {
  const cases: [string, string, Record<string, unknown>, string][] = [
    ["a JSON text that is none", "post.create", { advancedJson: "{goal}" }, "Advanced JSON"],
    ["a list where an object belongs", "post.create", { advancedJson: "[]" }, "Advanced JSON"],
    ["the empty object of the field", "post.setVariants", { variantsJson: "{}" }, "Variants JSON"],
    [
      "a revision that is a word",
      "post.schedule",
      { expectedRevision: "new" },
      "Expected Revision",
    ],
    ["a post that is not chosen", "post.get", { postId: id("") }, "Post is missing"],
    [
      "a workspace that is not chosen",
      "postingSchedule.getNextAvailableSlot",
      { workspaceId: { mode: "list", value: "" } },
      "Workspace is missing",
    ],
    ["no workspace for a post", "post.publishNow", { workspaceId: "" }, "Workspace is missing"],
    ["an ID that leads to another address", "post.get", { postId: id("..") }, "Post is not an ID"],
  ];
  for (const [name, action, given, message] of cases) {
    test(name, async () => {
      const [resource, operation] = action.split(".");
      const parameters = {
        resource,
        operation,
        workspaceId,
        postId,
        expectedRevision: 1,
        ...given,
      };
      const { context, sent } = fakeContext({ parameters, answers: [] });
      await expect(new PostMovoV1().execute.call(context)).rejects.toThrow(message);
      expect(sent).toEqual([]);
    });
  }
});
