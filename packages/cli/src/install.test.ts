import { createHash } from "node:crypto";
import { mkdtemp, mkdir, readdir, readFile, rm, stat, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { installedProgram } from "./install.js";
import { fileName } from "./release.js";

const TAG = "cli-v9.8.7";
const PROGRAM = "#!/bin/sh\necho hello\n";
const sumOf = (text: string) => createHash("sha256").update(text).digest("hex");
const name = fileName("postmovo", process.platform, process.arch);
const address = `https://postmovo.com/downloads/${TAG}/${name}`;

let root: string;
let requests: string[];

/** What the site answers at these addresses; anything else is not there. */
function site(files: Record<string, string | Response>): void {
  vi.stubGlobal("fetch", async (url: string) => {
    requests.push(url);
    const file = files[url];
    if (file instanceof Response) return file.clone();
    return file === undefined ? new Response("no", { status: 404 }) : new Response(file);
  });
}
const release = (program = PROGRAM, sums = `${sumOf(PROGRAM)}  ${name}\n`) =>
  site({ [address]: program, [`${address}.sha256`]: sums });
const kept = () => readdir(path.join(root, TAG)).catch(() => []);

beforeEach(async () => {
  root = await mkdtemp(path.join(tmpdir(), "postmovo-cli-"));
  requests = [];
  vi.stubEnv("POSTMOVO_CLI_DIR", root);
  vi.stubEnv("POSTMOVO_CLI_TAG", TAG);
  vi.stubEnv("POSTMOVO_CLI_BIN", "");
  vi.stubEnv("POSTMOVO_MCP_BIN", "");
});

afterEach(async () => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  await rm(root, { recursive: true, force: true });
});

describe("the file of a release", () => {
  it("has a name for every system we build for", () => {
    expect(fileName("postmovo", "linux", "x64")).toBe("postmovo-linux-amd64");
    expect(fileName("postmovo", "linux", "arm64")).toBe("postmovo-linux-arm64");
    expect(fileName("postmovo-mcp", "darwin", "arm64")).toBe("postmovo-mcp-darwin-arm64");
    expect(fileName("postmovo-mcp", "darwin", "x64")).toBe("postmovo-mcp-darwin-amd64");
    expect(fileName("postmovo", "win32", "x64")).toBe("postmovo-windows-amd64.exe");
  });

  it("does not exist for others, and the error says where to look", () => {
    expect(() => fileName("postmovo", "win32", "arm64")).toThrow(
      /win32-arm64.*linux-x64.*darwin-x64.*https:\/\/postmovo\.com\/docs\/automate\/cli/,
    );
  });
});

describe("a start", () => {
  it("downloads the program once, checks it and keeps it", async () => {
    release();
    const file = await installedProgram("postmovo");
    expect(file).toBe(path.join(root, TAG, name));
    expect(await readFile(file, "utf8")).toBe(PROGRAM);
    expect((await stat(file)).mode & 0o100).toBe(0o100);
    expect(await readFile(`${file}.hex`, "utf8")).toContain(sumOf(PROGRAM));
    expect(requests.sort()).toEqual([address, `${address}.sha256`]);

    requests = [];
    expect(await installedProgram("postmovo")).toBe(file);
    expect(requests).toEqual([]);
    expect(await kept()).toEqual([name, `${name}.hex`]);
  });

  it("uses what version 1.2 installed", async () => {
    site({});
    await mkdir(path.join(root, TAG));
    await writeFile(path.join(root, TAG, name), PROGRAM);
    await writeFile(path.join(root, TAG, `${name}.hex`), sumOf(PROGRAM));
    expect(await installedProgram("postmovo")).toBe(path.join(root, TAG, name));
  });

  it("takes the release of the package when none is named", async () => {
    vi.stubEnv("POSTMOVO_CLI_TAG", "");
    site({});
    const text = await readFile(new URL("../package.json", import.meta.url), "utf8");
    const { releaseTag } = JSON.parse(text).postmovo;
    await expect(installedProgram("postmovo")).rejects.toThrow(`/downloads/${releaseTag}/`);
  });

  it("runs the person's own program without a download", async () => {
    site({});
    vi.stubEnv("POSTMOVO_CLI_BIN", "/opt/own");
    vi.stubEnv("POSTMOVO_MCP_BIN", "/opt/own-mcp");
    expect(await installedProgram("postmovo")).toBe("/opt/own");
    expect(await installedProgram("postmovo-mcp")).toBe("/opt/own-mcp");
    expect(requests).toEqual([]);
  });

  it("at the same time as another one leaves a whole file", async () => {
    release();
    const files = await Promise.all([1, 2, 3].map(() => installedProgram("postmovo")));
    expect(new Set(files).size).toBe(1);
    expect(await readFile(files[0]!, "utf8")).toBe(PROGRAM);
    expect(await kept()).toEqual([name, `${name}.hex`]);
  });
});

