import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fakeServer, json, type Sent } from "../test/fake-server.js";
import type { PostMovo } from "./postmovo.js";
import type { UploadMediaInput } from "./upload.js";

const SESSION = "/api/v1/media/upload-session";
const STORE = "https://store.example";
const complete = `${SESSION}/m1/complete`;
const stored = { id: "m1", url: "/media/m1", deduped: false };
const target = { method: "PUT", headers: { "X-Signed": "yes" }, mode: "single" };
const session = (upload: object = {}, more: object = {}) => ({
  media_id: "m1",
  deduped: false,
  complete_url: complete,
  upload: { ...target, url: `${STORE}/m1?signature=abc`, ...upload },
  ...more,
});
const multipart = (part_size: number, part_count: number, change: object = {}) =>
  session({
    mode: "multipart",
    url: "none",
    multipart: {
      part_size,
      part_count,
      max_parts_per_request: 100,
      parts_url: `${SESSION}/m1/parts`,
      abort_url: `${SESSION}/m1/abort`,
      ...change,
    },
  });

const bytes = (length: number) => Uint8Array.from({ length }, (_, index) => index);
const upload = (client: PostMovo, input: Partial<UploadMediaInput> = {}) =>
  client.media.upload({
    workspaceId: "ws",
    file: bytes(10),
    filename: "cover.png",
    mimeType: "image/png",
    ...input,
  });
const isPart = ({ url }: Sent) => url.startsWith(`${STORE}/part`);
const signed = (request: Sent) => {
  const { part_numbers: numbers } = request.body as { part_numbers: number[] };
  const parts = numbers.map((part_number) => ({
    part_number,
    method: "PUT",
    url: `${STORE}/part/${part_number}`,
    headers: { "X-Part": String(part_number) },
  }));
  return json({ parts });
};
/** A server that takes a file in parts; the test says what happens to each part. */
const partServer = (plan: object, onPart: (request: Sent, tries: number) => Response | Error) => {
  const tries = new Map<string, number>();
  return fakeServer((request) => {
    if (request.path === SESSION) return json(plan);
    if (request.path === `${SESSION}/m1/parts`) return signed(request);
    if (request.path === complete) return json(stored);
    if (!isPart(request)) return new Response(null, { status: 204 });
    const count = (tries.get(request.path) ?? 0) + 1;
    tries.set(request.path, count);
    return onPart(request, count);
  });
};
const ok = () => new Response(null);
const last = (sent: Sent[]) => sent.at(-1)?.path;

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

const settled = async <T>(work: Promise<T>, ms = 3_000_000) => {
  const result = work.then(
    (value) => ({ value, error: undefined }),
    (error: unknown) => ({ value: undefined, error }),
  );
  await vi.advanceTimersByTimeAsync(ms);
  return result;
};

describe("a file in one piece", () => {
  it("goes to the storage without the key, and the server hears when it is there", async () => {
    const { client, sent } = fakeServer([json(session()), ok(), json(stored)]);
    const progress: number[] = [];
    const input = {
      altText: "A cover",
      tagId: "",
      onProgress: (part: number) => progress.push(part),
    };
    expect(await upload(client(), input)).toEqual(stored);

    expect(sent[0]?.body).toEqual({
      workspace_id: "ws",
      filename: "cover.png",
      mime_type: "image/png",
      size: 10,
      alt_text: "A cover",
      source: "upload",
      asset_kind: "library",
      retention_class: "library",
      accept_multipart: true,
    });
    expect(sent[1]).toMatchObject({ method: "PUT", url: `${STORE}/m1?signature=abc` });
    expect(sent[1]?.headers).toEqual({ "X-Signed": "yes", "Content-Type": "image/png" });
    expect(sent[1]?.body).toEqual(bytes(10));
    expect(sent[2]?.body).toEqual({ workspace_id: "ws", accept_pending: true });
    expect(progress).toEqual([1]);
  });

  it("sends the key along when the address is one of our own API", async () => {
    const own = session({ url: `${SESSION}/m1/content` });
    const { client, sent } = fakeServer([json(own), ok(), json(stored)]);
    await upload(client(), { file: new Blob([bytes(10)]) });
    expect(sent[1]?.url).toBe(`https://post.example${SESSION}/m1/content`);
    expect(sent[1]?.headers.Authorization).toBe("Bearer secret-key");
  });

  it("is not sent again when the workspace has it", async () => {
    const media = { ...stored, id: "m9", deduped: true, alt_text: "Old", width: 20 };
    const { client, sent } = fakeServer([json({ media_id: "m9", deduped: true, media })]);
    expect(await upload(client(), { clientSha256: "ab", altText: "A cover" })).toEqual(media);
    expect(sent).toHaveLength(1);
  });

  it("stays here when the server's plan cannot be used", async () => {
    const plans = [
      null,
      session({}, { media_id: "" }),
      session({}, { deduped: "no" }),
      session({}, { deduped: true }),
      session({}, { complete_url: "https://other.example/complete" }),
      session({ method: null }),
      session({ url: "" }),
      session({ url: "https://" }),
      multipart(4, 3, { part_size: 0 }),
      multipart(4, 3, { part_count: 2.5 }),
      multipart(4, 3, { part_count: 2 }),
      multipart(4, 3, { max_parts_per_request: null }),
      multipart(4, 3, { parts_url: "https://other.example/parts" }),
    ];
    for (const plan of plans) {
      const { client, sent } = fakeServer([json(plan)]);
      await expect(upload(client())).rejects.toMatchObject({ code: "validation" });
      expect(sent).toHaveLength(1);
    }
  });
});

