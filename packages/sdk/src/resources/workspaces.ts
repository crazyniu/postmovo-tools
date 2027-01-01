import type { Workspace } from "../api.generated.js";
import type { HttpClient } from "../client.js";

export class Workspaces {
  readonly #http: HttpClient;

  constructor(http: HttpClient) {
    this.#http = http;
  }

  async list(): Promise<Workspace[]> {
    return (await this.#http.get<Workspace[] | null>("/workspaces")) ?? [];
  }

  /**
   * The answer holds the new workspace's `id`, `name`, `organization_id` and
   * `created_at`; `list` has the other fields.
   */
  async create(name: string): Promise<Workspace> {
    return this.#http.post<Workspace>("/workspaces", { name });
  }
}
