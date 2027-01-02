// Written by scripts/generate-sdk-types.mjs from apps/web/openapi.json. Do not edit it.

export type ContentProfile =
  | "short_text"
  | "thread"
  | "link_share"
  | "image_post"
  | "carousel"
  | "short_video"
  | "long_video"
  | "story"
  | (string & Record<never, never>);

export interface CreatePostInput {
  /** Target audience */
  audience?: string | undefined;
  /** Content profile */
  content_profile: ContentProfile;
  /** Starter preset; destination renditions own their formats */
  creation_preset?: "post" | "thread" | "story" | "short_video" | "video" | undefined;
  /** Publication goal */
  goal?: string | undefined;
  /** Deprecated compatibility alias for creation_preset */
  intent?: "post" | "thread" | "story" | "short_video" | "video" | undefined;
  /** Default ordered media */
  media?: PublicationMediaInput[] | null | undefined;
  /** Publication metadata */
  metadata?: Record<string, unknown> | undefined;
  /**
   * Optional random schedule delay in minutes (±N); omit to inherit the Workspace setting when
   * scheduled
   */
  random_delay_minutes?: number | undefined;
  /** Explicit platform/account renditions */
  renditions?: PostVariantInput[] | null | undefined;
  /** Optional schedule time */
  scheduled_at?: string | undefined;
  /** Ordered canonical publication segments */
  segments?: PostSegmentInput[] | null | undefined;
  /** Accounts to create default renditions for */
  social_account_ids?: string[] | null | undefined;
  /** Channel group used to initialize the snapshotted destinations */
  social_set_id?: string | undefined;
  /** Canonical source text */
  source_text: string;
  /** Source URL for link shares */
  source_url?: string | undefined;
  /** Internal publication title */
  title: string;
  /** Workspace ID */
  workspace_id: string;
}

export type CreationSource = "web" | "api" | "sdk" | "mcp" | "cli" | "autopost" | "unknown";

export interface DestinationOption {
  label: string;
  value: string;
}

export interface EngagementAttachment {
  alt_text?: string;
  mime_type?: string;
  name?: string;
  thumbnail?: string;
  type: string;
  url: string;
}

export interface EngagementDetail {
  item: EngagementItem;
  parents: EngagementItem[] | null;
}

export interface EngagementItem {
  account_username?: string;
  archived_at?: string;
  attachments: EngagementAttachment[] | null;
  author_avatar_url: string;
  /**
   * How many comments of this person on this channel came before this one, as far as PostMovo has
   * read. Missing on networks that do not want people followed
   */
  author_earlier?: number;
  author_handle: string;
  author_name: string;
  /** What the Workspace wrote down about this person. Only its members see it */
  author_note?: string;
  author_remote_id: string;
  body: string;
  /** The action comment writes a new comment on this item's post */
  can_comment_on_post?: boolean;
  can_delete: boolean;
  can_delete_reply?: boolean;
  can_hide: boolean;
  can_like: boolean;
  can_note_author?: boolean;
  can_reply: boolean;
  /** The comment can be read in another language with POST /engagement/{item_id}/translation */
  can_translate?: boolean;
  /** The comment is hidden and the network can show it again */
  can_unhide?: boolean;
  can_unlike: boolean;
  conversation_remote_id: string;
  created_at: string;
  deleted_at?: string;
  edited_at?: string;
  follow_up_at?: string;
  hidden: boolean;
  id: string;
  is_ours: boolean;
  kind?: string;
  last_seen_at: string;
  /** Likes of this comment, where the network counts them */
  like_count?: number;
  liked: boolean;
  parent_remote_id: string;
  platform: string;
  /**
   * Answer that an AI app, the API or an automation wrote for this YouTube comment. It goes out
   * when a person sends it in PostMovo.
   */
  prepared_reply?: string;
  /** Name of the app that wrote prepared_reply, if it has one */
  prepared_reply_by?: string;
  /** When an automation sent the author a private message about this comment */
  private_message_at?: string;
  provider_post_url?: string;
  publication_excerpt?: string;
  publication_id?: string;
  publication_title?: string;
  read_at?: string;
  remote_created_at?: string;
  remote_id: string;
  rendition_id?: string;
  replied_at?: string;
  /** Text of the Workspace's own answer to this comment */
  reply_body?: string;
  reply_job_id?: string;
  reply_operation_state?: string;
  social_account_id: string;
  subject?: EngagementSubject;
  updated_at: string;
  workspace_id: string;
}

export interface EngagementPage {
  items: EngagementItem[] | null;
  next_cursor?: string;
  sync_states: EngagementSyncState[] | null;
  total: number;
}

export interface EngagementSubject {
  kind: string;
  parent?: PostReference;
  remote_id: string;
  review?: ReviewContext;
  root?: PostReference;
  url?: string;
  visibility?: string;
}

export interface EngagementSyncState {
  error_code: string;
  error_message: string;
  feed?: string;
  id: string;
  last_success_at?: string;
  next_sync_at?: string;
  platform: string;
  rendition_id: string;
  social_account_id: string;
  status: string;
}

export interface InboxActionInput {
  /**
   * comment writes a new comment on the post this item belongs to; unhide shows a hidden comment
   * again
   */
  action: "reply" | "comment" | "delete_reply" | "hide" | "unhide" | "delete" | "like" | "unlike";
  client_operation_id?: string | undefined;
  message?: string | undefined;
  workspace_id: string;
}