describe("a file in parts", () => {
  it("goes up in order, with each address asked for once", async () => {
    const { client, sent } = partServer(multipart(2, 5, { max_parts_per_request: 3 }), ok);
    const progress: number[] = [];
    const file = bytes(9);
    const { value } = await settled(
      upload(client(), { file, onProgress: (part) => progress.push(part) }),
    );
    expect(value).toEqual(stored);

    const asked = sent.filter(({ path }) => path.endsWith("/parts")).map(({ body }) => body);
    expect(asked).toEqual([
      { workspace_id: "ws", part_numbers: [1, 2, 3] },
      { workspace_id: "ws", part_numbers: [4, 5] },
    ]);
    const parts = sent.filter(isPart);
    expect(parts.flatMap(({ body }) => [...(body as Uint8Array)])).toEqual([...file]);
    expect(parts.map(({ headers }) => headers)).toEqual(
      [1, 2, 3, 4, 5].map((number) => ({ "X-Part": String(number) })),
    );
    expect(progress.at(-1)).toBe(1);
    expect(progress).toEqual([...progress].sort((a, b) => a - b));
    expect(progress[0]).toBeCloseTo(2 / 9);
  });

  it("never has more than four parts on the way", async () => {
    let now = 0;
    let most = 0;
    const { client } = fakeServer((request) => {
      if (request.path === SESSION) return json(multipart(1, 10));
      if (request.path.endsWith("/parts")) return signed(request);
      if (request.path === complete) return json(stored);
      now += 1;
      most = Math.max(most, now);
      return new Promise((resolve) => {
        setTimeout(() => {
          now -= 1;
          resolve(ok());
        }, 10);
      });
    });
    await settled(upload(client()));
    expect(most).toBe(4);
  });

  it("repeats a part three times, after longer and longer pauses", async () => {
    const times: number[] = [];
    const answers = [new Error("reset"), json({}, 429), json({}, 503), ok()];
    const { client } = partServer(multipart(10, 1), (_request, tries) => {
      times.push(Date.now());
      return answers[tries - 1]!;
    });
    const { value } = await settled(upload(client()));
    expect(value).toEqual(stored);
    expect(times.map((time) => time - times[0]!)).toEqual([0, 500, 1_500, 3_500]);
  });

  it("asks for a new address at once when the old one has run out", async () => {
    const { client, sent } = partServer(multipart(5, 2), (request, tries) =>
      request.path.endsWith("/2") && tries === 1 ? new Response("expired", { status: 403 }) : ok(),
    );
    const { value } = await settled(upload(client()), 0);
    expect(value).toEqual(stored);
    const asked = sent.filter(({ path }) => path.endsWith("/parts")).map(({ body }) => body);
    expect(asked.at(-1)).toEqual({ workspace_id: "ws", part_numbers: [2] });
  });

  it("gives up the whole upload after the first failure, which the caller sees", async () => {
    const { client, sent } = partServer(multipart(1, 10), (request) =>
      request.path.endsWith("/3") ? json({ detail: "Too large" }, 413) : ok(),
    );
    const { error } = await settled(upload(client()));
    expect(error).toMatchObject({ status: 413, message: "Too large" });
    expect(sent.filter(({ path }) => path.endsWith("/abort"))).toHaveLength(1);
    expect(sent.filter(isPart).length).toBeLessThan(10);
    expect(last(sent)).toBe(`${SESSION}/m1/abort`);
    expect(sent.at(-1)?.body).toEqual({ workspace_id: "ws" });
  });

  it("ends with the caller's reason when they stop it, also when giving up fails", async () => {
    const stop = new AbortController();
    const reason = new Error("The person closed the page");
    const { client, sent } = fakeServer((request) => {
      if (request.path === SESSION) return json(multipart(1, 10));
      if (request.path.endsWith("/parts")) return signed(request);
      if (request.path.endsWith("/abort")) return json({}, 500);
      if (request.path.endsWith("/2")) stop.abort(reason);
      return new Promise(() => undefined);
    });
    const { error } = await settled(upload(client(), { signal: stop.signal }));
    expect(error).toBe(reason);
    expect(last(sent)).toBe(`${SESSION}/m1/abort`);
  });
});

