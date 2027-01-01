import type { IHttpRequestMethods } from "n8n-workflow";

/** The methods that fill the lists of the pickers. */
export type PickerSearch =
  | "searchAccounts"
  | "searchPosts"
  | "searchSocialSets"
  | "searchTrackedLinks"
  | "searchWorkspaces";

/** Where a value goes in the request. `own` stays in the node. */
export type Place = "body" | "own" | "path" | "query";

/** One field of the node. Its name and its values stand in people's workflows. */
export interface Field {
  name: string;
  label: string;
  type: "dateTime" | "json" | "number" | "options" | "picker" | "string";
  help?: string;
  place: Place;
  /** The API's name of the value. */
  key: string;
  required?: boolean;
  default?: number | string;
  /** The number that stands for an empty field, where 0 has a meaning. */
  unset?: number;
  /** Value and label of each choice. */
  options?: [value: number | string, label: string][];
  search?: PickerSearch;
  /** Height of a text field in lines. */
  rows?: number;
  least?: number;
  /**
   * `list` splits text at commas, `media` also makes each ID a media object, `array` and
   * `object` are the forms of a JSON field; an `object` is laid under all other fields.
   */
  as?: "array" | "list" | "media" | "object";
}

/** One operation of a resource and the request it makes. */
export interface Action {
  operation: string;
  label: string;
  sentence: string;
  method: IHttpRequestMethods;
  path: string;
  fields: Field[];
  /** Sends an Idempotency-Key, so the request may be repeated. */
  keyed?: true;
  /** May be repeated although it is a POST: it changes nothing. */
  harmless?: true;
  /** How the API divides a long answer. */
  pages?: "cursor" | "offset";
  /** The answer is a list, or holds one under this name. */
  list?: string | true;
}

export interface Resource {
  value: string;
  label: string;
  /** The operation that is chosen first. */
  first: string;
  actions: Action[];
}

type Extra = Partial<Omit<Field, "help" | "key" | "label" | "name" | "place" | "type">>;
type Target = [place: Place, key: string];

const field =
  (type: Field["type"]) =>
  (name: string, label: string, [place, key]: Target, help?: string, extra: Extra = {}): Field => ({
    name,
    label,
    type,
    place,
    key,
    ...(help ? { help } : {}),
    ...extra,
  });
const text = field("string");
const time = field("dateTime");
const number = field("number");
const choice = field("options");
const json = field("json");

const required = { required: true } as const;

const workspace = (place: Place): Field =>
  field("picker")("workspaceId", "Workspace", [place, "workspace_id"], "Workspace ID", {
    search: "searchWorkspaces",
    ...required,
  });
const account = (): Field =>
  field("picker")("accountId", "Account", ["path", "account_id"], "Connected account ID", {
    search: "searchAccounts",
    ...required,
  });
const post = (): Field =>
  field("picker")("postId", "Post", ["path", "id"], "Post ID", {
    search: "searchPosts",
    ...required,
  });
const link = (target: Target, extra: Extra = required): Field =>
  field("picker")("linkId", "Tracked Link", target, "Tracked link ID", {
    search: "searchTrackedLinks",
    ...extra,
  });
const revision = (): Field =>
  number(
    "expectedRevision",
    "Expected Revision",
    ["body", "expected_revision"],
    "Revision the change is based on. Leave 0 to use the latest.",
    { ...required, default: 0 },
  );
const limit = (): Field =>
  number("limit", "Limit", ["query", "limit"], "Max number of results to return", {
    default: 50,
    least: 1,
  });
const scheduledAt = (): Field =>
  time("scheduledAt", "Scheduled At", ["body", "scheduled_at"], "Optional post date and time");
const advanced = (schema: string): Field =>
  json(
    "advancedJson",
    "Advanced JSON",
    ["body", ""],
    `Additional ${schema} fields. Native fields win over conflicting keys.`,
    { default: "{}", as: "object" },
  );