export interface InboxActionResult {
  /**
   * True for a YouTube reply that goes out only once a person sends it in PostMovo. There is no job
   * then.
   */
  awaiting_approval?: boolean;
  job_id: string;
}

export interface InboxFilters {
  account_id?: string | undefined;
  /** Limit to these channels, as in list-engagement */
  account_ids?: string[] | null | undefined;
  archived?: boolean | undefined;
  /** Limit to items flagged for follow-up, as in list-engagement */
  follow_up_only?: boolean | undefined;
  kind?: "comment" | "mention" | "review" | undefined;
  platform?: string | undefined;
  publication_id?: string | undefined;
  /** Limit to items whose text or author matches, as in list-engagement */
  search?: string | undefined;
  workspace_id: string;
}

export interface InboxReadResult {
  /** Items this request marked read; send them to set-engagement-state to bring them back */
  ids: string[] | null;
  /**
   * Number of matching unread items marked read across all pages. Read state is shared by the
   * Workspace.
   */
  updated_count: number;
}

export interface InboxStateInput {
  archived?: boolean | undefined;
  /** Throw away prepared_reply of these comments */
  discard_reply?: boolean | undefined;
  /** Flag or clear follow-up for the Workspace, independently of read and archive state */
  follow_up?: boolean | undefined;
  ids: string[] | null;
  read?: boolean | undefined;
  workspace_id: string;
}

export interface Job {
  /** Number of attempts */
  attempts: number;
  /** Creation time */
  created_at: string;
  /** Job ID */
  id: string;
  /** Last error message */
  last_error?: string;
  /** When job was locked */
  locked_at?: string;
  /** Maximum attempts */
  max_attempts: number;
  /** Job payload */
  payload?: string;
  /** Publication associated with this job, when available */
  publication_id?: string;
  /** Scheduled run time */
  run_at: string;
  /** Job status */
  status: JobStatus;
  /** Job type */
  type: string;
}

export type JobStatus =
  | "pending"
  | "processing"
  | "completed"
  | "failed"
  | (string & Record<never, never>);

export interface LinkBreakdown {
  clicks: number;
  dimension: string;
  label: string;
}

export interface LinkDay {
  clicks: number;
  day: string;
}

export interface LinkNetworkResult {
  account_id: string;
  clicks?: number;
  impressions?: number;
  likes?: number;
  platform: string;
}

export interface LinkPlacement {
  account_id: string;
  clicks: number;
  link_id: string;
  platform: string;
  publication_id: string;
  published_at: string;
  shared: boolean;
  title: string;
}

export interface LinkVersion {
  changed_at: string;
  destination: string;
  expires_at?: string;
  next_destination?: string;
  revision: number;
  status: string;
  switch_at?: string;
  targets?: TrackedLinkTarget[] | null;
}

export type MediaAssetKind = "library" | "brand_asset";

export interface MediaItem {
  /** Alt text */
  alt_text: string;
  /** Media analysis error */
  analysis_error?: string;
  /** Media analysis status */
  analysis_status: string;
  /** Whether this is a PNG or WebP that moves. It can only be posted as it is */
  animated?: boolean;
  /** Role in the media library */
  asset_kind: string;
  /** Detected number of audio channels */
  audio_channels: number;
  /** Detected audio codec */
  audio_codec?: string;
  /** Detected bitrate of the whole file in bits per second */
  bit_rate: number;
  /** Whether no publication needs the media any more */
  can_delete: boolean;
  /** Detected video color space */
  color_space?: string;
  /** Detected media container */
  container_format?: string;
  /** Creation time */
  created_at: string;
  /** Duration of a video or sound in milliseconds */
  duration_ms: number;
  /** Video frame rate */
  frame_rate: number;
  /** Height in pixels */
  height: number;
  /** Media ID */
  id: string;
  /** Whether the media is a favorite */
  is_favorite: boolean;
  /** When the media was last used */
  last_used_at?: string;
  /** MIME type */
  mime_type: string;
  /** File name */
  original_filename: string;
  /** Media this one was made from */
  parent_media_id?: string;
  /** Detected video pixel format */
  pixel_format?: string;
  /** Poster thumbnail URL */
  poster_thumbnail_url?: string;
  /** Server processing progress from 0 to 100 */
  processing_progress: number;
  /** Processing status */
  processing_status: string;
  /** When the public URL was last tried */
  public_url_checked_at?: string;
  /** Why networks cannot fetch the public URL */
  public_url_error?: string;
  /** HTTP status the public URL answered with */
  public_url_status: number;
  /** When media in Trash may be deleted for good */
  purge_after?: string;
  /** Kept in the library, or cleared away after its post */
  retention_class: "library" | "temporary";
  /** Degrees a player turns the video */
  rotation: number;
  /** File size in bytes */
  size: number;
  /** Where the media came from */
  source: string;
  /** IDs of the media's tags */
  tags: string[] | null;
  /** URL of a small preview */
  thumbnail_url: string;
  /** Why the media is in Trash */
  trash_reason?: "manual" | "published" | "expired";
  /** When the media was moved to Trash */
  trashed_at?: string;
  /** URL to access the media */
  url: string;
  /** Number of publications that use this media */
  usage_count: number;
  /** Detected video codec */
  video_codec?: string;
  /** Detected video codec profile */
  video_profile?: string;
  /** Width in pixels */
  width: number;
  /** Workspace ID */
  workspace_id: string;
}

