import { describe, expect, test } from "bun:test";

import openTo from "../../../../../../../apps/server/internal/restaccess/operations.json";
import contract from "../../../../../../../apps/web/openapi.json";
import { type Action, RESOURCES } from "../../../../../nodes/PostMovo/v1/actions/table";
import { PostMovoV1 } from "../../../../../nodes/PostMovo/v1/PostMovoV1.node";
import { nodeProperties } from "../../../../../nodes/PostMovo/v1/properties";
import { fakeContext, ORIGIN } from "../../../../fakeContext";
import promised from "../../../../promised-fields.json";

type Schema = {
  $ref?: string;
  type?: string | string[];
  enum?: unknown[];
  required?: string[];
  properties?: Record<string, Schema>;
  additionalProperties?: boolean | Schema;
  items?: Schema;
};
type Operation = {
  operationId: string;
  parameters?: { name: string; in: string; required?: boolean; schema: Schema }[];
  requestBody?: { content: { "application/json"?: { schema: Schema } } };
};

const paths = contract.paths as unknown as Record<string, Record<string, Operation>>;
const schemas = contract.components.schemas as unknown as Record<string, Schema>;
const operationOf = ({ method, path }: Action) => paths[path]?.[method.toLowerCase()];

const actions = RESOURCES.flatMap(({ value, actions: entries }) =>
  entries.map((action) => ({ name: `${value}.${action.operation}`, resource: value, action })),
);

// What a request gets wrong, as the server would see it.
function mistakes(value: unknown, schema: Schema, at: string): string[] {
  const known = schema.$ref ? schemas[schema.$ref.split("/").at(-1) ?? ""] : schema;
  if (Array.isArray(value)) {
    return value.flatMap((item, index) => mistakes(item, known.items ?? {}, `${at}[${index}]`));
  }
  const types = [known.type ?? []].flat();
  if (value === null || typeof value !== "object") {
    const kind = Number.isInteger(value) ? "integer" : typeof value;
    if (types.length > 0 && !types.includes(kind)) return [`${at} is a ${kind}`];
    return known.enum && !known.enum.includes(value) ? [`${at} is not ${known.enum}`] : [];
  }
  if (types.length > 0 && !types.includes("object")) return [`${at} is an object`];
  const missing = (known.required ?? []).filter((name) => !(name in value));
  return [
    ...missing.map((name) => `${at}.${name} is missing`),
    ...Object.entries(value).flatMap(([name, entry]) => {
      const property = known.properties?.[name];
      if (property) return mistakes(entry, property, `${at}.${name}`);
      return known.additionalProperties === false ? [`${at}.${name} is unknown`] : [];
    }),
  ];
}

// Every field of an action filled in the way a person would, with its nth choice.
function filled(action: Action, nth: number): Record<string, unknown> {
  const examples: Record<string, unknown> = {
    variantsJson: '[{"social_account_id":"account-1","body":"Hello","settings":{}}]',
    targetsJson: '[{"url":"https://example.org/a","weight":1}]',
    advancedJson: '{"goal":"announce"}',
    accountIds: "account-1, account-2",
    mediaIds: "media-1, media-2",
    tags: "one, two",
  };
  return Object.fromEntries(
    action.fields.map(({ name, type, options }) => {
      if (name in examples) return [name, examples[name]];
      if (type === "number") return [name, 3];
      if (type === "dateTime") return [name, "2027-01-09T10:00:00Z"];
      if (options) return [name, options[nth % options.length]?.[0]];
      return [name, type === "picker" ? { __rl: true, mode: "id", value: "id-1" } : "text"];
    }),
  );
}

