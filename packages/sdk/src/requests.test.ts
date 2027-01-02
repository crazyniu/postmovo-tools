import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { fakeServer, json, type Sent } from "../test/fake-server.js";
import type { PostMovo } from "./postmovo.js";

interface Example {
  call: (client: PostMovo) => Promise<unknown>;
  /** Method and address below `/api/v1`, escaped as it is sent. */
  sends: string;
  body?: unknown;
  answer?: unknown;
  gives?: unknown;
}

const post = { workspace_id: "ws", title: "T", source_text: "S", content_profile: "thread" };
const link = { destination: "https://example.org/a" };
const change = { ...link, revision: 3, status: "paused" as const };
const reply = { workspace_id: "ws", action: "reply" as const, message: "Thanks" };
const picture = { account_id: "a", output_profile: "x.image" };
const revision = { expected_revision: 4 };

const examples: Record<string, Example> = {
  "workspaces.list": {
    call: (client) => client.workspaces.list(),
    sends: "GET /workspaces",
    answer: null,
    gives: [],
  },
  "workspaces.create": {
    call: (client) => client.workspaces.create("Studio"),
    sends: "POST /workspaces",
    body: { name: "Studio" },
  },
  "accounts.list": {
    call: (client) => client.accounts.list("ws"),
    sends: "GET /accounts?workspace_id=ws",
    answer: null,
    gives: [],
  },
  "accounts.lookupMentions": {
    call: (client) => client.accounts.lookupMentions("a/1", "ada"),
    sends: "GET /accounts/a%2F1/mentions?query=ada",
  },
  "accounts.providers": {
    call: (client) => client.accounts.providers(),
    sends: "GET /accounts/providers",
    answer: null,
    gives: [],
  },
  "accounts.readiness": {
    call: (client) => client.accounts.readiness("ws"),
    sends: "GET /provider-readiness?workspace_id=ws",
    answer: { providers: null },
    gives: [],
  },
  "accounts.destinationOptions": {
    call: (client) => client.accounts.destinationOptions("a", { region_code: "TW", language: "" }),
    sends: "GET /accounts/a/destination-options?region_code=TW",
    answer: { options: { boards: null } },
    gives: { boards: [] },
  },
  "socialSets.list": {
    call: (client) => client.socialSets.list("ws"),
    sends: "GET /social-sets?workspace_id=ws",
    answer: null,
    gives: [],
  },
  "socialSets.get": {
    call: (client) => client.socialSets.get("s"),
    sends: "GET /social-sets/s",
  },
  "socialSets.resolveSettings": {
    call: (client) =>
      client.socialSets.resolveSettings({ social_account_id: "a", default_output_profile: "p" }),
    sends: "POST /social-sets/resolve-settings",
    body: { social_account_id: "a", default_output_profile: "p" },
  },
  "posts.list": {
    call: (client) =>
      client.posts.list({
        workspace_id: "ws",
        status: "failed",
        activity_bucket: "failed",
        content_profile: "story",
        platform: "x",
        account_ids: ["a", "b"],
        tag_ids: ["t"],
        calendar_from: "2027-01-01T00:00:00Z",
        calendar_before: "2027-02-01T00:00:00Z",
        limit: 10,
        offset: 20,
      }),
    sends:
      "GET /publications?workspace_id=ws&status=failed&activity_bucket=failed&content_profile=story&platform=x&account_ids=a%2Cb&tag_ids=t&calendar_from=2027-01-01T00%3A00%3A00Z&calendar_before=2027-02-01T00%3A00%3A00Z&limit=10&offset=20",
    answer: null,
    gives: [],
  },
  "posts.get": { call: (client) => client.posts.get("p"), sends: "GET /publications/p" },
  "posts.create": {
    call: (client) => client.posts.create(post),
    sends: "POST /publications",
    body: post,
  },
  "posts.update": {
    call: (client) => client.posts.update("p", { ...revision, title: "New" }),
    sends: "PUT /publications/p",
    body: { ...revision, title: "New" },
  },
  "posts.remove": {
    call: (client) => client.posts.remove("p", 4),
    sends: "DELETE /publications/p?confirm=true&expected_revision=4",
  },
  "posts.validate": {
    call: (client) => client.posts.validate("p"),
    sends: "POST /publications/p/validate",
    body: {},
    answer: { valid: false, issues: [] },
    gives: { valid: false, issues: [] },
  },
  "posts.schedule": {
    call: (client) => client.posts.schedule("p", 4),
    sends: "POST /publications/p/schedule",
    body: revision,
  },
  "posts.publishNow": {
    call: (client) => client.posts.publishNow("p", 4),
    sends: "POST /publications/p/publish-now",
    body: revision,
  },
  "posts.cancel": {
    call: (client) => client.posts.cancel("p", 4),
    sends: "POST /publications/p/cancel",
    body: revision,
  },
  "posts.retryFailed": {
    call: (client) => client.posts.retryFailed("p"),
    sends: "POST /publications/p/retry-failed",
  },
  "posts.events": {
    call: (client) => client.posts.events("p", 5),
    sends: "GET /publications/p/events?limit=5",
    answer: null,
    gives: [],
  },
  "posts.upsertVariants": {
    call: (client) => client.posts.upsertVariants("p", 4, [{ social_account_id: "a" }]),
    sends: "PUT /publications/p",
    body: { ...revision, renditions: [{ social_account_id: "a" }] },
  },
  "posts.deleteVariant": {
    call: (client) => client.posts.deleteVariant("p", "a", 4, "board-1"),
    sends:
      "DELETE /publications/p/renditions/a?confirm=true&expected_revision=4&target_key=board-1",
  },
  "posts.retryVariant": {
    call: (client) => client.posts.retryVariant("p", "a", "board-1"),
    sends: "POST /publications/p/renditions/a/retry?target_key=board-1",
  },
  "posts.wait": {
    call: (client) => client.posts.wait("p"),
    sends: "GET /publications/p",
    answer: { id: "p", status: "failed" },
    gives: { id: "p", status: "failed" },
  },
  "jobs.list": {
    call: (client) =>
      client.jobs.list({ workspace_id: "ws", status: "pending", limit: 1, offset: 2 }),
    sends: "GET /jobs?workspace_id=ws&status=pending&limit=1&offset=2",
    answer: null,
    gives: [],
  },
  "jobs.get": { call: (client) => client.jobs.get("j"), sends: "GET /jobs/j" },
  "jobs.wait": {
    call: (client) => client.jobs.wait("j"),
    sends: "GET /jobs/j",
    answer: { id: "j", status: "completed" },
    gives: { id: "j", status: "completed" },
  },
  "inbox.list": {
    call: (client) => client.inbox.list({ workspace_id: "ws", kind: "review", unread_only: true }),
    sends: "GET /engagement?workspace_id=ws&kind=review&unread_only=true",
  },
  "inbox.get": {
    call: (client) => client.inbox.get("ws", "i"),
    sends: "GET /engagement/i?workspace_id=ws",
  },
  "inbox.refresh": {
    call: (client) => client.inbox.refresh("ws"),
    sends: "POST /engagement/refresh",
    body: { workspace_id: "ws" },
  },
  "inbox.setState": {
    call: (client) => client.inbox.setState({ workspace_id: "ws", ids: ["i"], archived: true }),
    sends: "POST /engagement/state",
    body: { workspace_id: "ws", ids: ["i"], archived: true },
    gives: undefined,
  },
  "inbox.markRead": {
    call: (client) => client.inbox.markRead({ workspace_id: "ws", platform: "x" }),
    sends: "POST /engagement/read",
    body: { workspace_id: "ws", platform: "x" },
  },
  "inbox.act": {
    call: (client) => client.inbox.act("i", reply),
    sends: "POST /engagement/i/actions",
    body: reply,
  },
  "links.list": {
    call: (client) => client.links.list("ws", { q: "spring", origin: "post", limit: 5, offset: 5 }),
    sends: "GET /workspaces/ws/links?q=spring&origin=post&limit=5&offset=5",
  },
  "links.create": {
    call: (client) => client.links.create("ws", "order-1", [link]),
    sends: "POST /workspaces/ws/links",
    body: { request_id: "order-1", links: [link] },
    answer: { links: [{ id: "l" }] },
    gives: [{ id: "l" }],
  },
  "links.update": {
    call: (client) => client.links.update("ws", "l", change),
    sends: "PATCH /workspaces/ws/links/l",
    body: change,
  },
  "links.qr": {
    call: (client) => client.links.qr("ws", "l"),
    sends: "GET /workspaces/ws/links/l/qr?format=png",
    answer: { data_url: "data:image/png;base64,AA==" },
    gives: "data:image/png;base64,AA==",
  },
  "links.report": {
    call: (client) => client.links.report("ws", { link_id: "l", publication_id: "p", days: 7 }),
    sends: "GET /workspaces/ws/links/report?link_id=l&publication_id=p&days=7",
  },
  "media.list": {
    call: (client) => client.media.list("ws", 9),
    sends: "GET /media?workspace_id=ws&limit=9",
    answer: { media: null },
    gives: { media: [], total: 0 },
  },
  "media.prepareImage": {
    call: (client) => client.media.prepareImage("m", picture),
    sends: "POST /media/m/prepare-image",
    body: picture,
  },
  "media.remove": {
    call: (client) => client.media.remove("m"),
    sends: "DELETE /media/m",
    gives: undefined,
  },
  "media.usage": { call: (client) => client.media.usage("m"), sends: "GET /media/m/usage" },
};

