import type { IHttpRequestOptions } from "n8n-workflow";

import type { Action } from "./actions/table";
import { headerOf } from "./errors";
import { type ApiAnswer, type Caller, send } from "./transport";

const PAGE_SIZE = 100;

/** The results in an answer: the entries of a list, or the answer itself. */
export function resultsIn(action: Action, body: unknown): unknown[] {
  if (!action.list) return [body];
  const list =
    typeof action.list === "string"
      ? (body as Record<string, unknown> | null)?.[action.list]
      : body;
  if (Array.isArray(list)) return list;
  // The API writes an empty list as null.
  if (list === null || body === null) return [];
  throw new Error("PostMovo answered without the list that was asked for");
}

/** The address of the page after this one; empty on the last. */
export const nextCursor = (answer: ApiAnswer): string => headerOf(answer.headers, "x-next-cursor");

/** Reads a list to its end, page after page. */
export async function allResults(
  context: Caller,
  action: Action,
  options: IHttpRequestOptions,
): Promise<unknown[]> {
  const found: unknown[] = [];
  const seen = new Set<string>();
  let place: Record<string, number | string> = {};
  for (;;) {
    const page = { ...options, qs: { ...options.qs, limit: PAGE_SIZE, ...place } };
    const answer = await send(context, page, true);
    const results = resultsIn(action, answer.body);
    found.push(...results);
    if (action.pages === "cursor") {
      const cursor = nextCursor(answer);
      if (!cursor) return found;
      if (seen.has(cursor)) throw new Error("PostMovo named the same page twice");
      seen.add(cursor);
      place = { cursor };
    } else {
      const { total } = (answer.body ?? {}) as { total?: unknown };
      if (results.length === 0 || (typeof total === "number" && found.length >= total))
        return found;
      place = { offset: found.length };
    }
  }
}
