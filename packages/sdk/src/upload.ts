import type {
  MediaAssetKind,
  MediaSource,
  MediaUploadRequest,
  MediaUploadResult,
} from "./api.generated.js";
import { type FileBody, HttpClient, pause, retryAfter } from "./client.js";
import { invalid, PostMovoError } from "./errors.js";

const PARTS_AT_ONCE = 4;
const PART_REPEATS = 3;
const COMPLETE_TRIES = 5;
const FIRST_REPEAT_MS = 500;
const PENDING_PAUSE_MS = 2_000;
const LONGEST_CHECK_MS = 20 * 60_000;

export interface UploadMediaInput {
  workspaceId: string;
  file: FileBody;
  filename: string;
  mimeType: string;
  altText?: string | undefined;
  /** Where the file comes from. `upload` when left out. */
  source?: MediaSource | undefined;
  /** `library` when left out. */
  assetKind?: MediaAssetKind | undefined;
  /** `library` keeps the file, `temporary` only as long as posts need it. */
  retentionClass?: "library" | "temporary" | undefined;
  tagId?: string | undefined;
  parentMediaId?: string | undefined;
  /** SHA-256 of the file in hex. A file the workspace has already is not sent again. */
  clientSha256?: string | undefined;
  /** Stops the upload, which then fails with the signal's reason. */
  signal?: AbortSignal | undefined;
  /** Gets the share of the file that has arrived, from 0 to 1. */
  onProgress?: ((fraction: number) => void) | undefined;
}

interface Session {
  method: string;
  url: string;
  headers: Record<string, string>;
  completeUrl: string;
  parts?: PartPlan;
}

interface PartPlan {
  size: number;
  count: number;
  perRequest: number;
  signUrl: string;
  abortUrl: string;
}

interface SignedPart {
  method: string;
  url: string;
  headers: Record<string, string>;
}

/** Reserves a place for the file, sends it and waits until the server has checked it. */
export async function uploadMedia(
  http: HttpClient,
  input: UploadMediaInput,
): Promise<MediaUploadResult> {
  const { workspaceId, file, signal } = input;
  const answer = await http.post("/media/upload-session", sessionRequest(input), { signal });
  const session = readSession(http, answer, HttpClient.sizeOf(file));
  if (session === "deduped") {
    input.onProgress?.(1);
    return storedAlready(input, answer as { media_id: string });
  }
  if (session.parts) {
    await sendParts(http, input, session.parts);
  } else {
    const { method, url, headers } = session;
    await http.putBytes(url, file, { method, headers, mimeType: input.mimeType, signal });
    input.onProgress?.(1);
  }
  return complete(http, session.completeUrl, workspaceId, signal);
}

function sessionRequest(input: UploadMediaInput): MediaUploadRequest {
  return {
    workspace_id: input.workspaceId,
    filename: input.filename,
    mime_type: input.mimeType,
    size: HttpClient.sizeOf(input.file),
    source: input.source ?? "upload",
    asset_kind: input.assetKind ?? "library",
    retention_class: input.retentionClass ?? "library",
    accept_multipart: true,
    // JSON leaves out what is undefined.
    alt_text: input.altText || undefined,
    tag_id: input.tagId || undefined,
    parent_media_id: input.parentMediaId || undefined,
    client_sha256: input.clientSha256 || undefined,
  };
}

function storedAlready(input: UploadMediaInput, answer: { media_id: string }): MediaUploadResult {
  return {
    id: answer.media_id,
    mime_type: input.mimeType,
    url: `/media/${answer.media_id}`,
    size: HttpClient.sizeOf(input.file),
    deduped: true,
    alt_text: input.altText ?? "",
    original_filename: input.filename,
  };
}

/** Checks the server's plan before the first byte leaves. */
function readSession(http: HttpClient, answer: unknown, total: number): Session | "deduped" {
  const { text, count, address } = reader(http, answer);
  text("media_id");
  const { deduped } = answer as { deduped?: unknown };
  if (typeof deduped !== "boolean") throw unusable("deduped");
  if (deduped) return "deduped";
  const url = text("upload.url");
  if (!URL.canParse(url, http.baseUrl)) throw unusable("upload.url");
  const session: Session = {
    method: text("upload.method"),
    url,
    headers: headersIn((answer as { upload: object }).upload),
    completeUrl: address("complete_url"),
  };
  if (valueAt(answer, "upload.mode") !== "multipart") return session;
  const parts: PartPlan = {
    size: count("upload.multipart.part_size"),
    count: count("upload.multipart.part_count"),
    perRequest: count("upload.multipart.max_parts_per_request"),
    signUrl: address("upload.multipart.parts_url"),
    abortUrl: address("upload.multipart.abort_url"),
  };
  // Parts that do not add up to the file would leave out its end.
  if (Math.ceil(total / parts.size) !== parts.count) throw unusable("upload.multipart.part_count");
  return { ...session, parts };
}

function reader(http: HttpClient, answer: unknown) {
  const text = (path: string): string => {
    const value = valueAt(answer, path);
    if (typeof value === "string" && value) return value;
    throw unusable(path);
  };
  const count = (path: string): number => {
    const value = valueAt(answer, path);
    if (Number.isInteger(value) && (value as number) > 0) return value as number;
    throw unusable(path);
  };
  /** An address that will get the token, so it must be one of the server itself. */
  const address = (path: string): string => {
    const value = text(path);
    if (http.owns(value)) return value;
    throw unusable(path);
  };
  return { text, count, address };
}

