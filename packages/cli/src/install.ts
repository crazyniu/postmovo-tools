import { createHash, randomUUID } from "node:crypto";
import { createReadStream } from "node:fs";
import { lstat, mkdir, open, readFile, rename, rm, writeFile } from "node:fs/promises";
import path from "node:path";
import { ownProgram, type Program, releaseFile, type ReleaseFile } from "./release.js";

const LARGEST_PROGRAM = 256 * 1024 * 1024;
const LARGEST_SUM_FILE = 64 * 1024;

/** The program to run: the person's own, the kept one, or a fresh download. */
export async function installedProgram(program: Program): Promise<string> {
  const own = ownProgram(program);
  if (own) return own;
  const file = releaseFile(program);
  if (!(await isIntact(file))) await install(file);
  return file.path;
}

const sumPath = (file: ReleaseFile): string => `${file.path}.hex`;

/** Whether the kept file is still the one that was checked. Any doubt says no. */
async function isIntact(file: ReleaseFile): Promise<boolean> {
  try {
    // `lstat` does not follow a link, so a link is no file.
    if (!(await lstat(file.path)).isFile() || !(await lstat(sumPath(file))).isFile()) return false;
    const sum = (await readFile(sumPath(file), "utf8")).trim().toLowerCase();
    const hash = createHash("sha256");
    for await (const chunk of createReadStream(file.path)) hash.update(chunk as Buffer);
    return hash.digest("hex") === sum;
  } catch {
    return false;
  }
}

async function install(file: ReleaseFile): Promise<void> {
  const wanted = await publishedSum(file);
  await mkdir(path.dirname(file.path), { recursive: true });
  // Nobody sees the file under its own name before it is whole and checked.
  const draft = `${file.path}.${randomUUID()}`;
  try {
    const sum = await download(file.url, draft);
    if (sum !== wanted) throw new Error(`${file.url} is not the file its checksum names`);
    await writeFile(`${draft}.hex`, `${sum}\n`, { flag: "wx" });
    await put(draft, file.path);
    await put(`${draft}.hex`, sumPath(file));
  } catch (error) {
    // Windows does not replace a program that another start is running already.
    if (!(await isIntact(file))) throw error;
  } finally {
    await rm(draft, { force: true });
    await rm(`${draft}.hex`, { force: true });
  }
}

async function put(from: string, to: string): Promise<void> {
  const there = await lstat(to).catch(() => undefined);
  if (there?.isDirectory()) await rm(to, { recursive: true, force: true });
  await rename(from, to);
}

/** The checksum our site names for the file, in the form of `sha256sum`. */
async function publishedSum(file: ReleaseFile): Promise<string> {
  const url = `${file.url}.sha256`;
  let text = "";
  const decoder = new TextDecoder();
  for await (const chunk of contentOf(url, LARGEST_SUM_FILE)) {
    text += decoder.decode(chunk, { stream: true });
  }
  for (const line of text.split(/\r?\n/)) {
    const [, sum, name] = /^([\da-f]{64}) [ *](.+)$/i.exec(line) ?? [];
    if (sum && name === file.name) return sum.toLowerCase();
  }
  throw new Error(`${url} has no checksum of ${file.name}`);
}

/** Writes the file and returns its SHA-256. */
async function download(url: string, target: string): Promise<string> {
  const hash = createHash("sha256");
  const output = await open(target, "wx", 0o755);
  try {
    for await (const chunk of contentOf(url, LARGEST_PROGRAM)) {
      hash.update(chunk);
      await output.writeFile(chunk);
    }
  } finally {
    await output.close();
  }
  return hash.digest("hex");
}

/** The bytes of an address. More of them than allowed are an error, announced or not. */
async function* contentOf(url: string, most: number): AsyncGenerator<Uint8Array> {
  const response = await fetch(url).catch((error: unknown) => {
    throw new Error(`${url} does not answer: ${reasonOf(error)}`);
  });
  if (!response.ok) throw new Error(`${url} answered with HTTP ${response.status}`);
  const tooLarge = () => new Error(`${url} is larger than ${most} bytes`);
  if (Number(response.headers.get("Content-Length") ?? 0) > most) {
    response.body?.cancel().catch(() => undefined);
    throw tooLarge();
  }
  let size = 0;
  // Leaving the loop early also ends the download.
  for await (const chunk of (response.body ?? []) as AsyncIterable<Uint8Array>) {
    size += chunk.byteLength;
    if (size > most) throw tooLarge();
    yield chunk;
  }
}

/** `fetch` hides what went wrong in the cause of its error. */
function reasonOf(error: unknown): string {
  const { cause, message } = error as { cause?: { message?: string }; message?: string };
  return cause?.message || message || String(error);
}