/** What a tracked link consists of. An update replaces all of it, so empty clears. */
const linkFields = (empty = ""): Field[] => [
  text(
    "destination",
    "Destination",
    ["body", "destination"],
    "Full URL, kept exactly as given",
    required,
  ),
  text("title", "Title", ["body", "title"], `Name shown in the link library${empty}`),
  text("campaign", "Campaign", ["body", "campaign"], `Campaign name${empty}`),
  text("tags", "Tags", ["body", "tags"], `Comma-separated tags${empty}`, { as: "list" }),
  time(
    "expiresAt",
    "Expires At",
    ["body", "expires_at"],
    `When the link stops redirecting${empty}`,
  ),
  text(
    "nextDestination",
    "Next Destination",
    ["body", "next_destination"],
    `URL used from Switch At${empty}`,
  ),
  time("switchAt", "Switch At", ["body", "switch_at"], `When Next Destination takes over${empty}`),
  json(
    "targetsJson",
    "Targets JSON",
    ["body", "targets"],
    `Array of 2 to 10 destinations, each with a URL and an integer weight${empty}`,
    { default: "[]", as: "array" },
  ),
];

/** Everything the node can do, in the order of its menus. */
export const RESOURCES: Resource[] = [
  {
    value: "account",
    label: "Account",
    first: "getDestinationOptions",
    actions: [
      {
        operation: "getDestinationOptions",
        label: "Get Destination Options",
        sentence: "Get the destination options of an account",
        method: "GET",
        path: "/accounts/{account_id}/destination-options",
        fields: [
          workspace("own"),
          account(),
          text(
            "regionCode",
            "Region Code",
            ["query", "region_code"],
            "Optional provider region code",
          ),
          text("language", "Language", ["query", "language"], "Optional provider language code"),
        ],
      },
      {
        operation: "getMany",
        label: "Get Many",
        sentence: "Get many accounts",
        method: "GET",
        path: "/accounts",
        list: true,
        fields: [workspace("query")],
      },
      {
        operation: "getProviderReadiness",
        label: "Get Provider Readiness",
        sentence: "Get the provider readiness of an account",
        method: "GET",
        path: "/provider-readiness",
        fields: [workspace("query")],
      },
      {
        operation: "lookupMentions",
        label: "Lookup Mentions",
        sentence: "Look up mentions for an account",
        method: "GET",
        path: "/accounts/{account_id}/mentions",
        fields: [
          workspace("own"),
          account(),
          text(
            "query",
            "Search",
            ["query", "query"],
            "Account search or exact LinkedIn company vanity name. Leave blank for Discord bot role and broadcast suggestions.",
          ),
        ],
      },
    ],
  },
  {
    value: "socialSet",
    label: "Channel Group",
    first: "get",
    actions: [
      {
        operation: "get",
        label: "Get",
        sentence: "Get a channel group",
        method: "GET",
        path: "/social-sets/{id}",
        fields: [
          workspace("own"),
          field("picker")("socialSetId", "Channel Group", ["path", "id"], "Channel group ID", {
            search: "searchSocialSets",
            ...required,
          }),
        ],
      },
      {
        operation: "getMany",
        label: "Get Many",
        sentence: "Get many channel groups",
        method: "GET",
        path: "/social-sets",
        list: true,
        fields: [workspace("query")],
      },
    ],
  },
  {
    value: "job",
    label: "Job",
    first: "get",
    actions: [
      {
        operation: "get",
        label: "Get",
        sentence: "Get a job",
        method: "GET",
        path: "/jobs/{id}",
        fields: [text("jobId", "Job ID", ["path", "id"], "PostMovo job ID", required)],
      },
    ],
  },
  {
    value: "media",
    label: "Media",
    first: "getMany",
    actions: [
      {
        operation: "getMany",
        label: "Get Many",
        sentence: "Get many media items",
        method: "GET",
        path: "/media",
        pages: "offset",
        list: "media",
        fields: [
          workspace("query"),
          text("search", "Search", ["query", "search"], "Filter by media title or filename"),
          limit(),
        ],
      },
      {
        // The steps after this request are in upload.ts.
        operation: "uploadBinary",
        label: "Upload Binary",
        sentence: "Upload a media file",
        method: "POST",
        path: "/media/upload-session",
        keyed: true,
        fields: [
          workspace("body"),
          text(
            "binaryPropertyName",
            "Binary Property",
            ["own", ""],
            "Name of the input binary property to upload",
            { ...required, default: "data" },
          ),
          text("fileName", "File Name", ["body", "filename"], "Override the binary filename"),
          text("mimeType", "MIME Type", ["body", "mime_type"], "Override the binary MIME type"),
          text("altText", "Alt Text", ["body", "alt_text"], "Alt text for accessibility"),
          choice("retentionClass", "Retention Class", ["body", "retention_class"], undefined, {
            default: "library",
            options: [
              ["library", "Library"],
              ["temporary", "Temporary"],
            ],
          }),
          choice("assetKind", "Asset Kind", ["body", "asset_kind"], undefined, {
            default: "library",
            options: [
              ["brand_asset", "Brand Asset"],
              ["library", "Library"],
            ],
          }),
        ],
      },
    ],
  },
  {
    value: "post",
    label: "Post",
    first: "cancel",
    actions: [
      {
        operation: "cancel",
        label: "Cancel",
        sentence: "Cancel a post",
        method: "POST",
        path: "/publications/{id}/cancel",
        keyed: true,
        fields: [workspace("own"), post(), revision()],
      },
      {
        operation: "create",
        label: "Create",
        sentence: "Create a post",
        method: "POST",
        path: "/publications",
        keyed: true,
        fields: [
          workspace("body"),
          text("title", "Title", ["body", "title"], "Internal post title", required),
          text("sourceText", "Source Text", ["body", "source_text"], "Canonical source text", {
            ...required,
            rows: 4,
          }),
          choice("contentProfile", "Content Profile", ["body", "content_profile"], undefined, {
            default: "short_text",
            options: [
              ["carousel", "Carousel"],
              ["image_post", "Image Post"],
              ["link_share", "Link Share"],
              ["long_video", "Long Video"],
              ["short_text", "Short Text"],
              ["short_video", "Short Video"],
              ["story", "Story"],
              ["thread", "Thread"],
            ],
          }),
          choice("creationPreset", "Creation Preset", ["body", "creation_preset"], undefined, {
            default: "post",
            options: [
              ["post", "Post"],
              ["short_video", "Short Video"],
              ["story", "Story"],
              ["thread", "Thread"],
              ["video", "Video"],
            ],
          }),
          text(
            "accountIds",
            "Account IDs",
            ["body", "social_account_ids"],
            "Comma-separated connected account IDs",
            { as: "list" },
          ),
          text(
            "mediaIds",
            "Media IDs",
            ["body", "media"],
            "Comma-separated media IDs to attach in order",
            { as: "media" },
          ),
          text("sourceUrl", "Source URL", ["body", "source_url"], "Optional source URL"),
          scheduledAt(),
          number(
            "randomDelayMinutes",
            "Random Delay Minutes",
            ["body", "random_delay_minutes"],
            "How many minutes the post may go out before or after its time. Leave -1 to use the setting of the workspace; 0 sends it on time.",
            { default: -1, unset: -1, least: -1 },
          ),
          advanced("CreatePublicationBody"),
        ],
      },
      {
        operation: "get",
        label: "Get",
        sentence: "Get a post",
        method: "GET",
        path: "/publications/{id}",
        fields: [workspace("own"), post()],
      },
      {
        operation: "getEvents",
        label: "Get Events",
        sentence: "Get the events of a post",
        method: "GET",
        path: "/publications/{id}/events",
        pages: "cursor",
        list: true,
        fields: [workspace("own"), post(), limit()],
      },
      {
        operation: "getMany",
        label: "Get Many",
        sentence: "Get many posts",
        method: "GET",
        path: "/publications",
        pages: "cursor",
        list: true,
        fields: [
          workspace("query"),
          text("status", "Status", ["query", "status"], "Optional post status filter"),
          text("search", "Search", ["query", "search"], "Search title and source text"),
          limit(),
        ],
      },
      {
        operation: "publishNow",
        label: "Publish Now",
        sentence: "Publish a post now",
        method: "POST",
        path: "/publications/{id}/publish-now",
        keyed: true,
        fields: [workspace("own"), post(), revision()],
      },
      {
        operation: "retryFailedVariants",
        label: "Retry Failed Variants",
        sentence: "Retry the failed variants of a post",
        method: "POST",
        path: "/publications/{id}/retry-failed",
        keyed: true,
        fields: [workspace("own"), post()],
      },
      {
        operation: "schedule",
        label: "Schedule",
        sentence: "Schedule a post",
        method: "POST",
        path: "/publications/{id}/schedule",
        keyed: true,
        fields: [workspace("own"), post(), revision()],
      },
      {
        operation: "setVariants",
        label: "Set Variants",
        sentence: "Set the variants of a post",
        method: "PUT",
        path: "/publications/{id}",
        keyed: true,
        fields: [
          workspace("own"),
          post(),
          revision(),
          json(
            "variantsJson",
            "Variants JSON",
            ["body", "renditions"],
            "Array of variant objects in the API RenditionInput shape. They replace the saved ones, so include every channel the post shall keep.",
            { ...required, default: "{}", as: "array" },
          ),
        ],
      },
      {
        operation: "update",
        label: "Update",
        sentence: "Update a post",
        method: "PUT",
        path: "/publications/{id}",
        keyed: true,
        fields: [
          workspace("own"),
          post(),
          revision(),
          text("title", "Title", ["body", "title"], "Internal post title"),
          text("sourceText", "Source Text", ["body", "source_text"], "Canonical source text", {
            rows: 4,
          }),
          scheduledAt(),
          advanced("PublicationUpdateBody"),
        ],
      },
      {
        operation: "validate",
        label: "Validate",
        sentence: "Validate a post",
        method: "POST",
        path: "/publications/{id}/validate",
        harmless: true,
        fields: [workspace("own"), post()],
      },
    ],
  },
  {
    value: "postingSchedule",
    label: "Posting Schedule",
    first: "getNextAvailableSlot",
    actions: [
      {
        operation: "getNextAvailableSlot",
        label: "Get Next Available Slot",
        sentence: "Get the next available slot",
        method: "GET",
        path: "/posting-schedules/next-slot",
        fields: [workspace("query")],
      },
    ],
  },
  {
    value: "trackedLink",
    label: "Tracked Link",
    first: "create",
    actions: [
      {
        operation: "create",
        label: "Create",
        sentence: "Create a tracked link",
        method: "POST",
        path: "/workspaces/{workspace_id}/links",
        keyed: true,
        list: "links",
        fields: [workspace("path"), ...linkFields()],
      },
      {
        operation: "getMany",
        label: "Get Many",
        sentence: "Get many tracked links",
        method: "GET",
        path: "/workspaces/{workspace_id}/links",
        pages: "offset",
        list: "links",
        fields: [
          workspace("path"),
          text(
            "search",
            "Search",
            ["query", "q"],
            "Match title, campaign, tag, destination or short URL",
          ),
          limit(),
        ],
      },
      {
        operation: "getQrCode",
        label: "Get QR Code",
        sentence: "Get a QR code for a tracked link",
        method: "GET",
        path: "/workspaces/{workspace_id}/links/{id}/qr",
        fields: [
          workspace("path"),
          link(["path", "id"]),
          choice("format", "Format", ["query", "format"], undefined, {
            default: "png",
            options: [
              ["png", "PNG"],
              ["svg", "SVG"],
            ],
          }),
        ],
      },
      {
        operation: "getReport",
        label: "Get Report",
        sentence: "Get a tracked link report",
        method: "GET",
        path: "/workspaces/{workspace_id}/links/report",
        fields: [
          workspace("path"),
          link(["query", "link_id"], {}),
          field("picker")(
            "postId",
            "Post",
            ["query", "publication_id"],
            "Only links in this post",
            { search: "searchPosts" },
          ),
          choice("days", "Days", ["query", "days"], undefined, {
            default: 30,
            options: [
              [30, "30 Days"],
              [365, "365 Days"],
              [7, "7 Days"],
              [90, "90 Days"],
            ],
          }),
        ],
      },
      {
        // Without a key on purpose: its revision only protects against a change in between.
        operation: "update",
        label: "Update",
        sentence: "Update a tracked link",
        method: "PATCH",
        path: "/workspaces/{workspace_id}/links/{id}",
        fields: [
          workspace("path"),
          link(["path", "id"]),
          number("revision", "Revision", ["body", "revision"], "Revision loaded before updating", {
            ...required,
            default: 0,
          }),
          choice("status", "Status", ["body", "status"], undefined, {
            default: "active",
            options: [
              ["active", "Active"],
              ["archived", "Archived"],
              ["paused", "Paused"],
            ],
          }),
          ...linkFields(". Leave empty to clear it."),
        ],
      },
    ],
  },
  {
    value: "workspace",
    label: "Workspace",
    first: "getMany",
    actions: [
      {
        operation: "getMany",
        label: "Get Many",
        sentence: "Get many workspaces",
        method: "GET",
        path: "/workspaces",
        list: true,
        fields: [],
      },
    ],
  },
];

export function findAction(resource: string, operation: string): Action {
  const actions = RESOURCES.find(({ value }) => value === resource)?.actions ?? [];
  const action = actions.find((entry) => entry.operation === operation);
  if (action) return action;
  throw new Error(`PostMovo has no action "${operation}" for "${resource}"`);
}
