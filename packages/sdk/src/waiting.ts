import { pause } from "./client.js";
import { invalid, PostMovoError } from "./errors.js";

const DEFAULT_WAIT_MS = 120_000;
const DEFAULT_INTERVAL_MS = 3_000;
/** Asked for more, the server gives a page of its usual size, which would look like the last one. */
const LARGEST_PAGE = 200;

export interface WaitOptions {
  /** How long to wait at most. 120,000 when left out; 0 reads the state once. */
  timeoutMs?: number | undefined;
  /** Pause between two reads. 3,000 when left out. */
  intervalMs?: number | undefined;
}

export interface OffsetPageOptions {
  /** Items per page. 100 when left out, 200 at most. */
  limit?: number | undefined;
  /** Pages with items to read at most. 100 when left out. */
  maxPages?: number | undefined;
  /** Items to read at most. 10,000 when left out. */
  maxItems?: number | undefined;
}

/** Reads a state until it is one of the final ones or the time is over. */
export async function waitForStatus<T extends { id: string; status: string }>(
  read: () => Promise<T>,
  final: readonly string[],
  options: WaitOptions = {},
): Promise<T> {
  const { timeoutMs = DEFAULT_WAIT_MS, intervalMs = DEFAULT_INTERVAL_MS } = options;
  if (!(timeoutMs >= 0)) throw invalid("`timeoutMs` must be 0 or more.");
  if (!(intervalMs > 0)) throw invalid("`intervalMs` must be above 0.");
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    const state = await read();
    if (final.includes(state.status)) return state;
    const left = deadline - Date.now();
    if (left <= 0) {
      throw new PostMovoError(`${state.id} is still ${state.status} after ${timeoutMs} ms.`, {
        code: "timeout",
        details: { id: state.id, status: state.status },
      });
    }
    await pause(Math.min(intervalMs, left));
  }
}

/**
 * Every item of a list that is read by offset. More items or pages than allowed end
 * in a `validation` error, so a list is never cut off without a word.
 */
export async function* iterateOffsetPages<T>(
  fetchPage: (offset: number, limit: number) => Promise<readonly T[]> | readonly T[],
  options: OffsetPageOptions = {},
): AsyncGenerator<T, void, undefined> {
  const { limit: asked = 100, maxPages = 100, maxItems = 10_000 } = options;
  for (const [name, bound] of Object.entries({ limit: asked, maxPages, maxItems })) {
    if (!(bound > 0)) throw invalid(`\`${name}\` must be above 0.`);
  }
  const limit = Math.min(asked, LARGEST_PAGE);
  let items = 0;
  for (let page = 1; ; page += 1) {
    const found = await fetchPage(items, limit);
    if (found.length === 0) return;
    if (page > maxPages) throw invalid(`The list has more than ${maxPages} pages.`);
    for (const item of found) {
      if (items === maxItems) throw invalid(`The list has more than ${maxItems} items.`);
      items += 1;
      yield item;
    }
    if (found.length < limit) return;
  }
}
