import { readFileSync } from "node:fs";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { HttpClient } from "./client.js";
import { type PostMovoError, PostMovoError as SdkError } from "./errors.js";
import { fakeServer, json } from "../test/fake-server.js";
import { PostMovo } from "./postmovo.js";
import { SDK_VERSION } from "./version.js";

const failure = async (work: Promise<unknown>): Promise<PostMovoError> => {
  const error = await work.then(
    () => undefined,
    (reason: unknown) => reason,
  );
  expect(error).toBeInstanceOf(SdkError);
  return error as PostMovoError;
};

beforeEach(() => {
  vi.useFakeTimers();
  for (const name of ["URL", "INSTANCE", "TOKEN", "WORKSPACE_ID", "WORKSPACE"]) {
    vi.stubEnv(`POSTMOVO_${name}`, "");
  }
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});

describe("the settings of the client", () => {
  it("come from the options, then the environment, then our own server", () => {
    expect(new HttpClient().baseUrl).toBe("https://api.postmovo.com");
    vi.stubEnv("POSTMOVO_INSTANCE", "https://second.example/");
    expect(new HttpClient().baseUrl).toBe("https://second.example");
    vi.stubEnv("POSTMOVO_URL", "https://first.example");
    expect(new HttpClient().baseUrl).toBe("https://first.example");
    expect(new HttpClient({ baseUrl: "https://own.example//" }).buildUrl("/jobs")).toBe(
      "https://own.example/api/v1/jobs",
    );

    vi.stubEnv("POSTMOVO_WORKSPACE", "ws-short");
    expect(new PostMovo().workspaceId()).toBe("ws-short");
    vi.stubEnv("POSTMOVO_WORKSPACE_ID", "ws-long");
    expect(new PostMovo().workspaceId()).toBe("ws-long");
    expect(new PostMovo({ workspaceId: "ws-own" }).workspaceId()).toBe("ws-own");
    expect(new PostMovo({ workspaceId: "ws-own" }).workspaceId("ws-once")).toBe("ws-once");
  });

  it("are missed at the first use, not before", async () => {
    const { client, sent } = fakeServer([]);
    const empty = client({ token: "" });
    expect((await failure(empty.workspaces.list())).code).toBe("missing_config");
    expect(() => empty.workspaceId()).toThrow(expect.objectContaining({ code: "missing_config" }));
    expect(sent).toEqual([]);
  });

  it("do without a process, as in a Worker", async () => {
    const { fetch } = fakeServer([json([])]);
    vi.stubGlobal("process", undefined);
    const client = new PostMovo({ token: "key", fetch });
    expect(await client.workspaces.list()).toEqual([]);
  });

  it("use the global fetch without a foreign `this`", async () => {
    vi.stubGlobal("fetch", async function (this: unknown) {
      if (this !== undefined && this !== globalThis) throw new TypeError("Illegal invocation");
      return json([]);
    });
    expect(await new PostMovo({ token: "key" }).workspaces.list()).toEqual([]);
  });
});