export type MediaSource = "upload" | "camera" | "media_copy";

export interface MediaSummary {
  alt_text?: string;
  analysis_error?: string;
  analysis_status: string;
  animated?: boolean;
  aspect_ratio: string;
  display_order?: number;
  dominant_type: string;
  duration_ms: number;
  frame_rate: number;
  height: number;
  id: string;
  mime_type: string;
  original_filename: string;
  poster_thumbnail_url?: string;
  public_url_checked_at?: string;
  public_url_error?: string;
  public_url_ready: boolean;
  public_url_status: number;
  role?: string;
  settings?: Record<string, unknown>;
  size: number;
  thumbnail_timestamp_ms?: number;
  url: string;
  width: number;
}

export interface MediaUploadRequest {
  /** The client can send a file in parts when the answer asks for it with upload.mode multipart */
  accept_multipart?: boolean | undefined;
  /** Alt text for accessibility */
  alt_text?: string | undefined;
  /** Role in the media library */
  asset_kind?: "library" | "brand_asset" | undefined;
  /** SHA-256 of the file. When the workspace has the same file already, nothing needs to be sent */
  client_sha256?: string | undefined;
  /** File name with its extension */
  filename: string;
  /** MIME type the file is said to have */
  mime_type?: string | undefined;
  /** Media this file was made from */
  parent_media_id?: string | undefined;
  /** Keep the file in the library, or clear it away after its post */
  retention_class?: "library" | "temporary" | undefined;
  /** Exact file size in bytes */
  size: number;
  /** Where the file comes from */
  source?: "upload" | "camera" | "media_copy" | undefined;
  /** Tag to put on the file */
  tag_id?: string | undefined;
  /** Workspace ID */
  workspace_id: string;
}

export interface MediaUploadResult {
  /** Stored alt text */
  alt_text: string;
  /** Media analysis error */
  analysis_error?: string;
  /** Media analysis status */
  analysis_status?: string;
  /** Whether this is a PNG or WebP that moves. It can only be posted as it is */
  animated?: boolean;
  /** Role in the media library */
  asset_kind?: string;
  /** Whether the workspace had this file already */
  deduped: boolean;
  /** Known image height in pixels */
  height?: number;
  /** Media ID */
  id: string;
  /** MIME type */
  mime_type: string;
  /** Stored file name */
  original_filename: string;
  /** Media this file was made from */
  parent_media_id?: string;
  /** Poster thumbnail URL */
  poster_thumbnail_url?: string;
  /** Server processing progress from 0 to 100 */
  processing_progress?: number;
  /** Media processing status */
  processing_status?: string;
  /** Kept in the library, or cleared away after its post */
  retention_class?: "library" | "temporary";
  /** File size in bytes */
  size: number;
  /** Where the file came from */
  source?: string;
  /** URL to access the media */
  url: string;
  /** Known image width in pixels */
  width?: number;
}

export interface MediaUsage {
  /** Number of publications that use the media */
  count: number;
  /** Publications that use the media */
  usage: MediaUsageItem[] | null;
}

interface MediaUsageItem {
  /** Beginning of the publication's text */
  content?: string;
  /** ID of what uses the media */
  id: string;
  /** What uses the media: publication */
  kind: string;
  /** Name to show for it */
  label: string;
  /** Publication ID */
  publication_id?: string;
  /** When the publication is planned for */
  scheduled_at?: string;
  /** Publication status */
  status?: string;
}

export interface MentionCandidate {
  /** Provider account address or company vanity name */
  detail: string;
  /** Exact visible text inserted into the post */
  label: string;
  target: MentionTarget;
}

export interface MentionLookup {
  candidates: MentionCandidate[] | null;
  mode: "accounts" | "exact_company";
}

interface MentionProfile {
  authority?: string | undefined;
  provider: string;
  /** Validated native identity, or omitted for an ordinary text replacement */
  target?: NativeMentionTarget | undefined;
  text: string;
}

export interface MentionSpan {
  /** Exclusive UTF-8 byte offset */
  end: number;
  /** Inclusive UTF-8 byte offset in the exact authored text */
  start: number;
  target: MentionTarget;
  /** Exact visible text covered by the range */
  text: string;
}

export interface MentionTarget {
  /**
   * Connected instance origin for Mastodon or guild ID for Discord broadcast selections; empty for
   * global identity namespaces
   */
  authority?: string | undefined;
  /** Native account address returned by the provider lookup */
  handle?: string | undefined;
  id: string;
  /** Discord uses person, role, or everyone (ID everyone or here) */
  kind: "person" | "page" | "profile" | "role" | "everyone";
  /** Immutable per-network snapshot for a reusable Workspace mention */
  profiles?: MentionProfile[] | null | undefined;
  provider: "bluesky" | "mastodon" | "linkedin" | "discord" | "workspace";
}

export interface Mentions {
  /**
   * Ordered, nonoverlapping native mention selections; an empty list explicitly contains no
   * selected mentions
   */
  spans: MentionSpan[];
  version: 1;
}

interface NativeMentionTarget {
  authority?: string | undefined;
  handle?: string | undefined;
  id: string;
  kind: "person" | "page";
  provider: "bluesky" | "mastodon" | "linkedin";
}

