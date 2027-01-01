import type { IExecuteFunctions, IHttpRequestOptions, ILoadOptionsFunctions } from "n8n-workflow";
import { sleep } from "n8n-workflow";

import type { ApiRequest } from "./actions/request";
import { answerOf, headerOf, toPostMovoNodeError } from "./errors";

export type Caller = IExecuteFunctions | ILoadOptionsFunctions;

export interface ApiAnswer {
  statusCode?: number;
  headers?: Record<string, unknown>;
  body: unknown;
}

const API_ROOT = "/api/v1";
const TRIES = 3;
const BUSY = [429, 502, 503, 504];
const FIRST_PAUSE_MS = 250;
const LONGEST_OWN_PAUSE_MS = 2_000;
const LONGEST_PAUSE_MS = 5 * 60_000;
// The server counts requests by the program that sends them and knows this one by this name.
const USER_AGENT = "n8n-nodes-postmovo/1";

/** The address of the server as the credential names it, checked and without a path. */
export function serverOrigin(baseUrl: unknown): string {
  const text = String(baseUrl ?? "").trim();
  if (!URL.canParse(text)) {
    throw new Error("Base URL must be an address such as https://api.postmovo.com");
  }
  const url = new URL(text);
  if (url.protocol !== "https:" && url.protocol !== "http:") {
    throw new Error(`Base URL must begin with https:// or http://, not ${url.protocol}`);
  }
  if (!/^\/*$/.test(url.pathname) || url.search || url.hash || url.username || url.password) {
    throw new Error(`Base URL must be the address of the server alone: enter ${url.origin}`);
  }
  return url.origin;
}

/** The server that the credential of this node names. */
export async function originFor(context: Caller): Promise<string> {
  return serverOrigin((await context.getCredentials("postMovoApi")).baseUrl);
}

export function optionsFor(origin: string, request: ApiRequest, key?: string): IHttpRequestOptions {
  return {
    method: request.method,
    url: `${origin}${API_ROOT}${request.path}`,
    ...(Object.keys(request.query).length > 0 ? { qs: request.query } : {}),
    ...(request.body ? { body: request.body } : {}),
    ...(key ? { headers: { "Idempotency-Key": key } } : {}),
    json: true,
  };
}

/**
 * Sends a request with the person's API key. Only one that may be sent twice is repeated,
 * and only after no answer or a busy server.
 */
export async function send(
  context: Caller,
  options: IHttpRequestOptions,
  mayRepeat: boolean,
): Promise<ApiAnswer> {
  const request: IHttpRequestOptions = {
    ...options,
    headers: { ...options.headers, "User-Agent": USER_AGENT },
    returnFullResponse: true,
    sendCredentialsOnCrossOriginRedirect: false,
  };
  for (let attempt = 1; ; attempt += 1) {
    try {
      return (await context.helpers.httpRequestWithAuthentication.call(
        context,
        "postMovoApi",
        request,
      )) as ApiAnswer;
    } catch (error) {
      const pause = mayRepeat && attempt < TRIES ? pauseAfter(error, attempt) : undefined;
      if (pause === undefined) throw toPostMovoNodeError(context.getNode(), error);
      await sleep(pause);
    }
  }
}

/** How long to wait before the next try, or nothing when another one cannot help. */
function pauseAfter(error: unknown, attempt: number): number | undefined {
  const answer = answerOf(error);
  if (answer && !BUSY.includes(answer.statusCode ?? 0)) return undefined;
  const asked = headerOf(answer?.headers, "retry-after").trim();
  const wait = /^\d+$/.test(asked) ? Number(asked) * 1000 : Date.parse(asked) - Date.now();
  if (Number.isNaN(wait))
    return Math.min(FIRST_PAUSE_MS * 2 ** (attempt - 1), LONGEST_OWN_PAUSE_MS);
  return wait > LONGEST_PAUSE_MS ? undefined : Math.max(wait, 0);
}
