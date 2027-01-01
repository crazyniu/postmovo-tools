import type {
  DestinationOption,
  MentionLookup,
  ProviderInfo,
  ProviderReadiness,
  SocialAccount,
} from "../api.generated.js";
import { type HttpClient, segment } from "../client.js";
import type { DestinationOptionGroups, DestinationOptionsQuery } from "../types.js";

export class Accounts {
  readonly #http: HttpClient;

  constructor(http: HttpClient) {
    this.#http = http;
  }

  async list(workspaceId: string): Promise<SocialAccount[]> {
    const query = { workspace_id: workspaceId };
    return (await this.#http.get<SocialAccount[] | null>("/accounts", { query })) ?? [];
  }

  /** People, pages and roles that a post of this account can mention. */
  async lookupMentions(accountId: string, query?: string): Promise<MentionLookup> {
    return this.#http.get(`/accounts/${segment(accountId)}/mentions`, { query: { query } });
  }

  /** The networks this server knows. */
  async providers(): Promise<ProviderInfo[]> {
    return (await this.#http.get<ProviderInfo[] | null>("/accounts/providers")) ?? [];
  }

  /** What is still missing before each network can publish. */
  async readiness(workspaceId: string): Promise<ProviderReadiness[]> {
    const query = { workspace_id: workspaceId };
    const answer = await this.#http.get<{ providers?: ProviderReadiness[] | null } | null>(
      "/provider-readiness",
      { query },
    );
    return answer?.providers ?? [];
  }

  /** The account's own choices for settings, such as boards, playlists or privacy levels. */
  async destinationOptions(
    accountId: string,
    query: DestinationOptionsQuery = {},
  ): Promise<DestinationOptionGroups> {
    const answer = await this.#http.get<{
      options?: Record<string, DestinationOption[] | null> | null;
    } | null>(`/accounts/${segment(accountId)}/destination-options`, { query });
    const groups = Object.entries(answer?.options ?? {});
    return Object.fromEntries(groups.map(([name, choices]) => [name, choices ?? []]));
  }
}