export interface NetworkDeletion {
  /** When the post was deleted, the delete last changed, or PostMovo noticed it was gone */
  at?: string;
  /** Failure code; reconnect_required when reconnecting fixes it */
  error_code?: string;
  /** Failure message for people */
  error_message?: string;
  /** The connection must be reconnected to grant the delete permission */
  reconnect_required: boolean;
  /**
   * deleting or deleted through PostMovo, failed with the error below, or gone: no longer on the
   * network without PostMovo deleting it
   */
  state?: "deleting" | "deleted" | "failed" | "gone";
  /** PostMovo can delete posts on this network and connection */
  supported: boolean;
  /** Why the post can't be deleted from PostMovo, when it can't */
  unsupported_reason?: string;
}

interface NetworkTextEditResponse {
  /** PostMovo can change the text of the post on this network */
  text: boolean;
  /** PostMovo can change its title as well */
  title: boolean;
}

export interface Post {
  actual_run_at?: string;
  audience?: string;
  content_profile: ContentProfile;
  created_at: string;
  created_by: string;
  creation_preset: string;
  /** Low-cardinality channel that created the Publication */
  creation_source: "web" | "api" | "sdk" | "mcp" | "cli" | "autopost" | "unknown";
  failure_dismissed_at?: string;
  goal?: string;
  id: string;
  intent: string;
  media: MediaSummary[] | null;
  metadata: Record<string, unknown>;
  random_delay_inherited: boolean;
  random_delay_minutes: number;
  renditions: PostVariant[] | null;
  review_epoch?: number;
  review_id?: string;
  review_state?: "pending" | "approved" | "changes_requested" | "needs_review";
  revision: number;
  scheduled_at?: string;
  segments: PostSegment[] | null;
  social_set_id?: string;
  source_text: string;
  source_url?: string;
  status: PostStatus;
  title: string;
  updated_at: string;
  workspace_id: string;
}

export interface PostAction {
  activation_publication_id?: string;
  job_id?: string;
  message: string;
  publication_id?: string;
  /** Exact destination outcomes after this action */
  renditions?: RenditionActionOutcome[] | null;
  revision?: number;
  workspace_activated?: boolean;
}

export interface PostEvent {
  actor: PublicationLifecycleActor;
  changed_domains?: string[] | null;
  created_at: string;
  delivery?: ProviderDelivery;
  destination?: PublicationLifecycleDestination;
  destination_count?: number;
  error?: PublicationLifecycleError;
  id: string;
  platform?: string;
  publication_id: string;
  rendition_id?: string;
  revision?: number;
  scheduled_at?: string;
  status: string;
  summary: string;
  superseded: boolean;
  type: string;
  workspace_id: string;
}

export interface PostReference {
  cid: string;
  uri: string;
}

export interface PostSegment {
  body: string;
  description: string;
  id: string;
  media: MediaSummary[] | null;
  position: number;
  settings: PostSegmentSettings;
  title: string;
  url?: string;
}

export interface PostSegmentInput {
  /** Canonical segment body */
  body?: string | undefined;
  /** Canonical segment description */
  description?: string | undefined;
  /** Client segment reference on create, or an existing server segment ID on update */
  id?: string | undefined;
  /** Ordered canonical segment media */
  media?: PublicationMediaInput[] | null | undefined;
  /** Canonical segment settings */
  settings?: PostSegmentSettings | undefined;
  /** Canonical segment title */
  title?: string | undefined;
  /** Canonical segment URL */
  url?: string | undefined;
}

export interface PostSegmentSettings {
  mentions?: Mentions | undefined;
}

export type PostStatus =
  | "draft"
  | "ready"
  | "scheduled"
  | "publishing"
  | "published"
  | "failed"
  | (string & Record<never, never>);

export interface PostValidation {
  issues: ValidationIssue[] | null;
  valid: boolean;
}

export interface PostVariant {
  /** Bounded destination account identity resolved from stored account state; no provider I/O */
  account?: RenditionAccountIdentity;
  /**
   * True for a YouTube video that an AI app, the API or an automation planned and no person has
   * approved in PostMovo yet. It stays scheduled and goes out once approved: at its time, or right
   * away if that has passed.
   */
  awaiting_approval?: boolean;
  body: string;
  delivery?: ProviderDelivery;
  /**
   * Who posts this destination: PostMovo, or the person after a reminder. A reminder destination
   * stays scheduled until the person says it is out.
   */
  delivery_mode: "automatic" | "reminder";
  description: string;
  error_action?: string;
  error_code?: string;
  error_http_status?: number;
  error_kind?: string;
  error_message?: string;
  error_retry_at?: string;
  error_retryable: boolean;
  external_id?: string;
  external_url?: string;
  format_locked: boolean;
  id: string;
  media: MediaSummary[] | null;
  /** Compact lists only: the media equals the publication's and is left out here */
  media_from_post?: boolean;
  /**
   * Published destinations only: whether PostMovo can delete the post from its network, and any
   * deletion
   */
  network_deletion?: NetworkDeletion;
  output_profile: string;
  platform: string;
  profile: string;
  publication_id: string;
  /** When this destination went out */
  published_at?: string;
  /** Later reminder the person asked for, if any */
  remind_at?: string;
  schedule_override?: string;
  segments: PostVariantSegment[] | null;
  settings: Record<string, unknown>;
  social_account_id: string;
  status: PostVariantStatus;
  target_key: string;
  /**
   * Published destinations only: what PostMovo can change on the post on its network; left out
   * where nothing can be
   */
  text_edit?: NetworkTextEditResponse;
  title: string;
}

