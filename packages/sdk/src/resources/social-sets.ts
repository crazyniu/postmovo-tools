import type { ResolvedSettings, ResolveSettingsInput, SocialSet } from "../api.generated.js";
import { type HttpClient, segment } from "../client.js";

/** Channel groups. */
export class SocialSets {
  readonly #http: HttpClient;

  constructor(http: HttpClient) {
    this.#http = http;
  }

  async list(workspaceId: string): Promise<SocialSet[]> {
    const query = { workspace_id: workspaceId };
    return (await this.#http.get<SocialSet[] | null>("/social-sets", { query })) ?? [];
  }

  async get(id: string): Promise<SocialSet> {
    return this.#http.get(`/social-sets/${segment(id)}`);
  }

  /** The settings a format of one account has, with their choices. */
  async resolveSettings(input: ResolveSettingsInput): Promise<ResolvedSettings> {
    return this.#http.post("/social-sets/resolve-settings", input, { repeatable: true });
  }
}