it("gives the room of one piece back that did not arrive or is not waited for", async () => {
  const pending = json({ id: "m1" }, 202, {});
  for (const answers of [
    [json(session()), json({ detail: "Too large" }, 413)],
    [json(session()), ok(), pending],
  ]) {
    const stop = new AbortController();
    const { client, sent } = fakeServer((request) => {
      if (request.path.endsWith("/abort")) return new Response(null, { status: 204 });
      if (request.path === complete) setTimeout(() => stop.abort("stopped"), 10);
      return answers.shift()!;
    });
    const { error } = await settled(upload(client(), { signal: stop.signal }));
    expect(error).toBeDefined();
    expect(last(sent)).toBe(`${SESSION}/m1/abort`);
  }
});

it("a stopped upload sends nothing more", async () => {
  const { client, sent } = fakeServer([]);
  const { error } = await settled(upload(client(), { signal: AbortSignal.abort("stopped") }));
  expect(error).toBe("stopped");
  expect(sent).toEqual([]);
});

describe("the check of the file", () => {
  const start = () => [json(session()), ok()];
  const pending = (headers = {}) => json({ id: "m1" }, 202, headers);

  it("is asked for again after the pause the server names, else after two seconds", async () => {
    const answers = [...start(), pending({ "Retry-After": "7" }), pending(), json(stored)];
    const { client, sent } = fakeServer(answers);
    const result = upload(client());
    await vi.advanceTimersByTimeAsync(6_999);
    expect(sent).toHaveLength(3);
    await vi.advanceTimersByTimeAsync(1);
    expect(sent).toHaveLength(4);
    await vi.advanceTimersByTimeAsync(2_000);
    expect(await result).toEqual(stored);
  });

  it("is waited for 20 minutes at most", async () => {
    const { client } = fakeServer((request) => {
      if (request.path === SESSION) return json(session());
      return request.path === complete ? pending({ "Retry-After": "60" }) : ok();
    });
    const began = Date.now();
    let over = 0;
    const result = upload(client()).catch((error: unknown) => {
      over = Date.now() - began;
      return error;
    });
    await vi.advanceTimersByTimeAsync(3_600_000);
    expect(await result).toMatchObject({ code: "timeout", status: 202 });
    expect(over).toBe(1_200_000);
  });

  it("is tried five times in a row when the server is busy", async () => {
    const { client, sent } = fakeServer((request) => {
      if (request.path === SESSION) return json(session());
      return request.path === complete ? json({ detail: "Busy" }, 503) : ok();
    });
    const { error } = await settled(upload(client()), 7_500);
    expect(error).toMatchObject({ status: 503 });
    expect(sent.filter(({ path }) => path === complete)).toHaveLength(5);
  });

  it("is not repeated after a refusal", async () => {
    const { client, sent } = fakeServer([...start(), json({ detail: "Not a picture" }, 422)]);
    await expect(upload(client())).rejects.toMatchObject({ message: "Not a picture" });
    expect(sent).toHaveLength(3);
  });
});