export interface PostVariantInput {
  /** Platform-specific body */
  body?: string | undefined;
  /**
   * Who posts this destination: automatic lets PostMovo publish it, reminder reminds the person to
   * post it themselves. Omitted keeps the stored choice, or automatic for a new destination.
   */
  delivery_mode?: "automatic" | "reminder" | undefined;
  /** Platform-specific description */
  description?: string | undefined;
  /**
   * Preserve the selected format when source content changes. Defaults to true when output_profile
   * is provided. Pass false to keep future format selection automatic.
   */
  format_locked?: boolean | undefined;
  /** Legacy client reference; replacement IDs are server-generated */
  id?: string | undefined;
  /** Rendition-specific ordered media */
  media?: PublicationMediaInput[] | null | undefined;
  /** Resolved provider-qualified output profile */
  output_profile?: string | undefined;
  /** Content profile override */
  profile?: string | undefined;
  /** Optional destination-specific schedule */
  schedule_override?: string | undefined;
  /** Ordered destination segments */
  segments?: PostVariantSegmentInput[] | null | undefined;
  /** Provider-specific settings */
  settings?: Record<string, unknown> | undefined;
  /** Social account ID */
  social_account_id: string;
  /** Provider subdestination key; defaults to the account destination */
  target_key?: string | undefined;
  /** Platform-specific title */
  title?: string | undefined;
}

export interface PostVariantSegment {
  body: string;
  body_override?: string;
  description: string;
  description_override?: string;
  error_action?: string;
  error_code?: string;
  error_http_status?: number;
  error_kind?: string;
  error_message?: string;
  error_retry_at?: string;
  error_retryable: boolean;
  external_id?: string;
  external_url?: string;
  id: string;
  media: MediaSummary[] | null;
  /** Compact lists only: the media equals that of the publication segment and is left out here */
  media_from_post?: boolean;
  media_inherited: boolean;
  /**
   * Ordered delivery media, including generated text cards. Use media for editing source
   * attachments.
   */
  output_media?: MediaSummary[] | null;
  position: number;
  publication_segment_id: string;
  settings: PostSegmentSettings;
  source_overrides?: PostVariantSourceOverride[] | null;
  status: string;
  title: string;
  title_override?: string;
  url?: string;
  url_override?: string;
}

export interface PostVariantSegmentInput {
  /** Destination segment body override */
  body?: string | undefined;
  /** Explicit destination body; omit or null to inherit */
  body_override?: string | undefined;
  /** Destination segment description override */
  description?: string | undefined;
  /** Explicit destination description; omit or null to inherit */
  description_override?: string | undefined;
  /** Legacy client reference; replacement IDs are server-generated */
  id?: string | undefined;
  /** Destination segment ordered media */
  media?: PublicationMediaInput[] | null | undefined;
  /** Whether destination media follows the canonical segment */
  media_inherited?: boolean | undefined;
  /** Server canonical segment ID, or its matching client segment reference in the same request */
  publication_segment_id?: string | undefined;
  /** Segment-scoped destination settings */
  settings?: PostSegmentSettings | undefined;
  /** Authored canonical-source overrides for a single joined destination output */
  source_overrides?: PostVariantSourceOverride[] | null | undefined;
  /** Destination segment title override */
  title?: string | undefined;
  /** Explicit destination title; omit or null to inherit */
  title_override?: string | undefined;
  /** Destination segment URL override */
  url?: string | undefined;
  /** Explicit destination URL; omit or null to inherit */
  url_override?: string | undefined;
}

export interface PostVariantSourceOverride {
  /** Explicit source body; omit or null to inherit */
  body_override?: string | undefined;
  /** Independent source media, including an explicit empty list */
  media?: PublicationMediaInput[] | null | undefined;
  /** Whether this source contributes its canonical media */
  media_inherited: boolean;
  /** Mention selections paired with this explicit source body; omit to inherit */
  mentions?: Mentions | undefined;
  /** Canonical source segment ID, or matching client reference in the same request */
  publication_segment_id: string;
}

export type PostVariantStatus =
  | "draft"
  | "ready"
  | "scheduled"
  | "publishing"
  | "published"
  | "failed"
  | (string & Record<never, never>);

export interface PrepareMediaImageInput {
  /** Connected channel in the workspace of the image */
  account_id: string;
  /** Alt text of the copy; the original's when left out */
  alt_text?: string | undefined;
  /** Format of the post, as resolve-publishing-capabilities names it */
  output_profile: string;
  /** Settings of the post that change what the channel takes */
  settings?: Record<string, unknown> | undefined;
}

export interface PreparedMediaImage {
  media: MediaUploadResult;
  /** The copy is ready to use. A post has to name its media ID */
  status: "ready";
}

export interface ProviderCredentialField {
  /** Name of the value in the connect request */
  key: string;
  /** How the form treats the value; password values are never shown */
  kind: "text" | "url" | "password";
}

export interface ProviderDelivery {
  current_attempt_created_at: string;
  current_attempt_id: string;
  current_attempt_number: number;
  /** Safe normalized provider failure code */
  error_code?: string;
  error_http_status?: number;
  /** Safe normalized provider failure class */
  error_kind?: string;
  external_id?: string;
  external_url?: string;
  last_reconciled_at?: string;
  media_failure?: ProviderMediaFailure;
  next_reconciliation_at?: string;
  recovery_action: "none" | "retry" | "reconcile" | "manual_resolution";
  state: string;
  target_key: string;
  terminal_reason?: string;
}

