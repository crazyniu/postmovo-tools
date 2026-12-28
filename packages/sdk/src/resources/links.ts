import type { HttpClient } from "../client.js";
import type {
  TrackedLink,
  TrackedLinkInput,
  TrackedLinkLibrary,
  TrackedLinkReport,
  TrackedLinkUpdate,
} from "../types.js";

/** Search and paging for `links.list`. Raise `offset` until it reaches `total`. */
export interface ListLinksQuery {
  origin?: "standalone" | "post";
  q?: string;
  /** From 1 to 200. Default 50. */
  limit?: number;
  offset?: number;
}

/** Scope for `links.report`. Pass a link or a post, not both; neither reads the whole workspace. */
export interface LinkReportQuery {
  link_id?: string;
  publication_id?: string;
  /** Default 30. Breakdowns cover at most 30 days. */
  days?: 7 | 30 | 90 | 365;
}

/**
 * Tracked links, QR codes, and click reports. Creating a link never changes a post.
 */
export class Links {
  constructor(private readonly http: HttpClient) {}

  /** Lists links with their 30-day clicks. */
  async list(workspaceId: string, query: ListLinksQuery = {}): Promise<TrackedLinkLibrary> {
    return (await this.http.get(linksPath(workspaceId), {
      query: { ...query },
    })) as TrackedLinkLibrary;
  }

  /**
   * Creates 1 to 100 links, or none if any is invalid. Destinations are kept exactly as given.
   * @param requestId Stable ID for this exact batch. Repeat it with the same links after a lost response to get the first result.
   * @returns The links in request order.
   */
  async create(
    workspaceId: string,
    requestId: string,
    links: TrackedLinkInput[],
  ): Promise<TrackedLink[]> {
    const body = (await this.http.post(linksPath(workspaceId), {
      request_id: requestId,
      links,
    })) as { links: TrackedLink[] };
    return body.links;
  }

  /**
   * Replaces every editable field, so include the values to keep. A locked link keeps its destinations.
   * @throws PostMovoError with code `conflict` when `revision` is stale.
   */
  async update(
    workspaceId: string,
    linkId: string,
    input: TrackedLinkUpdate,
  ): Promise<TrackedLink> {
    return (await this.http.patch(
      linksPath(workspaceId, `/${encodeURIComponent(linkId)}`),
      input,
    )) as TrackedLink;
  }

  /** Returns a QR code for the short URL as a data URL. */
  async qr(workspaceId: string, linkId: string, format: "png" | "svg" = "png"): Promise<string> {
    const body = (await this.http.get(linksPath(workspaceId, `/${encodeURIComponent(linkId)}/qr`), {
      query: { format },
    })) as { data_url: string };
    return body.data_url;
  }

  /** Reads stored clicks for the workspace, one link, or one post. */
  async report(workspaceId: string, query: LinkReportQuery = {}): Promise<TrackedLinkReport> {
    return (await this.http.get(linksPath(workspaceId, "/report"), {
      query: { ...query },
    })) as TrackedLinkReport;
  }
}

function linksPath(workspaceId: string, suffix = ""): string {
  return `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/links${suffix}`;
}
