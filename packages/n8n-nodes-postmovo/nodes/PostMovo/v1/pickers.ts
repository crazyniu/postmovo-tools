import type {
  ILoadOptionsFunctions,
  INodeListSearchItems,
  INodeListSearchResult,
} from "n8n-workflow";

import { picked } from "./actions/request";
import type { PickerSearch } from "./actions/table";
import { nextCursor } from "./pages";
import { type ApiAnswer, optionsFor, originFor, send } from "./transport";

const PAGE_SIZE = 50;
/** Pages to look through at once for a word that few posts have. */
const PAGES_AT_ONCE = 10;

type Search = (
  this: ILoadOptionsFunctions,
  filter?: string,
  paginationToken?: string,
) => Promise<INodeListSearchResult>;
type Entry = Record<string, string | null | undefined>;

const NOTHING: INodeListSearchResult = { results: [] };

/** The entries of the lists that the pickers show. */
export const listSearch: Record<PickerSearch, Search> = {
  async searchWorkspaces(filter) {
    const { body } = await read(this, "/workspaces");
    return { results: matching(entriesOf(body), ({ name }) => name, filter) };
  },

  async searchAccounts(filter) {
    const workspace = workspaceOf(this);
    if (!workspace) return NOTHING;
    const { body } = await read(this, "/accounts", { workspace_id: workspace });
    const label = (account: Entry) =>
      `${account.platform} - ${account.display_name || account.account_username || account.id}`;
    return { results: matching(entriesOf(body), label, filter) };
  },

  async searchSocialSets(filter) {
    const workspace = workspaceOf(this);
    if (!workspace) return NOTHING;
    const { body } = await read(this, "/social-sets", { workspace_id: workspace });
    return { results: matching(entriesOf(body), ({ name }) => name, filter) };
  },

  async searchPosts(filter, paginationToken) {
    const workspace = workspaceOf(this);
    if (!workspace) return NOTHING;
    const query = { workspace_id: workspace, limit: PAGE_SIZE };
    let cursor = paginationToken;
    // An empty page would look like the end of the list.
    for (let page = 1; ; page += 1) {
      const answer = await read(this, "/publications", { ...query, ...(cursor ? { cursor } : {}) });
      const label = ({ title, source_text: words }: Entry) => title || words?.slice(0, 80);
      const results = matching(entriesOf(answer.body), label, filter);
      cursor = nextCursor(answer) || undefined;
      if (results.length > 0 || !cursor || page === PAGES_AT_ONCE) {
        return { results, paginationToken: cursor };
      }
    }
  },

  async searchTrackedLinks(filter, paginationToken) {
    const workspace = workspaceOf(this);
    if (!workspace) return NOTHING;
    const offset = Number(paginationToken ?? 0);
    const { body } = await read(this, `/workspaces/${encodeURIComponent(workspace)}/links`, {
      limit: PAGE_SIZE,
      offset,
      ...(filter ? { q: filter } : {}),
    });
    const { links, total = 0 } = (body ?? {}) as { links?: unknown; total?: number };
    const entries = entriesOf(links);
    const label = ({ title, short_url: address }: Entry) =>
      title ? `${title} - ${address}` : address;
    const end = offset + entries.length;
    return {
      results: matching(entries, label),
      paginationToken: entries.length > 0 && end < total ? String(end) : undefined,
    };
  },
};

const read = async (
  context: ILoadOptionsFunctions,
  path: string,
  query: Record<string, number | string> = {},
): Promise<ApiAnswer> =>
  send(context, optionsFor(await originFor(context), { method: "GET", path, query }), true);

/** The workspace chosen above the picker. */
const workspaceOf = (context: ILoadOptionsFunctions): string =>
  String(picked(context.getCurrentNodeParameter("workspaceId")) ?? "");

const entriesOf = (list: unknown): Entry[] => (Array.isArray(list) ? (list as Entry[]) : []);

/** The entries whose label or ID holds the text. */
function matching(
  entries: Entry[],
  labelOf: (entry: Entry) => string | null | undefined,
  filter = "",
): INodeListSearchItems[] {
  const wanted = filter.trim().toLowerCase();
  return entries
    .map((entry) => ({ name: labelOf(entry) || String(entry.id), value: String(entry.id) }))
    .filter(({ name, value }) => `${name}\n${value}`.toLowerCase().includes(wanted));
}