async function sendParts(http: HttpClient, input: UploadMediaInput, plan: PartPlan): Promise<void> {
  const { file, workspaceId, onProgress } = input;
  const stop = new AbortController();
  const leave = () => stop.abort(input.signal?.reason);
  if (input.signal?.aborted) leave();
  input.signal?.addEventListener("abort", leave, { once: true });
  const { signal } = stop;
  const total = HttpClient.sizeOf(file);

  const sign = async (numbers: number[]): Promise<Map<number, SignedPart>> => {
    const body = { workspace_id: workspaceId, part_numbers: numbers };
    return readParts(await http.post(plan.signUrl, body, { signal }), numbers);
  };
  // Whoever comes first asks for the batch, the others wait for the same answer.
  const batches = new Map<number, Promise<Map<number, SignedPart>>>();
  const addressOf = async (number: number): Promise<SignedPart> => {
    const batch = Math.floor((number - 1) / plan.perRequest);
    let signed = batches.get(batch);
    if (!signed) {
      const first = batch * plan.perRequest + 1;
      const length = Math.min(plan.perRequest, plan.count - first + 1);
      signed = sign(Array.from({ length }, (_, index) => first + index));
      batches.set(batch, signed);
    }
    return (await signed).get(number)!;
  };

  let sent = 0;
  const sendPart = async (number: number): Promise<void> => {
    const start = (number - 1) * plan.size;
    const bytes = slice(file, start, Math.min(start + plan.size, total));
    let target = await addressOf(number);
    for (let repeat = 0; ; repeat += 1) {
      try {
        const { method, url, headers } = target;
        await http.putBytes(url, bytes, { method, headers, signal });
        break;
      } catch (error) {
        const { status } = error as { status?: number };
        if (signal.aborted || repeat === PART_REPEATS) throw error;
        if (status === 403) {
          // The address has run out.
          target = (await sign([number])).get(number)!;
        } else if (isPassing(error)) {
          await pause(FIRST_REPEAT_MS * 2 ** repeat, signal);
        } else {
          throw error;
        }
      }
    }
    sent += HttpClient.sizeOf(bytes);
    onProgress?.(sent / total);
  };

  let next = 1;
  const work = async (): Promise<void> => {
    while (next <= plan.count && !signal.aborted) {
      const number = next;
      next += 1;
      await sendPart(number).catch((error: unknown) => {
        stop.abort(error);
        throw error;
      });
    }
  };
  await Promise.allSettled(Array.from({ length: PARTS_AT_ONCE }, work));
  input.signal?.removeEventListener("abort", leave);
  if (!signal.aborted) return;
  await http.post(plan.abortUrl, { workspace_id: workspaceId }).catch(() => undefined);
  throw signal.reason;
}

/** Says that the file has arrived. Repeating this is safe, unlike other writes. */
async function complete(
  http: HttpClient,
  url: string,
  workspaceId: string,
  signal: AbortSignal | undefined,
): Promise<MediaUploadResult> {
  const deadline = Date.now() + LONGEST_CHECK_MS;
  const body = { workspace_id: workspaceId, accept_pending: true };
  let failures = 0;
  for (;;) {
    let wait: number;
    try {
      const answer = await http.postForResponse<MediaUploadResult>(url, body, { signal });
      if (answer.status !== 202) return answer.body;
      failures = 0;
      wait = retryAfter(answer.headers) ?? PENDING_PAUSE_MS;
    } catch (error) {
      failures += 1;
      if (signal?.aborted || !isPassing(error) || failures === COMPLETE_TRIES) throw error;
      wait = Math.max(error.retryAfterMs ?? 0, FIRST_REPEAT_MS * 2 ** (failures - 1));
    }
    const left = deadline - Date.now();
    if (left <= 0) {
      throw new PostMovoError("The server is still checking the file.", {
        code: "timeout",
        status: 202,
      });
    }
    await pause(Math.min(wait, left), signal);
  }
}

function readParts(answer: unknown, numbers: number[]): Map<number, SignedPart> {
  const { parts } = (answer ?? {}) as { parts?: unknown };
  const found = new Map<number, SignedPart>();
  for (const part of Array.isArray(parts) ? (parts as Record<string, unknown>[]) : []) {
    const { part_number: number, method, url } = part;
    if (typeof number !== "number" || typeof method !== "string" || typeof url !== "string") break;
    found.set(number, { method, url, headers: headersIn(part) });
  }
  const missing = numbers.find((number) => !found.has(number));
  if (missing === undefined) return found;
  throw invalid(`The server named no address for part ${missing} of the file.`);
}

/** Whether a repetition can help: no answer, too busy, or a fault of the server. */
function isPassing(error: unknown): error is PostMovoError {
  if (!(error instanceof PostMovoError)) return false;
  const { status, retryable } = error;
  if (status === undefined) return retryable;
  return status === 408 || status === 429 || status >= 500;
}

function slice(file: FileBody, start: number, end: number): FileBody {
  return file instanceof Uint8Array ? file.subarray(start, end) : file.slice(start, end);
}

function headersIn(target: object): Record<string, string> {
  const { headers } = target as { headers?: Record<string, string> | null };
  return headers ?? {};
}

function valueAt(answer: unknown, path: string): unknown {
  return path.split(".").reduce<unknown>((value, key) => {
    return value && typeof value === "object" ? (value as Record<string, unknown>)[key] : undefined;
  }, answer);
}

// An answer can hold signed addresses, so the error names the field alone.
const unusable = (path: string) =>
  invalid(`The server's plan for the upload has no usable \`${path}\`.`);
