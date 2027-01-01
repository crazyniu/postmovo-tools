import { PostMovoError, type PostMovoErrorCode } from "./errors.js";
import { SDK_VERSION } from "./version.js";

const DEFAULT_ORIGIN = "https://api.postmovo.com";
const API_ROOT = "/api/v1";
const DEFAULT_TIMEOUT_MS = 60_000;
const UPLOAD_BYTES_PER_MS = 32;
const REPEAT_AFTER_MS = 400;
const LONGEST_RETRY_AFTER_MS = 60_000;
const EXCERPT_LENGTH = 300;

export type Fetch = (url: string, init?: RequestInit) => Promise<Response>;

export interface PostMovoClientOptions {
  /** Origin of the server, without `/api/v1`. Else `POSTMOVO_URL`, `POSTMOVO_INSTANCE`, ours. */
  baseUrl?: string | undefined;
  /** API key. Else `POSTMOVO_TOKEN`. */
  token?: string | undefined;
  /** Time limit of one request, its answer included. 60,000 when left out. */
  timeoutMs?: number | undefined;
  /** Takes the place of the global `fetch`. */
  fetch?: Fetch | undefined;
  /** Lets the token and files travel over plain http, as on a server at home. */
  allowInsecureHttp?: boolean | undefined;
}

export interface RequestOptions {
  /** Values that are undefined, null or empty are left out. */
  query?: object | undefined;
  headers?: Record<string, string> | undefined;
  /** `false` sends no token. */
  auth?: boolean | undefined;
  /**
   * The server does this only once, or changes nothing by it. Without this, a write
   * whose answer is lost ends in `ambiguous`. Every `get` is repeatable.
   */
  repeatable?: boolean | undefined;
  signal?: AbortSignal | undefined;
}

export interface PutBytesOptions {
  method?: string | undefined;
  headers?: Record<string, string> | undefined;
  mimeType?: string | undefined;
  /** Left out, only an address of our own API gets the token. */
  auth?: boolean | undefined;
  signal?: AbortSignal | undefined;
}

export interface HttpAnswer<T> {
  status: number;
  headers: Headers;
  body: T;
}

export type FileBody = Uint8Array | ArrayBuffer | Blob;

interface Call {
  method: string;
  url: string;
  headers: Record<string, string>;
  body?: string | FileBody | undefined;
  timeoutMs: number;
  repeatable: boolean;
  signal?: AbortSignal | undefined;
}

/** Speaks HTTP with one PostMovo server. The token never leaves the server's origin. */
export class HttpClient {
  readonly baseUrl: string;
  readonly #origin: string;
  readonly #token: string | undefined;
  readonly #timeoutMs: number;
  readonly #fetch: Fetch;
  readonly #allowInsecureHttp: boolean;

  constructor(options: PostMovoClientOptions = {}) {
    const base = options.baseUrl || fromEnvironment("POSTMOVO_URL", "POSTMOVO_INSTANCE");
    this.baseUrl = (base || DEFAULT_ORIGIN).trim().replace(/\/+$/, "");
    this.#origin = originOf(this.baseUrl);
    this.#token = options.token || fromEnvironment("POSTMOVO_TOKEN");
    this.#timeoutMs = options.timeoutMs ?? DEFAULT_TIMEOUT_MS;
    const { fetch } = options;
    // Workers refuse a fetch that is called as somebody's method.
    this.#fetch = (url, init) => (fetch ?? globalThis.fetch)(url, init);
    this.#allowInsecureHttp = options.allowInsecureHttp ?? false;
  }

  /** The number of bytes in a file. */
  static sizeOf(body: FileBody): number {
    return body instanceof Blob ? body.size : body.byteLength;
  }