export interface ProviderInfo {
  /** Primary connection method retained for compatibility */
  auth_mode: string;
  /** High-level PostMovo capabilities available or planned for this provider */
  capabilities?: string[] | null;
  /** Whether this provider can currently be connected */
  configured: boolean;
  /** Connection methods configured and ready on this instance */
  configured_connection_modes?: string[] | null;
  /** Supported distinct connection methods: oauth, app_password, oauth_oob, webhook, or bot */
  connection_modes?: string[] | null;
  /** Mode-specific readiness for providers with distinct connection methods */
  connection_readiness?: Record<string, ProviderReadinessDecision>;
  /** Values to ask for when auth_mode is credentials */
  credential_fields?: ProviderCredentialField[] | null;
  /** Short connection or launch note for this provider */
  description?: string;
  /** Human-readable provider name */
  display_name: string;
  /** Federated server URL, when applicable */
  instance_url?: string;
  /** Provider app or server display name */
  name?: string;
  /** Provider key */
  platform: string;
  readiness: ProviderReadinessDecision;
  /** Provider launch status: available, needs_configuration, or planned */
  status?: string;
}

interface ProviderMediaFailure {
  /** One-based carousel position, when known */
  item?: number;
  /** Failed media operation */
  operation: string;
  /** Provider support reference */
  trace_id?: string;
}

export interface ProviderReadiness {
  accounts?: ProviderReadinessAccount[] | null;
  advertisable: boolean;
  blocking_issues?: string[] | null;
  configured_app_state: string;
  connectable: boolean;
  connected_accounts: number;
  facts: ProviderReadinessFacts;
  profiles?: ProviderReadinessProfile[] | null;
  provider: string;
  state: string;
}

export interface ProviderReadinessAccount {
  analytics?: ProviderReadinessDecision;
  social_account_id: string;
}

export interface ProviderReadinessBlocker {
  code: string;
  detail?: string;
}

export interface ProviderReadinessDecision {
  advertisable: boolean;
  analytics_ready: boolean;
  blockers?: ProviderReadinessBlocker[] | null;
  connectable: boolean;
  discoverable: boolean;
  executable: boolean;
  facts: ProviderReadinessFacts;
  observable: boolean;
  publishable: boolean;
  state: string;
}

export interface ProviderReadinessFacts {
  approval: string;
  authorization: string;
  configuration: string;
  control: string;
  live_certification: string;
  local_test: string;
  policy: string;
}

export interface ProviderReadinessProfile {
  immediate: ProviderReadinessDecision;
  output_profile: string;
  scheduled: ProviderReadinessDecision;
  social_account_id: string;
}

interface PublicationLifecycleActor {
  kind: "user" | "automation" | "system";
  name?: string;
  origin?: string;
}

interface PublicationLifecycleDestination {
  /** Stored account avatar URL, empty when the account has no photo */
  avatar_url?: string;
  label: string;
  platform: string;
  rendition_id: string;
  social_account_id: string;
  status: string;
  target_key: string;
}

interface PublicationLifecycleError {
  action?: string;
  code?: string;
  http_status?: number;
  kind?: string;
  media_failure?: ProviderMediaFailure;
  message?: string;
  retryable: boolean;
}

interface PublicationMediaInput {
  /** Alt text override */
  alt_text?: string | undefined;
  /** Media attachment ID */
  media_id: string;
  /** Media role: attachment, cover, thumbnail */
  role?: string | undefined;
  /** Media-item settings */
  settings?: Record<string, unknown> | undefined;
  /** Video thumbnail timestamp */
  thumbnail_timestamp_ms?: number | undefined;
}

export interface RefreshCapabilityOutcome {
  error_code?: string;
  /** Durable collection jobs to observe before presenting upstream refresh completion */
  job_ids?: string[] | null;
  queued: number;
  status: "queued" | "failed" | "unavailable";
}

interface RenditionAccountIdentity {
  /** Stored account avatar URL, empty when the account has no photo */
  avatar_url?: string;
  /** Account alias, @username, slug, or platform fallback */
  display_name: string;
  /** Destination platform */
  platform: string;
  /** Provider username without the leading @, empty when the account has none */
  username?: string;
}

interface RenditionActionOutcome {
  /** True for a YouTube video that goes out only once a person approved it in PostMovo */
  awaiting_approval?: boolean;
  delivery?: ProviderDelivery;
  id: string;
  platform: string;
  social_account_id: string;
  status: string;
  target_key: string;
}

export interface ResolveSettingsInput {
  /** Selected provider-qualified format */
  default_output_profile: string;
  /** BCP 47 locale for option labels */
  locale?: string | undefined;
  /** ISO 3166-1 alpha-2 region */
  region?: string | undefined;
  /** Current destination and post preset values for account-specific options */
  settings?: Record<string, unknown> | undefined;
  /** Connected social account ID */
  social_account_id: string;
}

export interface ResolvedSettings {
  account_id: string;
  output_profile: string;
  settings: SettingDefinition[] | null;
}

export interface ReviewContext {
  anonymous: boolean;
  owner_reply?: ReviewReply;
  stars?: number;
}

export interface ReviewReply {
  policy_violation?: string;
  state: string;
  text: string;
  updated_at?: string;
}

interface SettingCondition {
  key: string;
  operator: "equals" | "not_equals" | "present" | "absent" | "in";
  value?: unknown;
}