describe("the node against the API contract", () => {
  for (const { name, resource, action } of actions) {
    test(name, async () => {
      const entry = operationOf(action);
      expect(entry).toBeDefined();
      const choices = Math.max(...action.fields.map(({ options }) => options?.length ?? 1), 1);
      for (let nth = 0; nth < choices; nth++) {
        const { context, sent } = fakeContext({
          parameters: { resource, operation: action.operation, ...filled(action, nth) },
          answers: () => ({ body: { id: "x", deduped: true, workspace_id: "id-1" } }),
          binary: { bytes: Buffer.from("file") },
        });
        // The answer is none that a list action takes; here only the request counts.
        await new PostMovoV1().execute.call(context).catch(() => undefined);
        // What changes a post reads it before.
        const { url, qs = {}, body } = sent.at(-1)!;

        expect(url).toStartWith(`${ORIGIN}/api/v1/`);
        expect(url).not.toMatch(/[{}]/);
        const query = (entry.parameters ?? []).filter((parameter) => parameter.in === "query");
        const asSchema: Schema = {
          type: "object",
          additionalProperties: false,
          required: query.filter(({ required }) => required).map((parameter) => parameter.name),
          properties: Object.fromEntries(
            query.map((parameter) => [parameter.name, parameter.schema]),
          ),
        };
        expect(mistakes(qs, asSchema, "query")).toEqual([]);
        const schema = entry.requestBody?.content["application/json"]?.schema;
        expect(schema ? mistakes(body ?? {}, schema, "body") : []).toEqual([]);
        if (!schema) expect(body).toBeUndefined();
      }
    });
  }

  test("has the fields that workflows of people already name", () => {
    const properties = nodeProperties();
    const offered = actions.map(({ name, resource, action }) => {
      const fields = properties.filter(({ displayOptions }) => {
        const { resource: resources, operation } = displayOptions?.show ?? {};
        return resources?.includes(resource) && operation?.includes(action.operation);
      });
      const rows = fields.map(({ name: field, type, required, default: value, options }) => {
        const start = typeof value === "object" ? value && "value" in value && value.value : value;
        return [
          `${field}: ${type}`,
          ...(required ? ["required"] : []),
          ...(start === "" ? [] : [`default ${start}`]),
          ...(options ? [`one of ${options.map((o) => "value" in o && o.value).join(" ")}`] : []),
        ].join(", ");
      });
      return [name, rows.sort()];
    });
    const known = Object.entries(promised).map(([name, rows]) => [name, [...rows].sort()]);
    expect(Object.fromEntries(offered)).toEqual(Object.fromEntries(known));
  });
});

/** What automation may use and the node leaves out, by reason. */
const LEFT_OUT: Record<string, string[]> = {
  "a step of Upload Binary": [
    "abort-media-upload-session",
    "complete-media-upload-session",
    "sign-media-upload-session-parts",
  ],
  "the node publishes; reading numbers is work for the API and MCP": [
    "export-analytics",
    "get-analytics-overview",
    "get-publication-analytics",
  ],
  "replies and comments are answered by people": [
    "get-engagement-item",
    "inbox-summary",
    "list-engagement",
    "mark-engagement-read",
  ],
  "notifications belong to a person, not to a workflow": [
    "create-notification-mute",
    "end-notification-mute",
    "get-notification-preferences",
    "list-notifications",
  ],
  "the media library is tidied in the app": [
    "batch-delete-media",
    "delete-media",
    "get-media-storage",
    "get-media-usage",
    "prepare-media-image",
    "restore-media",
    "retry-media-analysis",
    "update-media",
    "update-media-favorite",
  ],
  "a workspace is set up in the app": [
    "create-posting-schedule",
    "create-social-set",
    "delete-posting-schedule",
    "delete-saved-mention",
    "delete-social-set",
    "get-workspace-settings",
    "list-posting-schedules",
    "list-saved-mentions",
    "save-saved-mention",
    "update-posting-schedule",
    "update-social-set",
  ],
  "help of the composer while a person writes": [
    "list-account-providers",
    "preview-text-card",
    "resolve-publishing-capabilities",
    "search-account-publishing-options",
  ],
  "another action does it: Get, Get Events, Retry Failed Variants and Set Variants": [
    "list-jobs",
    "retry-publication-rendition",
    "upsert-publication-renditions",
  ],
};

test("every operation open to an API key is an action or left out for a reason", () => {
  const keyed = Object.entries(openTo).flatMap(([id, by]) => ("key" in by ? [id] : []));
  const described = Object.values(paths)
    .flatMap((methods) => Object.values(methods))
    .map(({ operationId }) => operationId);
  // The upload of a file's bytes is no operation of the API: an answer names its address.
  const open = keyed.filter((id) => described.includes(id));
  const used = new Set(actions.map(({ action }) => operationOf(action)?.operationId));
  const decided = [...used, ...Object.values(LEFT_OUT).flat()];
  expect(decided.toSorted()).toEqual(open.toSorted());
});