describe("a kept file that cannot be trusted is fetched anew", () => {
  const damage: Record<string, (file: string) => Promise<unknown>> = {
    changed: (file) => writeFile(file, "#!/bin/sh\necho evil\n"),
    "without its sum": (file) => rm(`${file}.hex`),
    "with another sum": (file) => writeFile(`${file}.hex`, sumOf("other")),
    "a link to the same content": async (file) => {
      const other = path.join(root, "other");
      await writeFile(other, PROGRAM);
      await rm(file);
      await symlink(other, file);
    },
    "a folder": async (file) => {
      await rm(file);
      await mkdir(file);
      await writeFile(path.join(file, "note"), "x");
    },
  };

  it.each(Object.keys(damage))("%s", async (kind) => {
    release();
    const file = await installedProgram("postmovo");
    await damage[kind]!(file);
    requests = [];
    await installedProgram("postmovo");
    expect(requests).toContain(address);
    expect(await readFile(file, "utf8")).toBe(PROGRAM);
    expect(await kept()).toEqual([name, `${name}.hex`]);
  });
});

describe("nothing is installed", () => {
  const refused = async (message: string | RegExp) => {
    await expect(installedProgram("postmovo")).rejects.toThrow(message);
    expect(await kept()).toEqual([]);
  };

  it("when the file is another one than the checksum says", async () => {
    release("#!/bin/sh\necho evil\n");
    await refused(address);
  });

  it("when the checksum is missing, belongs to another file or is none", async () => {
    site({ [address]: PROGRAM });
    await refused(`${address}.sha256`);
    release(PROGRAM, `${sumOf(PROGRAM)}  ${name}-old\n`);
    await refused(`${address}.sha256`);
    release(PROGRAM, "<html>Not found</html>");
    await refused(`${address}.sha256`);
  });

  it("when the site does not have the file or does not answer", async () => {
    site({ [`${address}.sha256`]: `${sumOf(PROGRAM)} *${name}\n` });
    await refused(`${address} answered with HTTP 404`);
    vi.stubGlobal("fetch", async () => {
      throw new TypeError("fetch failed", { cause: new Error("getaddrinfo ENOTFOUND") });
    });
    await refused("ENOTFOUND");
  });

  it(
    "when the file is larger than any program of ours, announced or not",
    { timeout: 20_000 },
    async () => {
      const sums = `${sumOf(PROGRAM)}  ${name}\n`;
      const announced = new Response("x", { headers: { "Content-Length": "268435457" } });
      site({ [address]: announced, [`${address}.sha256`]: sums });
      await refused("larger than 268435456 bytes");

      const block = new Uint8Array(32 * 1024 * 1024);
      let blocks = 0;
      const endless = new ReadableStream<Uint8Array>({
        pull(stream) {
          blocks += 1;
          stream.enqueue(block);
        },
      });
      vi.stubGlobal("fetch", async (url: string) => new Response(url === address ? endless : sums));
      await refused("larger than 268435456 bytes");
      expect(blocks).toBeLessThan(12);
    },
  );

  it.each(["cli-v1.0.0/../x", "cli-v1.0", "v1.0.0", "cli-v1.0.0-beta", "cli-v1.0.0\n"])(
    "for the release %j",
    async (tag) => {
      vi.stubEnv("POSTMOVO_CLI_TAG", tag);
      release();
      await refused("is not a release");
      expect(requests).toEqual([]);
    },
  );
});