interface SettingConstraint {
  accept?: string[] | null;
  /** Value must be an RFC 3339 timestamp with a timezone */
  date_time?: boolean;
  local_date_time?: boolean;
  max_items?: number;
  max_length?: number;
  maximum?: number;
  min_items?: number;
  min_length?: number;
  minimum?: number;
  pattern?: string;
  unique_items?: boolean;
}

interface SettingDefinition {
  access_requirements?: string[] | null;
  capability?: string;
  conflicts?: SettingCondition[] | null;
  constraints?: SettingConstraint;
  control: string;
  default?: unknown;
  dependencies?: SettingCondition[] | null;
  /** Why the setting is disabled while a disabled_when condition matches */
  disabled_reason?: string;
  /** This setting cannot be turned on while any of these conditions match */
  disabled_when?: SettingCondition[] | null;
  group: "content" | "conversation" | "distribution" | "disclosure" | "media_accessibility";
  help?: string;
  intents?: string[] | null;
  key: string;
  label: string;
  /**
   * Why only the first segment of a thread can have this setting. Missing when every segment can
   */
  later_segments_reason?: string;
  /** Kept for API compatibility; apps show it only while a saved value differs from its default */
  legacy?: boolean;
  media_shapes?: string[] | null;
  message_key: string;
  /** Choices that cannot be selected while their conditions match */
  option_rules?: SettingOptionRule[] | null;
  options?: string[] | null;
  options_source?: string;
  output_profiles?: string[] | null;
  /** Boolean setting this option is nested under. The parent counts as on while any child is on */
  parent?: string;
  /** Choose this setting on each post, never in reusable channel group defaults */
  post_only?: boolean;
  required: boolean;
  required_policy?: "never" | "always" | "when_available";
  /** While this boolean setting is on, at least one of these boolean settings must be on */
  requires_any_of?: string[] | null;
  /** Shown while requires_any_of is not satisfied */
  requires_any_of_message?: string;
  scope: "destination" | "segment" | "media_item";
  type: string;
  unavailable_reason?: string;
}

interface SettingOptionRule {
  disabled_when: SettingCondition[] | null;
  reason: string;
  value: string;
}

export interface SocialAccount {
  /** Account avatar URL */
  account_avatar_url: string;
  /** Platform-specific account ID */
  account_id: string;
  /** Normalized identity kind, such as person, organization, creator, or business */
  account_kind?: string;
  /** Account username */
  account_username: string;
  /** Internal account label. Does not change the provider identity. */
  alias?: string;
  /** When account-specific publishing limits were last verified */
  capability_checked_at?: string;
  /** When the account was first connected */
  connected_at?: string;
  /** The name the network shows for the account, as opposed to its username */
  display_name?: string;
  /**
   * Detected Fediverse server software (mastodon, pixelfed, peertube, lemmy, piefed, or a
   * compatible implementation)
   */
  fediverse_software?: string;
  /** Number of active destinations using this provider authorization */
  grant_destination_count: number;
  /** Account ID */
  id: string;
  /** Instance URL (Mastodon/Bluesky) */
  instance_url: string;
  /** Whether the account is active */
  is_active: boolean;
  /** Account-specific publishing limit profile */
  limit_profile?: "standard" | "x-premium";
  /** Whether the active account's sign-in stopped working and it must be reconnected to publish */
  needs_reconnect?: boolean;
  /** Platform name */
  platform: string;
  /** Whether revoking this authorization disconnects other destinations */
  shared_grant: boolean;
  /** User-editable account slug for CLI selectors */
  slug: string;
  /** Whether this account supports thread replies in current server config */
  thread_replies_supported: boolean;
}

export interface SocialSet {
  accounts: SocialSetAccountResponse[] | null;
  created_at: string;
  id: string;
  is_default: boolean;
  name: string;
  updated_at: string;
  workspace_id: string;
}

interface SocialSetAccountResponse {
  account_avatar_url?: string;
  account_username?: string;
  default_output_profile?: string;
  default_segment_settings?: Record<string, unknown>;
  default_settings?: Record<string, unknown>;
  display_name?: string;
  display_order: number;
  platform: string;
  social_account_id: string;
}

export interface TrackedLink {
  campaign: string;
  /** Stored clicks in the last 30 days */
  clicks: number;
  created_at: string;
  destination: string;
  domain: string;
  expires_at?: string;
  id: string;
  /** A reviewed or published post uses this link, so its destinations are frozen */
  locked: boolean;
  next_destination?: string;
  /** Created in the link library, API or an import (standalone) or in the post composer (post) */
  origin: "standalone" | "post";
  /** Published posts that carry the link */
  posts: number;
  revision: number;
  short_url: string;
  slug: string;
  status: "active" | "paused" | "archived";
  switch_at?: string;
  tags: string[];
  targets?: TrackedLinkTarget[];
  title: string;
}

export interface TrackedLinkInput {
  campaign?: string | undefined;
  /** Public HTTP or HTTPS URL, kept exactly as given */
  destination: string;
  /**
   * The hostname of short links, default_domain in the list. Fixed after creation; may be omitted
   */
  domain?: string | undefined;
  /** RFC 3339 time after which the link stops redirecting */
  expires_at?: string | undefined;
  /** Destination used from switch_at */
  next_destination?: string | undefined;
  /**
   * Where the link is created. Defaults to standalone. Fixed after creation; omit it when updating
   */
  origin?: "standalone" | "post" | undefined;
  /**
   * The link's own path. Generated when the link is created and fixed after that; may be omitted
   */
  slug?: string | undefined;
  /** RFC 3339 time when next_destination takes over */
  switch_at?: string | undefined;
  tags?: string[] | undefined;
  /** Two or more weighted destinations. Omit for a single destination */
  targets?: TrackedLinkTarget[] | undefined;
  title?: string | undefined;
}

