import type {
  EngagementDetail,
  EngagementPage,
  InboxActionInput,
  InboxActionResult,
  InboxFilters,
  InboxReadResult,
  InboxStateInput,
  RefreshCapabilityOutcome,
} from "../api.generated.js";
import { type HttpClient, segment } from "../client.js";
import type { InboxListQuery } from "../types.js";

/** Comments, mentions and reviews. */
export class Inbox {
  readonly #http: HttpClient;

  constructor(http: HttpClient) {
    this.#http = http;
  }

  async list(query: InboxListQuery): Promise<EngagementPage> {
    const { account_ids: accounts } = query;
    return this.#http.get("/engagement", { query: { ...query, account_ids: accounts?.join(",") } });
  }

  async get(workspaceId: string, itemId: string): Promise<EngagementDetail> {
    const query = { workspace_id: workspaceId };
    return this.#http.get(`/engagement/${segment(itemId)}`, { query });
  }

  /** Asks the networks for what is new. */
  async refresh(workspaceId: string): Promise<RefreshCapabilityOutcome> {
    return this.#http.post("/engagement/refresh", { workspace_id: workspaceId });
  }

  async setState(input: InboxStateInput): Promise<void> {
    await this.#http.post("/engagement/state", input);
  }

  /** Marks everything the filters match as read. */
  async markRead(filters: InboxFilters): Promise<InboxReadResult> {
    return this.#http.post("/engagement/read", filters);
  }

  /** Answers, hides or likes. Send the same `client_operation_id` when repeating a reply. */
  async act(itemId: string, input: InboxActionInput): Promise<InboxActionResult> {
    const repeatable = Boolean(input.client_operation_id?.trim());
    return this.#http.post(`/engagement/${segment(itemId)}/actions`, input, { repeatable });
  }
}
