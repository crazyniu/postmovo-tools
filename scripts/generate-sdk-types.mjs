// Writes the types of @postmovo/sdk from the API's own description.
//   bun scripts/generate-sdk-types.mjs          writes the file
//   bun scripts/generate-sdk-types.mjs --check  fails when the file is not what it would write
import { existsSync, readFileSync, realpathSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const SOURCE = "apps/web/openapi.json";
const TARGET = "packages/sdk/src/api.generated.ts";

const same = (...names) => Object.fromEntries(names.map((name) => [name, name]));

export const sdkTable = {
  // The SDK's name of a type and the API's. A schema that is not here is still
  // written when one of these needs it, but nobody outside the file sees it.
  types: {
    ...same("DestinationOption", "EngagementAttachment", "EngagementDetail", "EngagementItem"),
    ...same("EngagementPage", "EngagementSubject", "EngagementSyncState", "LinkBreakdown"),
    ...same("LinkDay", "LinkNetworkResult", "LinkPlacement", "LinkVersion", "MediaSummary"),
    ...same("MediaUploadResult", "MentionCandidate", "Mentions", "MentionSpan", "MentionTarget"),
    ...same("PostReference", "ProviderInfo", "ProviderReadinessAccount"),
    ...same("ProviderReadinessProfile", "RefreshCapabilityOutcome", "ReviewContext", "ReviewReply"),
    ...same("TrackedLink", "TrackedLinkInput", "TrackedLinkLibrary", "TrackedLinkReport"),
    ...same("TrackedLinkTarget", "TrackedLinkUpdate", "ValidationIssue"),
    CreatePostInput: "CreatePublicationBody",
    InboxActionInput: "EngagementActionInputBody",
    InboxActionResult: "EngagementActionOutputBody",
    InboxFilters: "MarkEngagementReadInputBody",
    InboxReadResult: "MarkEngagementReadOutputBody",
    InboxStateInput: "SetEngagementStateInputBody",
    Job: "JobResponse",
    MediaItem: "MediaListItem",
    MediaUploadRequest: "CreateMediaUploadSessionInputBody",
    MediaUsage: "GetMediaUsageOutputBody",
    MentionLookup: "MentionLookupOutputBody",
    NetworkDeletion: "NetworkDeletionResponse",
    Post: "PublicationResponse",
    PostAction: "ActionOutputBody",
    PostEvent: "PublicationLifecycleEventResponse",
    PostSegment: "PublicationSegmentResponse",
    PostSegmentInput: "PublicationSegmentInput",
    PostValidation: "PublicationValidationOutputBody",
    PostVariant: "RenditionResponse",
    PostVariantInput: "RenditionInput",
    PostVariantSegment: "RenditionSegmentResponse",
    PostVariantSegmentInput: "RenditionSegmentInput",
    PostVariantSourceOverride: "RenditionSourceOverride",
    PreparedMediaImage: "PrepareMediaImageOutputBody",
    PrepareMediaImageInput: "PrepareMediaImageBody",
    ProviderCredentialField: "CredentialField",
    ProviderDelivery: "ProviderDeliveryResponse",
    ProviderReadiness: "ProviderReadinessItem",
    ProviderReadinessBlocker: "Blocker",
    ProviderReadinessDecision: "Decision",
    ProviderReadinessFacts: "Facts",
    ResolvedSettings: "ResolveSocialSetSettingsOutputBody",
    ResolveSettingsInput: "ResolveSocialSetSettingsInputBody",
    SocialAccount: "AccountResponse",
    SocialSet: "SocialSetResponse",
    UpdatePostInput: "PublicationUpdateBody",
    Workspace: "WorkspaceResponse",
  },
  // Unions that follow the choices of one field.
  choices: {
    CreationSource: "PublicationResponse.creation_source",
    MediaAssetKind: "CreateMediaUploadSessionInputBody.asset_kind",
    MediaSource: "CreateMediaUploadSessionInputBody.source",
  },
  // Objects without a name of their own in the API.
  shapes: { PostSegmentSettings: "PublicationSegmentResponse.settings" },
  // The API calls these any text. An editor offers the known words, and a word of a
  // newer server still fits.
  words: {
    ContentProfile: {
      known: [
        "short_text",
        "thread",
        "link_share",
        "image_post",
        "carousel",
        "short_video",
        "long_video",
        "story",
      ],
      fields: [
        "PublicationResponse.content_profile",
        "CreatePublicationBody.content_profile",
        "PublicationUpdateBody.content_profile",
      ],
    },
    PostStatus: {
      known: ["draft", "ready", "scheduled", "publishing", "published", "failed"],
      fields: ["PublicationResponse.status"],
    },
    PostVariantStatus: {
      known: ["draft", "ready", "scheduled", "publishing", "published", "failed"],
      fields: ["RenditionResponse.status"],
    },
    JobStatus: {
      known: ["pending", "processing", "completed", "failed"],
      fields: ["JobResponse.status"],
    },
  },
  // `media.upload` answers with this type for a file that is there already, and
  // then knows only what the upload session said.
  optional: {
    MediaUploadResult: [
      "analysis_status",
      "asset_kind",
      "processing_progress",
      "processing_status",
      "retention_class",
      "source",
    ],
  },
};

const WIDTH = 100;
const PRIMITIVES = { string: "string", integer: "number", number: "number", boolean: "boolean" };

/** The text of the file for this description of the API. */
export function sdkTypes(document, table = sdkTable) {
  const { schemas } = document.components;
  const field = (path) => {
    const [schema, property] = path.split(".");
    const found = schemas[schema]?.properties?.[property];
    if (!found) throw new Error(`The API has no field ${path}.`);
    return found;
  };

  const own = [table.types, table.choices, table.shapes, table.words].flatMap(Object.keys);
  const names = new Map();
  const give = (schema, name) => {
    if (!schemas[schema]) throw new Error(`The API has no schema ${schema}.`);
    if (names.has(schema))
      throw new Error(`${schema} has two names: ${names.get(schema)}, ${name}.`);
    if ([...names.values()].includes(name)) throw new Error(`${name} names two types.`);
    names.set(schema, name);
    return name;
  };
  for (const [name, schema] of Object.entries(table.types)) give(schema, name);
  const nameOf = (schema) => {
    if (names.has(schema)) return names.get(schema);
    if (own.includes(schema)) throw new Error(`${schema} is the SDK's name for another type.`);
    return give(schema, schema);
  };

  const shapes = new Map();
  /** The members of the union that describes a value. */
  const typeOf = (schema) => {
    if (schema.$ref) return [nameOf(lastPart(schema.$ref))];
    const kinds = [schema.type ?? []].flat();
    const members = kinds.filter((kind) => kind !== "null").map((kind) => kindOf(kind, schema));
    if (schema.enum) members.splice(0, members.length, ...schema.enum.map(literal));
    if (members.length === 0) return ["unknown"];
    return kinds.includes("null") ? [...members, "null"] : members;
  };
  const kindOf = (kind, schema) => {
    if (PRIMITIVES[kind]) return PRIMITIVES[kind];
    if (kind === "array") {
      const item = typeOf(schema.items ?? {});
      return item.length > 1 ? `(${item.join(" | ")})[]` : `${item[0]}[]`;
    }
    if (kind !== "object") throw new Error(`The SDK has no type for "${kind}".`);
    if (schema.properties) {
      const text = inlineText(schema);
      return shapes.get(text) ?? text;
    }
    const values = schema.additionalProperties;
    return `Record<string, ${values && values !== true ? typeOf(values).join(" | ") : "unknown"}>`;
  };
  const inlineText = (schema) => {
    const fields = fieldsOf(schema).map(
      ([property, value, optional]) =>
        `${keyText(property)}${optional ? "?" : ""}: ${typeOf(value).join(" | ")}`,
    );
    return `{ ${fields.join("; ")} }`;
  };
  for (const [name, path] of Object.entries(table.shapes))
    shapes.set(inlineText(field(path)), name);

  const words = new Map();
  for (const [name, { fields }] of Object.entries(table.words)) {
    for (const path of fields) {
      if (field(path).type !== "string") throw new Error(`${path} is not a text in the API.`);
      words.set(path, name);
    }
  }
  const spared = new Set(
    Object.entries(table.optional).flatMap(([schema, properties]) =>
      properties.map((property) => `${schema}.${property}`),
    ),
  );
  for (const path of spared) field(path);

  const interfaceText = (name, schema, { at = "", loose, exported }) => {
    if (!schema.properties) throw new Error(`${name} is not an object with fields.`);
    const lines = fieldsOf(schema).flatMap(([property, value, left]) => {
      const path = `${at}.${property}`;
      const optional = left || spared.has(path);
      const members = words.has(path) ? [words.get(path)] : typeOf(value);
      if (optional && loose) members.push("undefined");
      const start = `  ${keyText(property)}${optional ? "?" : ""}:`;
      return [...comment(value, "  "), `${start}${unionText(members, start.length, "  ")};`];
    });
    const start = `${exported ? "export " : ""}interface ${name} {`;
    return [...comment(schema, ""), start, ...lines, "}"].join("\n");
  };
  const aliasText = (name, members) => {
    const start = `export type ${name} =`;
    return `${start}${unionText(members, start.length, "")};`;
  };

  const blocks = new Map();
  for (const [name, path] of Object.entries(table.choices)) {
    blocks.set(name, aliasText(name, (field(path).enum ?? []).map(literal)));
  }
  for (const [name, { known }] of Object.entries(table.words)) {
    blocks.set(name, aliasText(name, [...known.map(literal), "(string & Record<never, never>)"]));
  }
  for (const [name, path] of Object.entries(table.shapes)) {
    blocks.set(name, interfaceText(name, field(path), { loose: true, exported: true }));
  }
  const sent = schemasInRequests(document);
  // Writing a type can name another one, which then stands at the end of the map.
  for (const [schema, name] of names) {
    const exported = Object.hasOwn(table.types, name);
    const text = interfaceText(name, schemas[schema], {
      at: schema,
      loose: sent.has(schema),
      exported,
    });
    blocks.set(name, text);
  }
  const head = `// Written by scripts/generate-sdk-types.mjs from ${SOURCE}. Do not edit it.`;
  const sorted = [...blocks].sort(([a], [b]) => (a < b ? -1 : 1)).map(([, text]) => text);
  return `${[head, ...sorted].join("\n\n")}\n`;
}

/** The schemas a request can hold: their optional fields also take `undefined`. */
function schemasInRequests(document) {
  const found = new Set();
  const visit = (node) => {
    if (!node || typeof node !== "object") return;
    if (typeof node.$ref === "string") {
      const name = lastPart(node.$ref);
      if (found.has(name)) return;
      found.add(name);
      visit(document.components.schemas[name]);
    }
    Object.values(node).forEach(visit);
  };
  for (const path of Object.values(document.paths)) {
    for (const operation of Object.values(path)) visit(operation?.requestBody);
  }
  return found;
}

const lastPart = (reference) => reference.split("/").at(-1);
const literal = (value) => JSON.stringify(value);
const keyText = (property) => (/^[A-Za-z_$][\w$]*$/.test(property) ? property : literal(property));

/** Name, schema and whether it may be left out, of every field but the link to the schema. */
const fieldsOf = (schema) =>
  Object.entries(schema.properties)
    .filter(([property]) => property !== "$schema")
    .map(([property, value]) => [property, value, !schema.required?.includes(property)]);

/** A union as the formatter leaves it: in the line when it fits, else one member a line. */
function unionText(members, used, indent) {
  const line = ` ${members.join(" | ")}`;
  if (members.length === 1 || used + line.length + 1 <= WIDTH) return line;
  return members.map((member) => `\n${indent}  | ${member}`).join("");
}

function comment({ description, deprecated }, indent) {
  const words = [deprecated ? "@deprecated" : "", description ?? ""]
    .join(" ")
    .replaceAll("*/", "* /");
  const text = words.trim().replace(/\s+/g, " ");
  if (!text) return [];
  if (indent.length + text.length + 7 <= WIDTH) return [`${indent}/** ${text} */`];
  const lines = [""];
  for (const word of text.split(" ")) {
    const line = `${lines.at(-1)} ${word}`.trimStart();
    if (indent.length + line.length + 3 <= WIDTH) lines[lines.length - 1] = line;
    else lines.push(word);
  }
  return [`${indent}/**`, ...lines.map((line) => `${indent} * ${line}`), `${indent} */`];
}

function main() {
  const root = new URL("../", import.meta.url);
  const target = fileURLToPath(new URL(TARGET, root));
  const text = sdkTypes(JSON.parse(readFileSync(new URL(SOURCE, root), "utf8")));
  if (!process.argv.includes("--check")) {
    writeFileSync(target, text);
    return;
  }
  if (existsSync(target) && readFileSync(target, "utf8") === text) return;
  console.error(`${TARGET} is not what ${SOURCE} says. Run: bun scripts/generate-sdk-types.mjs`);
  process.exitCode = 1;
}

if (process.argv[1] && realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) main();
