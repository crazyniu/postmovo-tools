import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fakeServer, json } from "../test/fake-server.js";
import { iterateOffsetPages, type OffsetPageOptions } from "./waiting.js";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

describe("waiting for a state", () => {
  it("reads until the state is final", async () => {
    const states = ["scheduled", "publishing", "published"];
    const { client, sent } = fakeServer(() => json({ id: "p", status: states[sent.length - 1] }));
    const post = client().posts.wait("p");
    await vi.advanceTimersByTimeAsync(5_999);
    expect(sent).toHaveLength(2);
    await vi.advanceTimersByTimeAsync(1);
    expect(await post).toMatchObject({ status: "published" });
  });

  it("reads a last time at the deadline, then says where it stopped", async () => {
    const { client, sent } = fakeServer(() => json({ id: "p", status: "publishing" }));
    const began = Date.now();
    const reads: number[] = [];
    const error = client()
      .posts.wait("p", { timeoutMs: 1_000, intervalMs: 700 })
      .catch((reason: unknown) => reason);
    for (let step = 0; step < 20; step += 1) {
      while (reads.length < sent.length) reads.push(Date.now() - began);
      await vi.advanceTimersByTimeAsync(100);
    }
    expect(reads).toEqual([0, 700, 1_000]);
    expect(await error).toMatchObject({ code: "timeout", details: { status: "publishing" } });
  });

  it("reads once when there is no time at all", async () => {
    const { client, sent } = fakeServer(() => json({ id: "j", status: "pending" }));
    await expect(client().jobs.wait("j", { timeoutMs: 0 })).rejects.toMatchObject({
      code: "timeout",
    });
    expect(sent).toHaveLength(1);
  });

  it("refuses times that make no sense before it asks", async () => {
    const { client, sent } = fakeServer([]);
    for (const options of [{ timeoutMs: -1 }, { timeoutMs: NaN }, { intervalMs: 0 }]) {
      await expect(client().jobs.wait("j", options)).rejects.toMatchObject({ code: "validation" });
    }
    expect(sent).toEqual([]);
  });

  it("for a job that failed throws, with the reason and the job", async () => {
    const job = { id: "j", status: "failed", last_error: "The account is gone" };
    const { client } = fakeServer([json(job)]);
    await expect(client().jobs.wait("j")).rejects.toMatchObject({
      code: "operation_failed",
      message: expect.stringContaining("The account is gone"),
      details: job,
    });
  });
});

describe("all pages of a list", () => {
  const read = async (length: number, options?: OffsetPageOptions) => {
    const asked: [number, number][] = [];
    const items: number[] = [];
    const all = Array.from({ length }, (_, index) => index);
    const pages = iterateOffsetPages(async (offset, limit) => {
      asked.push([offset, limit]);
      // Like the server, which takes 1 to 200.
      return all.slice(offset, offset + (limit > 200 ? 50 : limit));
    }, options);
    let error: unknown;
    try {
      for await (const item of pages) items.push(item);
    } catch (reason) {
      error = reason;
    }
    return { asked, items, error };
  };

  it("end with a page that is short or empty", async () => {
    expect(await read(250)).toMatchObject({
      asked: [
        [0, 100],
        [100, 100],
        [200, 100],
      ],
      error: undefined,
    });
    expect((await read(4, { limit: 2 })).asked).toEqual([
      [0, 2],
      [2, 2],
      [4, 2],
    ]);
  });

  it("are all read, also when more is asked for than a page can have", async () => {
    expect((await read(300, { limit: 250 })).items).toHaveLength(300);
  });

  it("are never cut off without a word", async () => {
    const byItems = await read(5, { limit: 2, maxItems: 3 });
    expect(byItems.items).toEqual([0, 1, 2]);
    expect(byItems.error).toMatchObject({ code: "validation" });
    const byPages = await read(5, { limit: 2, maxPages: 2 });
    expect(byPages.items).toEqual([0, 1, 2, 3]);
    expect(byPages.error).toMatchObject({ code: "validation" });
  });

  it("may be exactly as many as allowed", async () => {
    expect(await read(4, { limit: 2, maxPages: 2, maxItems: 4 })).toMatchObject({
      items: [0, 1, 2, 3],
      error: undefined,
    });
  });

  it("need bounds above 0", async () => {
    for (const options of [{ limit: 0 }, { maxPages: -1 }, { maxItems: NaN }]) {
      const { asked, error } = await read(1, options);
      expect(error).toMatchObject({ code: "validation" });
      expect(asked).toEqual([]);
    }
  });
});