export interface TrackedLinkLibrary {
  /** Hostname of short links. Empty when this installation has none */
  default_domain: string;
  links: TrackedLink[];
  /** Links matching the search */
  total: number;
}

export interface TrackedLinkReport {
  breakdowns: LinkBreakdown[];
  clicks: number;
  daily: LinkDay[];
  days: number;
  has_attributable_links?: boolean;
  links: TrackedLink[];
  network: LinkNetworkResult[];
  partial: boolean;
  placements: LinkPlacement[];
  updated_at: string;
  versions?: LinkVersion[];
}

export interface TrackedLinkTarget {
  /** Public HTTP or HTTPS destination */
  url: string;
  /** Relative share of clicks, 1 to 100 */
  weight: number;
}

export interface TrackedLinkUpdate {
  campaign?: string | undefined;
  /** Public HTTP or HTTPS URL, kept exactly as given */
  destination: string;
  /**
   * The hostname of short links, default_domain in the list. Fixed after creation; may be omitted
   */
  domain?: string | undefined;
  /** RFC 3339 time after which the link stops redirecting */
  expires_at?: string | undefined;
  /** Destination used from switch_at */
  next_destination?: string | undefined;
  /**
   * Where the link is created. Defaults to standalone. Fixed after creation; omit it when updating
   */
  origin?: "standalone" | "post" | undefined;
  /** Revision the edit was based on */
  revision: number;
  /**
   * The link's own path. Generated when the link is created and fixed after that; may be omitted
   */
  slug?: string | undefined;
  status: "active" | "paused" | "archived";
  /** RFC 3339 time when next_destination takes over */
  switch_at?: string | undefined;
  tags?: string[] | undefined;
  /** Two or more weighted destinations. Omit for a single destination */
  targets?: TrackedLinkTarget[] | undefined;
  title?: string | undefined;
}

export interface UpdatePostInput {
  /** Target audience */
  audience?: string | undefined;
  /** Clear the saved schedule and cancel its pending publication job */
  clear_schedule?: boolean | undefined;
  /** Content profile */
  content_profile?: ContentProfile | undefined;
  /** Starter preset; destination renditions own their formats */
  creation_preset?: "post" | "thread" | "story" | "short_video" | "video" | undefined;
  /** Revision loaded by the editor */
  expected_revision: number;
  /**
   * Status loaded by the editor. Scheduling keeps the revision, so this refuses a change that was
   * meant for a draft
   */
  expected_status?: "draft" | "scheduled" | undefined;
  /** Publication goal */
  goal?: string | undefined;
  /** Use the Workspace random-delay setting the next time this Publication is scheduled */
  inherit_random_delay?: boolean | undefined;
  /** Deprecated compatibility alias for creation_preset */
  intent?: "post" | "thread" | "story" | "short_video" | "video" | undefined;
  /** Publication metadata */
  metadata?: Record<string, unknown> | undefined;
  /** Replace the random schedule delay in minutes (±N) */
  random_delay_minutes?: number | undefined;
  /** Replacement destination renditions saved in the same transaction */
  renditions?: PostVariantInput[] | null | undefined;
  /**
   * New time. Without renditions it is the time of every channel that is not out yet; with them
   * each keeps the time sent for it
   */
  scheduled_at?: string | undefined;
  /** Replacement ordered canonical segments */
  segments?: PostSegmentInput[] | null | undefined;
  /** Channel group provenance; does not replace snapshotted destinations */
  social_set_id?: string | undefined;
  /** Canonical source text */
  source_text?: string | undefined;
  /** Source URL */
  source_url?: string | undefined;
  /** Internal publication title */
  title?: string | undefined;
}

export interface ValidationIssue {
  code: string;
  fallback_message: string;
  field?: string;
  media_id?: string;
  message: string;
  output_profile?: string;
  parameters?: Record<string, unknown>;
  profile?: string;
  provider?: string;
  scope?: string;
  scope_id?: string;
  segment_id?: string;
  severity: string;
}

export interface Workspace {
  avatar_url: string;
  /** Whether the current user can decide an assigned publication review */
  can_approve: boolean;
  /** Whether the current user can connect or reconnect social accounts */
  can_connect: boolean;
  /** Whether the current user can change workspace content */
  can_edit: boolean;
  /**
   * Whether the current user can write posts and add media. With can_write but not can_edit they
   * change only their own posts, and an approver sends them out.
   */
  can_write: boolean;
  /** Whether this deployment accepts new client review requests */
  client_reviews_enabled?: boolean;
  color: string;
  created_at: string;
  id: string;
  name: string;
  organization_id: string;
  organization_name: string;
  /** Current user's role in the workspace's Organization */
  organization_role: "owner" | "admin" | "member";
  /**
   * Whether the current user is an approver limited to posts sent to them for review plus scheduled
   * and published posts. Everything else in the workspace is refused.
   */
  review_only_access: boolean;
  /** Current user's workspace role */
  role: "admin" | "editor" | "contributor" | "approver" | "viewer";
}
