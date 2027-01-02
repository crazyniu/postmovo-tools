import type {
  ContentProfile,
  DestinationOption,
  InboxFilters,
  JobStatus,
  MediaItem,
  PostStatus,
} from "./api.generated.js";
import type { PostMovoClientOptions } from "./client.js";

export interface PostMovoOptions extends PostMovoClientOptions {
  /** Else `POSTMOVO_WORKSPACE_ID`, `POSTMOVO_WORKSPACE`. */
  workspaceId?: string | undefined;
}

/** Choices of one account, by the name of the setting they belong to. */
export type DestinationOptionGroups = Record<string, DestinationOption[]>;

export interface DestinationOptionsQuery {
  region_code?: string | undefined;
  language?: string | undefined;
}

export interface MediaPage {
  media: MediaItem[];
  /** All items of the workspace, not only the ones on this page. */
  total: number;
}

export interface ListPostsQuery {
  workspace_id: string;
  status?: PostStatus | undefined;
  activity_bucket?: "scheduled" | "published" | "failed" | "draft" | undefined;
  content_profile?: ContentProfile | undefined;
  platform?: string | undefined;
  /** Posts that go to any of these channels, 100 at most. */
  account_ids?: readonly string[] | undefined;
  /** Posts with any of these tags, 50 at most. */
  tag_ids?: readonly string[] | undefined;
  /** RFC 3339 time. */
  calendar_from?: string | undefined;
  /** RFC 3339 time. */
  calendar_before?: string | undefined;
  /** 50 when left out. */
  limit?: number | undefined;
  offset?: number | undefined;
}

export interface ListJobsQuery {
  workspace_id?: string | undefined;
  status?: JobStatus | undefined;
  /** 50 when left out, 200 at most. */
  limit?: number | undefined;
  offset?: number | undefined;
}

export interface InboxListQuery extends InboxFilters {
  rendition_id?: string | undefined;
  /** Leaves out comments that were deleted on the network. */
  exclude_deleted?: boolean | undefined;
  /** Also lists what this workspace wrote under its own posts. */
  include_own?: boolean | undefined;
  order?: "newest" | "oldest" | undefined;
  unread_only?: boolean | undefined;
  answered_only?: boolean | undefined;
  /** 50 when left out, 100 at most. */
  limit?: number | undefined;
  offset?: number | undefined;
  /** `next_cursor` of the page before. */
  cursor?: string | undefined;
}

export interface ListLinksQuery {
  /** Matches title, campaign, tag, destination or short address. */
  q?: string | undefined;
  origin?: "standalone" | "post" | undefined;
  /** 50 when left out, 200 at most. */
  limit?: number | undefined;
  offset?: number | undefined;
}

export interface LinkReportQuery {
  link_id?: string | undefined;
  publication_id?: string | undefined;
  days?: number | undefined;
}
