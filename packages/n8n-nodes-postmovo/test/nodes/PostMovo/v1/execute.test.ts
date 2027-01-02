import { describe, expect, test } from "bun:test";

import { PostMovoV1 } from "../../../../nodes/PostMovo/v1/PostMovoV1.node";
import { serverOrigin } from "../../../../nodes/PostMovo/v1/transport";
import { fakeContext, refusal } from "../../../fakeContext";

type Settings = Parameters<typeof fakeContext>[0];

const action = (name: string, given: Record<string, unknown> = {}) => {
  const [resource, operation] = name.split(".");
  return { resource, operation, workspaceId: "ws", postId: "p1", linkId: "l1", ...given };
};
const execute = async (settings: Settings) => {
  const { context, sent } = fakeContext(settings);
  const outcome = await new PostMovoV1().execute.call(context).then(
    ([items]) => ({ items, error: undefined }),
    (error: Error) => ({ items: undefined, error }),
  );
  return { ...outcome, sent };
};
const keysOf = (sent: { headers: Record<string, string> }[]) =>
  sent.map(({ headers }) => headers["Idempotency-Key"]);
const busy = (seconds = "0") => refusal(503, { detail: "Busy" }, { "retry-after": seconds });

describe("the address of the server", () => {
  test("may have spaces and a slash at its end", () => {
    expect(serverOrigin(" https://post.example/ ")).toBe("https://post.example");
    expect(serverOrigin("http://localhost:8080")).toBe("http://localhost:8080");
  });

  test("with a path, a key or without http is refused with what to enter", () => {
    for (const path of ["/v1", "/api", "/api/v1/", "/?a=1", "/#top"]) {
      expect(() => serverOrigin(`https://post.example${path}`)).toThrow(
        "enter https://post.example",
      );
    }
    expect(() => serverOrigin("https://me:key@post.example")).toThrow("enter https://post.example");
    for (const other of ["", "post.example", "ftp://post.example"]) {
      expect(() => serverOrigin(other)).toThrow("Base URL must");
    }
  });
});

describe("the results", () => {
  test("are linked to the item they come from", async () => {
    const { items } = await execute({
      parameters: [action("account.getMany"), action("account.getMany")],
      answers: [{ body: [{ id: "a" }, { id: "b" }] }, { body: ["plain", null] }],
    });
    expect(items).toEqual([
      { json: { id: "a" }, pairedItem: { item: 0 } },
      { json: { id: "b" }, pairedItem: { item: 0 } },
      { json: { value: "plain" }, pairedItem: { item: 1 } },
      { json: { value: null }, pairedItem: { item: 1 } },
    ]);
  });

  test("of new tracked links are the links", async () => {
    const { items } = await execute({
      parameters: action("trackedLink.create", { destination: "https://example.org" }),
      answers: [{ body: { links: [{ id: "l1" }] } }],
    });
    expect(items?.map(({ json }) => json)).toEqual([{ id: "l1" }]);
  });

  test("hold the reason of a failed item when the workflow goes on after errors", async () => {
    const parameters = [
      action("post.get"),
      action("post.create", { scheduledAt: "2027-02-30T10:00" }),
      action("post.get"),
    ];
    const answers = [refusal(404, { detail: "No such post" }), { body: { id: "p1" } }];
    const { items } = await execute({ parameters, answers, continueOnFail: true });
    expect(items?.[0]).toEqual({
      json: { error: "HTTP 404: No such post" },
      pairedItem: { item: 0 },
    });
    expect(items?.[1]?.json.error).toContain("Scheduled At");
    expect(items?.[2]).toEqual({ json: { id: "p1" }, pairedItem: { item: 2 } });

    const stopped = await execute({ parameters, answers: [refusal(404, {})] });
    expect(stopped.sent).toHaveLength(1);
    expect(stopped.error).toMatchObject({ context: { itemIndex: 0 } });
  });
});

describe("the key of a write", () => {
  const publish = action("post.publishNow", { expectedRevision: 0 });
  const read = (revision: number) => ({ body: { id: "p1", workspace_id: "ws", revision } });
  const answer = (revision: number) => [read(revision), { body: {} }];

  test("stands for the same request when n8n tries the run again after one that went through", async () => {
    const memory = {};
    const first = await execute({ parameters: publish, answers: answer(4), memory });
    const second = await execute({ parameters: publish, answers: answer(5), memory });
    const [key] = keysOf(first.sent).slice(1);
    expect(key).toMatch(/^n8n:post\.publishNow:/);
    expect(keysOf(second.sent)[1]).toBe(key);
    expect(second.sent[1]?.body).toEqual({ expected_revision: 4 });
  });

  test("takes the newer revision after somebody else changed the post", async () => {
    const memory = {};
    const conflict = [read(4), refusal(409, { detail: "The post has changed" })];
    const first = await execute({ parameters: publish, answers: conflict, memory });
    expect(first.error?.message).toContain("The post has changed");
    const second = await execute({ parameters: publish, answers: answer(5), memory });
    expect(second.sent[1]?.body).toEqual({ expected_revision: 5 });
  });

  test("of a person brings every workspace the revision of its own post", async () => {
    const parameters = ["ws", "other"].map((workspaceId) =>
      action("post.publishNow", { expectedRevision: 0, workspaceId, idempotencyKey: "event-7" }),
    );
    const other = { body: { id: "p2", workspace_id: "other", revision: 9 } };
    const { sent } = await execute({ parameters, answers: [...answer(4), other, { body: {} }] });
    expect([sent[1]?.body, sent[3]?.body]).toEqual([
      { expected_revision: 4 },
      { expected_revision: 9 },
    ]);
  });

  test("is another one for each item, round of a loop and node", async () => {
    const memory = {};
    const parameters = action("post.create", { sourceText: "Hello" });
    const runs = await Promise.all([
      execute({ parameters: [parameters, parameters], answers: () => ({ body: {} }), memory }),
      execute({ parameters, answers: [{ body: {} }], memory, round: 1 }),
      execute({ parameters, answers: [{ body: {} }] }),
    ]);
    const keys = runs.flatMap(({ sent }) => keysOf(sent));
    expect(keys).toHaveLength(4);
    expect(new Set(keys).size).toBe(4);
  });

  test("is the person's own when they gave one, and a read has none", async () => {
    const parameters = [
      action("post.create", { idempotencyKey: "row-7" }),
      action("post.get", { idempotencyKey: "row-7" }),
    ];
    const { sent } = await execute({ parameters, answers: () => ({ body: {} }) });
    expect(keysOf(sent)).toEqual(["row-7", undefined]);
  });
});