  requireToken(): string {
    if (this.#token) return this.#token;
    throw new PostMovoError("Set `token` or POSTMOVO_TOKEN to an API key of PostMovo.", {
      code: "missing_config",
    });
  }

  /** The address of a path below `/api/v1`. An absolute address stays as it is. */
  buildUrl(path: string, query?: object): string {
    const url = new URL(isAbsolute(path) ? path : `${this.baseUrl}${belowRoot(path)}`);
    for (const [name, value] of Object.entries(query ?? {})) {
      if (value !== undefined && value !== null && value !== "") {
        url.searchParams.set(name, String(value));
      }
    }
    return url.toString();
  }

  /** Whether an address belongs to this server. */
  owns(path: string): boolean {
    return URL.canParse(path, this.baseUrl) && new URL(this.buildUrl(path)).origin === this.#origin;
  }

  async get<T = unknown>(path: string, options?: RequestOptions): Promise<T> {
    const call = this.#jsonCall("GET", path, undefined, options);
    try {
      return (await this.#send<T>(call)).body;
    } catch (error) {
      if (!(error instanceof PostMovoError) || !isBusy(error.status)) throw error;
      await pause(error.retryAfterMs ?? REPEAT_AFTER_MS, options?.signal);
      return (await this.#send<T>(call)).body;
    }
  }

  async post<T = unknown>(path: string, body?: unknown, options?: RequestOptions): Promise<T> {
    return (await this.#send<T>(this.#jsonCall("POST", path, body, options))).body;
  }

  async put<T = unknown>(path: string, body?: unknown, options?: RequestOptions): Promise<T> {
    return (await this.#send<T>(this.#jsonCall("PUT", path, body, options))).body;
  }

  async patch<T = unknown>(path: string, body?: unknown, options?: RequestOptions): Promise<T> {
    return (await this.#send<T>(this.#jsonCall("PATCH", path, body, options))).body;
  }

  async delete<T = unknown>(path: string, options?: RequestOptions): Promise<T> {
    return (await this.#send<T>(this.#jsonCall("DELETE", path, undefined, options))).body;
  }

  /** Like `post`, for answers whose status or headers matter. */
  async postForResponse<T = unknown>(
    path: string,
    body?: unknown,
    options?: RequestOptions,
  ): Promise<HttpAnswer<T>> {
    return this.#send<T>(this.#jsonCall("POST", path, body, options));
  }

  /** Sends a file, to our API or to the storage address it named. */
  async putBytes(url: string, body: FileBody, options: PutBytesOptions = {}): Promise<void> {
    const target = this.buildUrl(url);
    const withToken = options.auth ?? !isAbsolute(url);
    if (!this.#allowInsecureHttp && new URL(target).protocol !== "https:") {
      throw refused(`A file goes to ${new URL(target).origin} only with \`allowInsecureHttp\`.`);
    }
    const headers: Record<string, string> = { ...options.headers };
    const named = Object.keys(headers).some((name) => name.toLowerCase() === "content-type");
    if (options.mimeType && !named) headers["Content-Type"] = options.mimeType;
    await this.#send({
      method: options.method ?? "PUT",
      url: target,
      headers: withToken ? { ...headers, ...this.#ownHeaders(target, true) } : headers,
      body,
      timeoutMs: this.#timeoutMs + HttpClient.sizeOf(body) / UPLOAD_BYTES_PER_MS,
      // The same bytes at the same address are the same file.
      repeatable: true,
      signal: options.signal,
    });
  }

  #jsonCall(method: string, path: string, body: unknown, options: RequestOptions = {}): Call {
    const url = this.buildUrl(path, options.query);
    const content = body === undefined ? {} : { "Content-Type": "application/json" };
    return {
      method,
      url,
      headers: {
        ...content,
        ...options.headers,
        ...this.#ownHeaders(url, options.auth !== false),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
      timeoutMs: this.#timeoutMs,
      repeatable: options.repeatable ?? method === "GET",
      signal: options.signal,
    };
  }

  #ownHeaders(url: string, withToken: boolean): Record<string, string> {
    const headers = { Accept: "application/json", "User-Agent": `postmovo-sdk/${SDK_VERSION}` };
    if (!withToken) return headers;
    const { origin, protocol } = new URL(url);
    if (origin !== this.#origin) {
      throw refused(`The token belongs to ${this.#origin} and is not sent to ${origin}.`);
    }
    if (protocol !== "https:" && !this.#allowInsecureHttp) {
      throw refused(`The token goes to ${origin} only with \`allowInsecureHttp\`.`);
    }
    return { ...headers, Authorization: `Bearer ${this.requireToken()}` };
  }

  async #send<T>(call: Call): Promise<HttpAnswer<T>> {
    const { method, url, headers, body } = call;
    // Not every runtime takes the token off a request it redirects to another host.
    const redirect = "Authorization" in headers ? "manual" : "follow";
    const { response, text } = await withinTime(call, async (signal) => {
      const init = { method, headers, redirect, signal, ...(body === undefined ? {} : { body }) };
      const response = await this.#fetch(url, init as RequestInit);
      return { response, text: await response.text() };
    }).catch((error: unknown) => {
      if (call.signal?.aborted) throw call.signal.reason;
      if (error instanceof PostMovoError) throw error;
      const reason = error instanceof Error ? error.message : String(error);
      const { origin } = new URL(url);
      throw new PostMovoError(`No answer from ${origin}: ${reason}`, {
        code: withoutAnswer(call, "network"),
        cause: error,
      });
    });
    const parsed = parseJson(text);
    const { status } = response;
    if (response.ok) return { status, headers: response.headers, body: parsed as T };
    if (status >= 300 && status < 400) {
      const target = response.headers.get("Location") ?? "another address";
      throw new PostMovoError(`${new URL(url).origin} sends requests on to ${target}.`, { status });
    }
    const excerpt = text.trim().slice(0, EXCERPT_LENGTH);
    throw new PostMovoError(messageIn(parsed) || excerpt || `HTTP ${status}`, {
      status,
      code: status === 408 || status >= 500 ? withoutAnswer(call) : undefined,
      details: parsed ?? (excerpt || undefined),
      retryAfterMs: retryAfter(response.headers),
    });
  }
}

/** The part of a path that an ID fills. */
export function segment(id: string): string {
  // An URL reads a part made of dots as "go up", even when it is escaped.
  if (!id || /^\.+$/.test(id)) {
    throw new PostMovoError(`"${id}" is not an ID.`, { code: "validation" });
  }
  return encodeURIComponent(id);
}

export function retryAfter(headers: Headers): number | undefined {
  const value = headers.get("Retry-After")?.trim() ?? "";
  return /^\d+$/.test(value) ? Math.min(Number(value) * 1000, LONGEST_RETRY_AFTER_MS) : undefined;
}

/** Waits, or ends with the signal's reason. */
export function pause(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) return reject(signal.reason);
    const stop = () => {
      clearTimeout(timer);
      reject(signal?.reason);
    };
    const timer = setTimeout(() => {
      signal?.removeEventListener("abort", stop);
      resolve();
    }, ms);
    signal?.addEventListener("abort", stop, { once: true });
  });
}

/** The first of these variables that has a value. Workers have no `process`. */
export function fromEnvironment(...names: string[]): string | undefined {
  const variables = typeof process === "undefined" ? undefined : process.env;
  return names.map((name) => variables?.[name]).find(Boolean);
}

/** Runs a request until it ends, its time is over or its caller stops it. */
async function withinTime<T>(call: Call, run: (signal: AbortSignal) => Promise<T>): Promise<T> {
  const { signal, timeoutMs } = call;
  if (signal?.aborted) throw signal.reason;
  const controller = new AbortController();
  let end = () => {};
  const ended = new Promise<never>((_, reject) => {
    const stop = (reason: unknown) => {
      reject(reason);
      controller.abort(reason);
    };
    const timer = setTimeout(() => {
      const code = withoutAnswer(call, "timeout");
      stop(new PostMovoError(`No answer within ${Math.round(timeoutMs)} ms.`, { code }));
    }, timeoutMs);
    const leave = () => stop(signal?.reason);
    signal?.addEventListener("abort", leave, { once: true });
    end = () => {
      clearTimeout(timer);
      signal?.removeEventListener("abort", leave);
    };
  });
  try {
    // A fetch of somebody's own may not listen to the signal.
    return await Promise.race([run(controller.signal), ended]);
  } finally {
    end();
  }
}

/** What to call a failure after which the server may have done the work all the same. */
function withoutAnswer(call: Call, code?: PostMovoErrorCode): PostMovoErrorCode | undefined {
  return call.repeatable ? code : "ambiguous";
}

const refused = (message: string) => new PostMovoError(message, { code: "missing_config" });
const isBusy = (status = 0) => status === 429 || status >= 500;
const isAbsolute = (address: string) => /^[a-z][a-z\d+.-]*:/i.test(address);

function belowRoot(path: string): string {
  const absolute = path.startsWith("/") ? path : `/${path}`;
  return /^\/api\/v1(?:[/?]|$)/.test(absolute) ? absolute : `${API_ROOT}${absolute}`;
}

function originOf(baseUrl: string): string {
  try {
    return new URL(baseUrl).origin;
  } catch {
    throw refused(`"${baseUrl}" is not the address of a server, such as ${DEFAULT_ORIGIN}.`);
  }
}

function parseJson(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return null;
  }
}

function messageIn(body: unknown): string | undefined {
  if (!body || typeof body !== "object") return undefined;
  const { detail, message, error, title } = body as Record<string, unknown>;
  const texts = [detail, message, error, title];
  return texts.find((text): text is string => typeof text === "string" && text.trim() !== "");
}
