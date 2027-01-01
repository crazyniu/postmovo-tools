import { vi } from "vitest";
import { HttpClient, type PostMovoClientOptions } from "../src/client.js";
import { PostMovo } from "../src/postmovo.js";

export interface Sent {
  method: string;
  url: string;
  path: string;
  query: Record<string, string>;
  headers: Record<string, string>;
  body: unknown;
  signal: AbortSignal;
}

type Answer = Response | Error | Promise<Response>;

export const json = (body: unknown, status = 200, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json", ...headers },
  });

/** A server that answers with these in turn, or with what the function says, and keeps what came. */
export function fakeServer(answers: Answer[] | ((request: Sent) => Answer)) {
  const sent: Sent[] = [];
  const fetch = vi.fn(async (input: string, init: RequestInit = {}) => {
    const url = new URL(input);
    const { body } = init;
    const request: Sent = {
      method: init.method ?? "GET",
      url: input,
      path: url.pathname,
      query: Object.fromEntries(url.searchParams),
      headers: { ...(init.headers as Record<string, string>) },
      body: typeof body === "string" ? JSON.parse(body) : body,
      signal: init.signal as AbortSignal,
    };
    sent.push(request);
    const answer = Array.isArray(answers) ? answers[sent.length - 1] : answers(request);
    if (!answer) throw new Error(`No answer is planned for ${request.method} ${input}.`);
    if (answer instanceof Error) throw answer;
    return answer;
  });
  const options = { baseUrl: "https://post.example", token: "secret-key", fetch };
  return {
    sent,
    fetch,
    http: (more: PostMovoClientOptions = {}) => new HttpClient({ ...options, ...more }),
    client: (more: PostMovoClientOptions = {}) => new PostMovo({ ...options, ...more }),
  };
}
