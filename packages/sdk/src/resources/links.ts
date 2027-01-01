import type {
  TrackedLink,
  TrackedLinkInput,
  TrackedLinkLibrary,
  TrackedLinkReport,
  TrackedLinkUpdate,
} from "../api.generated.js";
import { type HttpClient, segment } from "../client.js";
import type { LinkReportQuery, ListLinksQuery } from "../types.js";

export class Links {
  readonly #http: HttpClient;

  constructor(http: HttpClient) {
    this.#http = http;
  }

  async list(workspaceId: string, query: ListLinksQuery = {}): Promise<TrackedLinkLibrary> {
    return this.#http.get(linksPath(workspaceId), { query });
  }

  /** Repeating the same `requestId` and links returns the first result. */
  async create(
    workspaceId: string,
    requestId: string,
    links: TrackedLinkInput[],
  ): Promise<TrackedLink[]> {
    const body = { request_id: requestId, links };
    const path = linksPath(workspaceId);
    const options = { repeatable: true };
    return (await this.#http.post<{ links: TrackedLink[] }>(path, body, options)).links;
  }

  /** Replaces every field that can be changed: what is left out is cleared. */
  async update(
    workspaceId: string,
    linkId: string,
    input: TrackedLinkUpdate,
  ): Promise<TrackedLink> {
    return this.#http.patch(linksPath(workspaceId, `/${segment(linkId)}`), input);
  }

  /** The QR code as a `data:` address. */
  async qr(workspaceId: string, linkId: string, format: "png" | "svg" = "png"): Promise<string> {
    const path = linksPath(workspaceId, `/${segment(linkId)}/qr`);
    return (await this.#http.get<{ data_url: string }>(path, { query: { format } })).data_url;
  }

  async report(workspaceId: string, query: LinkReportQuery = {}): Promise<TrackedLinkReport> {
    return this.#http.get(linksPath(workspaceId, "/report"), { query });
  }
}

const linksPath = (workspaceId: string, rest = "") =>
  `/workspaces/${segment(workspaceId)}/links${rest}`;
