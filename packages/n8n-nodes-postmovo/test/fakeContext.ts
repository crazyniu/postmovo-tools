import type { IExecuteFunctions, ILoadOptionsFunctions } from "n8n-workflow";

export interface Sent {
  method: string;
  url: string;
  qs?: Record<string, unknown>;
  body?: any;
  headers: Record<string, string>;
  /** Whether n8n adds the person's API key. */
  signed: boolean;
  options: Record<string, unknown>;
}

export interface Answer {
  statusCode?: number;
  headers?: Record<string, string>;
  body?: unknown;
}

export const ORIGIN = "https://post.example";

/** An answer the way n8n reports a refusal: its own error around the one of its HTTP client. */
export function refusal(status: number, data: unknown, headers: Record<string, string> = {}) {
  const client = Object.assign(new Error(`Request failed with status code ${status}`), {
    response: { status, headers, data },
  });
  return new Error("Bad request - please check your parameters", { cause: client });
}

/** What n8n hands a node: its fields for each item, its memory and a way to send requests. */
export function fakeContext(settings: {
  parameters: Record<string, unknown> | Record<string, unknown>[];
  answers: (Answer | Error)[] | ((request: Sent) => Answer | Error);
  baseUrl?: string;
  timeZone?: string;
  continueOnFail?: boolean;
  binary?: { bytes: Buffer; fileName?: string; mimeType?: string };
  memory?: Record<string, unknown>;
  round?: number;
}) {
  const { answers, binary, memory = {} } = settings;
  const items = [settings.parameters].flat();
  const sent: Sent[] = [];
  const answer = (signed: boolean) => async (options: any) => {
    const { method, url, qs, body, headers = {} } = options;
    const request: Sent = { method, url, qs, body, headers: { ...headers }, signed, options };
    // The node goes on working with its objects, the test wants what was sent.
    if (body && !Buffer.isBuffer(body)) request.body = structuredClone(body);
    sent.push(request);
    const next = typeof answers === "function" ? answers(request) : answers[sent.length - 1];
    if (!next) throw new Error(`No answer is planned for ${method} ${url}`);
    if (next instanceof Error) throw next;
    return { statusCode: 200, headers: {}, ...next };
  };
  const signed = answer(true);
  const context = {
    getInputData: () => items.map(() => ({ json: {} })),
    getCredentials: async () => ({ baseUrl: settings.baseUrl ?? ORIGIN }),
    getNodeParameter: (name: string, item: number, fallback: unknown) =>
      items[item]?.[name] ?? fallback,
    getCurrentNodeParameter: (name: string) => items[0]?.[name],
    getTimezone: () => settings.timeZone ?? "UTC",
    getContext: () => memory,
    getWorkflowDataProxy: () => ({ $runIndex: settings.round ?? 0 }),
    getNode: () => ({ name: "PostMovo", type: "postMovo", typeVersion: 1 }),
    continueOnFail: () => settings.continueOnFail ?? false,
    helpers: {
      httpRequestWithAuthentication: (_credential: string, options: unknown) => signed(options),
      httpRequest: answer(false),
      assertBinaryData: () => ({ fileName: binary?.fileName, mimeType: binary?.mimeType }),
      getBinaryDataBuffer: async () => binary?.bytes,
    },
  };
  return { sent, context: context as unknown as IExecuteFunctions & ILoadOptionsFunctions };
}