test("a post of another workspace than the chosen one is not changed", async () => {
  for (const name of ["publishNow", "retryFailedVariants", "update"]) {
    const { error, sent } = await execute({
      parameters: action(`post.${name}`, { expectedRevision: 3, title: "New" }),
      answers: () => ({ body: { id: "p1", workspace_id: "other", revision: 3 } }),
    });
    expect(error?.message).toContain("another workspace");
    expect(sent.map(({ method }) => method)).toEqual(["GET"]);
  }
});

describe("a repetition", () => {
  test("follows no answer and a busy server, three tries in all, with the same key", async () => {
    const lost = new Error("socket hang up");
    const create = await execute({
      parameters: action("post.create"),
      answers: [lost, busy(), { body: { id: "p1" } }],
    });
    expect(create.items?.[0]?.json).toEqual({ id: "p1" });
    expect(new Set(keysOf(create.sent)).size).toBe(1);
    const read = await execute({ parameters: action("post.get"), answers: () => busy() });
    expect(read.sent).toHaveLength(3);
    expect(read.error?.message).toBe("HTTP 503: Busy");
    const check = await execute({ parameters: action("post.validate"), answers: () => busy() });
    expect(check.sent).toHaveLength(3);
  });

  test("never follows a refusal, a fault of the server or a write without a key", async () => {
    for (const status of [400, 401, 404, 409, 500]) {
      const answers = () => refusal(status, {});
      expect((await execute({ parameters: action("post.get"), answers })).sent).toHaveLength(1);
    }
    const update = action("trackedLink.update", {
      revision: 1,
      destination: "https://example.org",
    });
    expect((await execute({ parameters: update, answers: () => busy() })).sent).toHaveLength(1);
  });

  test("waits until the time the server names, but not longer than five minutes", async () => {
    const soon = new Date(Date.now() + 1_500).toUTCString();
    const began = Date.now();
    const { items } = await execute({
      parameters: action("post.get"),
      answers: [busy(soon), { body: { id: "p1" } }],
    });
    expect(items).toHaveLength(1);
    // A date has no milliseconds.
    expect(Date.now() - began).toBeGreaterThan(400);
    for (const wait of ["301", new Date(Date.now() + 400_000).toUTCString()]) {
      const late = await execute({ parameters: action("post.get"), answers: () => busy(wait) });
      expect(late.sent).toHaveLength(1);
    }
  });
});

describe("a list in pages", () => {
  const posts = action("post.getMany", { returnAll: true });
  const media = action("media.getMany", { returnAll: true });
  const page = (ids: string[], cursor = "") => ({
    body: ids.map((id) => ({ id })),
    headers: { "X-Next-Cursor": cursor },
  });

  test("by cursor is read to the end", async () => {
    const answers = [page(["a", "b"], "two"), page(["c"], "three"), page([])];
    const { items, sent } = await execute({ parameters: posts, answers });
    expect(items?.map(({ json }) => json.id)).toEqual(["a", "b", "c"]);
    expect(sent.map(({ qs }) => qs?.cursor)).toEqual([undefined, "two", "three"]);
  });

  test("by cursor that turns in a circle is an error", async () => {
    const { error } = await execute({ parameters: posts, answers: () => page(["a"], "two") });
    expect(error?.message).toContain("same page twice");
  });

  test("by offset is read until the total is there, or a page is empty", async () => {
    const part = (ids: string[], total?: number | null) => ({
      body: { media: ids.map((id) => ({ id })), total },
    });
    const counted = await execute({
      parameters: media,
      answers: [part(["a", "b"], 3), part(["c"], 3)],
    });
    expect(counted.items?.map(({ json }) => json.id)).toEqual(["a", "b", "c"]);
    expect(counted.sent.map(({ qs }) => qs?.offset)).toEqual([undefined, 2]);
    const uncounted = await execute({
      parameters: media,
      answers: [part(["a"], null), part(["b"]), { body: { media: null } }],
    });
    expect(uncounted.items).toHaveLength(2);
  });

  test("is one page when not all results are wanted", async () => {
    const parameters = action("post.getMany", { returnAll: false, limit: 2 });
    const { items, sent } = await execute({ parameters, answers: [page(["a", "b"], "two")] });
    expect(items).toHaveLength(2);
    expect(sent[0]?.qs).toEqual({ workspace_id: "ws", limit: 2 });
  });

  test("that is missing is an error, not an empty result", async () => {
    for (const body of ["<html>", { error: "?" }, undefined]) {
      const { error } = await execute({ parameters: media, answers: [{ body }] });
      expect(error?.message).toContain("without the list");
    }
    const { items } = await execute({
      parameters: action("workspace.getMany"),
      answers: [{ body: null }],
    });
    expect(items).toEqual([]);
  });
});
