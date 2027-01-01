import { describe, expect, test } from "bun:test";

import { PostMovoV1 } from "../../../../nodes/PostMovo/v1/PostMovoV1.node";
import { type Answer, fakeContext, ORIGIN, refusal } from "../../../fakeContext";

const SESSION = `${ORIGIN}/api/v1/media/upload-session`;
const bytes = Buffer.from("a picture");
const parameters = {
  resource: "media",
  operation: "uploadBinary",
  workspaceId: { __rl: true, mode: "list", value: "ws" },
  altText: "A cover",
};
const session = (upload: object, complete = "/api/v1/media/upload-session/m1/complete") => ({
  body: {
    media_id: "m1",
    deduped: false,
    complete_url: complete,
    upload: { method: "PUT", headers: { "Content-Type": "image/png", "X-Signed": "1" }, ...upload },
  },
});
const upload = async (answers: (Answer | Error)[], given: object = {}, file: object = {}) => {
  const { context, sent } = fakeContext({
    parameters: { ...parameters, ...given },
    answers,
    binary: { bytes, fileName: "cover.png", mimeType: "image/png", ...file },
  });
  const outcome = await new PostMovoV1().execute.call(context).then(
    ([items]) => ({ json: items[0]?.json, error: undefined }),
    (error: Error) => ({ json: undefined, error }),
  );
  return { ...outcome, sent };
};
const stored = { body: { id: "m1", url: "/media/m1" } };

describe("the upload of a file", () => {
  test("to storage of somebody else sends nothing of ours along", async () => {
    const url = "https://store.example/m1?signature=abc";
    const { json, sent } = await upload([session({ url }), { body: "" }, stored]);
    expect(json).toEqual(stored.body);
    expect(sent.map((request) => `${request.method} ${request.url}`)).toEqual([
      `POST ${SESSION}`,
      `PUT ${url}`,
      `POST ${SESSION}/m1/complete`,
    ]);
    expect(sent[0]?.body).toEqual({
      workspace_id: "ws",
      filename: "cover.png",
      mime_type: "image/png",
      size: 9,
      alt_text: "A cover",
      retention_class: "library",
      asset_kind: "library",
    });
    expect(sent[0]?.headers["Idempotency-Key"]).toMatch(/^n8n:media\.uploadBinary:/);
    expect(sent[1]).toMatchObject({ signed: false, body: bytes });
    expect(sent[1]?.headers).toEqual({ "Content-Type": "image/png", "X-Signed": "1" });
    expect(sent[1]?.options.sendCredentialsOnCrossOriginRedirect).toBe(false);
    expect(sent[2]).toMatchObject({
      signed: true,
      body: { workspace_id: "ws", accept_pending: true },
    });
  });

  test("to our own server carries the key and is repeated", async () => {
    const url = "/api/v1/media/upload-session/m1/content";
    const busy = refusal(503, {}, { "retry-after": "0" });
    const { json, sent } = await upload([session({ url }), busy, { body: "" }, busy, stored]);
    expect(json).toEqual(stored.body);
    expect(sent.map(({ url: address }) => address)).toEqual([
      SESSION,
      `${ORIGIN}${url}`,
      `${ORIGIN}${url}`,
      `${SESSION}/m1/complete`,
      `${SESSION}/m1/complete`,
    ]);
    expect(sent.every(({ signed }) => signed)).toBe(true);
  });

  test("of a large file waits until the server has read it", async () => {
    const reading = { statusCode: 202, body: { id: "m1" }, headers: { "retry-after": "0" } };
    const { json, sent } = await upload([
      session({ url: "https://store.example/m1" }),
      { body: "" },
      reading,
      reading,
      stored,
    ]);
    expect(json).toEqual(stored.body);
    expect(sent.slice(2).map(({ url }) => url)).toEqual(Array(3).fill(`${SESSION}/m1/complete`));
  });

  test("to other storage is not repeated", async () => {
    const url = "https://store.example/m1";
    const { error, sent } = await upload([session({ url }), refusal(503, {})]);
    expect(error?.message).toContain("HTTP 503");
    expect(sent).toHaveLength(2);
  });

  test("ends at once when the workspace has the file", async () => {
    const media = { id: "m9", original_filename: "old.png", deduped: true };
    const { json, sent } = await upload([{ body: { media_id: "m9", deduped: true, media } }]);
    expect(json).toEqual(media);
    expect(sent).toHaveLength(1);
  });

  test("names the file as the person says, or by a word of ours when it has no name", async () => {
    const answers = [{ body: { deduped: true, media: { id: "m9" } } }];
    const named = await upload(answers, { fileName: "own.jpg", mimeType: "image/jpeg" });
    expect(named.sent[0]?.body).toMatchObject({ filename: "own.jpg", mime_type: "image/jpeg" });
    const bare = await upload(answers, {}, { fileName: undefined, mimeType: undefined });
    expect(bare.sent[0]?.body).toMatchObject({
      filename: "postmovo-upload",
      mime_type: "application/octet-stream",
    });
  });

  test("does not send the key to an end address that is not exactly ours", async () => {
    const path = "/api/v1/media/upload-session/m1/complete";
    const addresses = [
      `https://other.example${path}`,
      `https://me:key@post.example${path}`,
      `${path}?next=1`,
      `${path}#end`,
      "/api/v1/media/m1/complete",
      "/api/v1/media/upload-session/../../jobs/complete",
      "/api/v1/media/upload-session/m1/abort",
      "",
    ];
    for (const address of addresses) {
      const { error, sent } = await upload([session({ url: "https://store.example/m1" }, address)]);
      expect(error?.message).toContain("not its own");
      expect(sent).toHaveLength(1);
    }
  });
});