describe("each call sends one request, which the API describes", () => {
  it.each(Object.entries(examples))("%s", async (_name, example) => {
    const { client, sent } = fakeServer([
      json(example.answer === undefined ? { id: "same" } : example.answer),
    ]);
    const result = await example.call(client());
    expect(sent).toHaveLength(1);
    const [request] = sent as [Sent];
    const address = request.url.replace("https://post.example/api/v1", "");
    expect(`${request.method} ${address}`).toBe(example.sends);
    expect(request.body).toEqual(example.body);
    expect(result).toEqual("gives" in example ? example.gives : { id: "same" });
    expect(unknownParts(request)).toEqual([]);
  });

  it("is listed here for every method of the client", () => {
    const client = fakeServer([]).client() as unknown as Record<string, object>;
    const calls = Object.entries(client).flatMap(([resource, methods]) =>
      Object.getOwnPropertyNames(Object.getPrototypeOf(methods))
        .filter((name) => name !== "constructor")
        .map((name) => `${resource}.${name}`),
    );
    // Uploading is several requests, see upload.test.ts.
    expect(Object.keys(examples).sort()).toEqual(
      calls.filter((name) => name !== "media.upload").sort(),
    );
  });
});

it("a new post carries the name its caller gave it", async () => {
  const { client, sent } = fakeServer(() => json({ id: "p" }));
  await client().posts.create(post, { idempotencyKey: "row-1" });
  await client().posts.create(post);
  expect(sent.map(({ headers }) => headers["Idempotency-Key"])).toEqual(["row-1", undefined]);
});