describe("a request", () => {
  it("names the package and its key, and the kind of a body only when it has one", async () => {
    const { http, sent } = fakeServer([json({}), json({})]);
    await http().get("/jobs", { query: { status: "failed", limit: 0, offset: "", cursor: null } });
    await http().post("/publications", { title: "Hello" });
    const always = {
      Accept: "application/json",
      Authorization: "Bearer secret-key",
      "User-Agent": `postmovo-sdk/${SDK_VERSION}`,
    };
    expect(sent[0]?.headers).toEqual(always);
    expect(sent[0]?.query).toEqual({ status: "failed", limit: "0" });
    expect(sent[1]?.headers).toEqual({ ...always, "Content-Type": "application/json" });
    expect(sent[1]?.body).toEqual({ title: "Hello" });
  });

  it("says the version the package has", () => {
    const text = readFileSync(new URL("../package.json", import.meta.url), "utf8");
    expect(SDK_VERSION).toBe(JSON.parse(text).version);
  });

  it("never carries the key to another origin or over plain http", async () => {
    const { http, sent } = fakeServer([]);
    const file = new Uint8Array(1);
    const refused = [
      http().get("https://other.example/api/v1/jobs"),
      http().post("https://post.example.evil.example/", {}),
      http().get("https://post.example:8443/jobs"),
      http({ baseUrl: "http://post.example" }).get("/jobs"),
      http({ baseUrl: "http://post.example" }).putBytes("/api/v1/file", file),
      http().putBytes("https://store.example/file", file, { auth: true }),
      http().putBytes("http://store.example/file", file),
    ];
    for (const request of refused) expect((await failure(request)).code).toBe("missing_config");
    expect(sent).toEqual([]);
  });

  it("goes over plain http when that is allowed", async () => {
    const { http, sent } = fakeServer([json({})]);
    await http({ baseUrl: "http://home.example:8080", allowInsecureHttp: true }).get("/jobs");
    expect(sent[0]?.url).toBe("http://home.example:8080/api/v1/jobs");
    expect(sent[0]?.headers.Authorization).toBe("Bearer secret-key");
  });

  it("does not follow a redirect that could take the key along", async () => {
    const moved = new Response(null, { status: 302, headers: { Location: "https://new.example" } });
    const { http, fetch } = fakeServer([moved]);
    const error = await failure(http().get("/jobs"));
    expect(error.message).toContain("https://new.example");
    expect(fetch.mock.calls[0]?.[1]?.redirect).toBe("manual");
  });

  it("refuses an ID that would change the path", async () => {
    const { client, sent } = fakeServer([json({})]);
    for (const id of ["", ".", ".."]) {
      expect((await failure(client().posts.remove(id, 1))).code).toBe("validation");
    }
    await client().posts.get("../jobs?x=1");
    expect(sent.map(({ url }) => url)).toEqual([
      "https://post.example/api/v1/publications/..%2Fjobs%3Fx%3D1",
    ]);
  });
});

describe("a repetition", () => {
  it("is made once for a read, after the pause the server asks for", async () => {
    const { http, sent } = fakeServer([json({}, 429, { "Retry-After": "2" }), json({ id: 1 })]);
    const answer = http().get("/jobs");
    await vi.advanceTimersByTimeAsync(1_999);
    expect(sent).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(await answer).toEqual({ id: 1 });
  });

  it("comes after 400 ms when the server names no pause, and never a second time", async () => {
    const { http, sent } = fakeServer([json({}, 500), json({}, 502)]);
    const answer = failure(http().get("/jobs"));
    await vi.advanceTimersByTimeAsync(399);
    expect(sent).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(10_000);
    expect((await answer).status).toBe(502);
    expect(sent).toHaveLength(2);
  });

  it("is never made for a write, a refusal or a request without an answer", async () => {
    const { http, sent } = fakeServer((request) =>
      request.path.endsWith("/lost") ? new Error("connection reset") : json({}, 503),
    );
    const calls = [
      http().post("/jobs", {}),
      http().put("/jobs", {}),
      http().patch("/jobs", {}),
      http().delete("/jobs"),
      http().get("/lost"),
    ].map(failure);
    await vi.advanceTimersByTimeAsync(10_000);
    const codes = (await Promise.all(calls)).map(({ code }) => code);
    expect(codes).toEqual(["ambiguous", "ambiguous", "ambiguous", "ambiguous", "network"]);
    expect(sent).toHaveLength(5);
  });
});

describe("the time limit", () => {
  it("covers the reading of the answer", async () => {
    const endless = new Response(new ReadableStream({ start: () => undefined }));
    const { http } = fakeServer([endless]);
    const error = failure(http({ timeoutMs: 1_000 }).get("/jobs"));
    await vi.advanceTimersByTimeAsync(1_000);
    expect(await error).toMatchObject({ code: "timeout", retryable: true });
  });

  it("grows with the size of a file", async () => {
    const never = new Promise<Response>(() => undefined);
    const { http } = fakeServer([never]);
    let ended = false;
    const upload = failure(
      http({ timeoutMs: 1_000 }).putBytes("/api/v1/file", new Uint8Array(32_000)),
    ).finally(() => (ended = true));
    await vi.advanceTimersByTimeAsync(1_999);
    expect(ended).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    expect((await upload).code).toBe("timeout");
  });
});