it("a post that is not valid throws only when that is asked for", async () => {
  const issues = [{ message: "Too long" }, { message: "No picture" }];
  const { client } = fakeServer(() => json({ valid: false, issues }));
  expect(await client().posts.validate("p")).toEqual({ valid: false, issues });
  await expect(client().posts.validate("p", { throwOnInvalid: true })).rejects.toMatchObject({
    code: "validation",
    message: "Too long; No picture",
    details: { valid: false, issues },
  });
});

interface Operation {
  parameters?: { name: string; in: string }[];
  requestBody?: { content: Record<string, { schema: { $ref: string } }> };
}

const contract = JSON.parse(
  readFileSync(new URL("../../../apps/web/openapi.json", import.meta.url), "utf8"),
) as {
  paths: Record<string, Record<string, Operation>>;
  components: { schemas: Record<string, { properties: object }> };
};

/** What the API does not know of a request: its path, a query name or a field of its body. */
function unknownParts(request: Sent): string[] {
  const parts = request.path.replace("/api/v1/", "").split("/");
  const paths = Object.entries(contract.paths)
    .filter(([path]) => {
      const wanted = path.slice(1).split("/");
      return (
        wanted.length === parts.length &&
        wanted.every((part, index) => part.startsWith("{") || part === parts[index])
      );
    })
    // `/links/report` is meant before `/links/{id}`.
    .sort(([a], [b]) => a.split("{").length - b.split("{").length);
  const operation = paths[0]?.[1][request.method.toLowerCase()];
  if (!operation) return [`${request.method} ${request.path}`];
  const names = (operation.parameters ?? []).map(({ name }) => name);
  const query = Object.keys(request.query).filter((name) => !names.includes(name));
  const schema = operation.requestBody?.content["application/json"]?.schema.$ref.split("/").at(-1);
  const fields = schema ? Object.keys(contract.components.schemas[schema]!.properties) : [];
  const body = Object.keys((request.body as object | undefined) ?? {});
  return [...query, ...body.filter((name) => !fields.includes(name))];
}