describe("an error", () => {
  it("is named after the status", async () => {
    const wanted = {
      400: ["validation", "never"],
      401: ["unauthorized", "after-reconnect"],
      402: ["payment_required", "never"],
      403: ["forbidden", "never"],
      404: ["not_found", "never"],
      408: ["ambiguous", "reconcile-first"],
      409: ["conflict", "never"],
      410: ["validation", "never"],
      413: ["validation", "never"],
      415: ["validation", "never"],
      422: ["validation", "never"],
      429: ["rate_limited", "after-delay"],
      500: ["ambiguous", "reconcile-first"],
      504: ["ambiguous", "reconcile-first"],
    };
    for (const [status, [code, disposition]] of Object.entries(wanted)) {
      const { http } = fakeServer([json({ detail: "No." }, Number(status))]);
      const error = await failure(http().post("/jobs", {}));
      expect(error).toMatchObject({ status: Number(status), code, disposition });
      expect(error.retryable).toBe(disposition === "after-delay");
    }
  });

  it("tells whether the lost answer of a write leaves a doubt", async () => {
    const input = { workspace_id: "ws", title: "T", source_text: "S", content_profile: "thread" };
    const reply = { workspace_id: "ws", action: "reply" as const, message: "Thanks" };
    const calls: [(client: PostMovo) => Promise<unknown>, string, string][] = [
      [({ posts }) => posts.create(input), "ambiguous", "ambiguous"],
      [({ posts }) => posts.create(input, { idempotencyKey: " " }), "ambiguous", "ambiguous"],
      [({ posts }) => posts.create(input, { idempotencyKey: "row-1" }), "network", "server"],
      [({ posts }) => posts.publishNow("p", 1), "ambiguous", "ambiguous"],
      [({ posts }) => posts.validate("p"), "network", "server"],
      [({ inbox }) => inbox.act("i", reply), "ambiguous", "ambiguous"],
      [
        ({ inbox }) => inbox.act("i", { ...reply, client_operation_id: "answer-1" }),
        "network",
        "server",
      ],
      [({ links }) => links.create("ws", "order-1", []), "network", "server"],
    ];
    for (const [call, lost, broken] of calls) {
      const { client } = fakeServer([new Error("connection reset"), json({}, 502)]);
      const error = await failure(call(client()));
      expect(error).toMatchObject({ code: lost, retryable: lost === "network" });
      expect((await failure(call(client()))).code).toBe(broken);
    }
  });

  it("says the first sentence it finds in the answer", async () => {
    const long = "x".repeat(400);
    const answers: [Response, string, unknown][] = [
      [json({ detail: "D", message: "M", error: "E", title: "T" }, 422), "D", { detail: "D" }],
      [json({ detail: "", message: "M", error: "E" }, 422), "M", { message: "M" }],
      [json({ error: "E", title: "T" }, 422), "E", { error: "E" }],
      [json({ detail: 7, title: "T" }, 422), "T", { title: "T" }],
      [new Response("<h1>Bad</h1>", { status: 422 }), "<h1>Bad</h1>", "<h1>Bad</h1>"],
      [new Response(long, { status: 422 }), long.slice(0, 300), long.slice(0, 300)],
      [new Response("", { status: 422 }), "HTTP 422", undefined],
    ];
    for (const [answer, message, details] of answers) {
      const { http } = fakeServer([answer]);
      const error = await failure(http().post("/jobs", {}));
      expect(error.message).toBe(message);
      if (typeof details === "object") expect(error.details).toMatchObject(details as object);
      else expect(error.details).toBe(details);
    }
  });

  it("tells how long to wait, a minute at most, and only when it is given in seconds", async () => {
    const waits = { "7": 7_000, "0": 0, "3600": 60_000, soon: undefined, "-5": undefined };
    const date = { "Fri, 01 Jan 2027 00:00:00 GMT": undefined };
    for (const [value, wait] of Object.entries({ ...waits, ...date })) {
      const { http } = fakeServer([json({}, 429, { "Retry-After": value })]);
      expect((await failure(http().post("/jobs", {}))).retryAfterMs).toBe(wait);
    }
  });

  it("can be written to a log without the key", async () => {
    const { http } = fakeServer([new TypeError("fetch failed"), json({ detail: "No." }, 409)]);
    const lost = await failure(http().post("/jobs", {}));
    expect(lost.message).toBe("No answer from https://post.example: fetch failed");
    const refused = await failure(http().post("/jobs", {}));
    expect(JSON.parse(JSON.stringify(refused))).toEqual({
      name: "PostMovoError",
      message: "No.",
      code: "conflict",
      status: 409,
      disposition: "never",
      details: { detail: "No." },
    });
    expect(`${JSON.stringify([lost, refused])}${lost.stack}`).not.toContain("secret-key");
  });
});

it("reads an empty answer and one that is no JSON as null", async () => {
  const { http } = fakeServer([new Response(null, { status: 204 }), new Response("pong")]);
  expect(await http().post("/engagement/state", {})).toBeNull();
  expect(await http().get("/ping")).toBeNull();
});
