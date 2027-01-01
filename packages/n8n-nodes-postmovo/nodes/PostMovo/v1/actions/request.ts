import type { IDataObject } from "n8n-workflow";

import { withOffset } from "./dateTime";
import type { Action, Field } from "./table";

/** Reads a field of the node for the item at hand. */
export type ReadField = (name: string, fallback: unknown) => unknown;

export interface ApiRequest {
  method: Action["method"];
  /** Below `/api/v1`, with the IDs filled in. */
  path: string;
  query: IDataObject;
  /** Missing when the action sends no body. */
  body?: IDataObject;
}

/** The request that an action's fields describe. An empty field is not sent. */
export function buildRequest(action: Action, read: ReadField, timeZone: string): ApiRequest {
  const query: IDataObject = {};
  const body: IDataObject = {};
  let below: IDataObject = {};
  let path = action.path;
  for (const field of action.fields) {
    const value = valueOf(field, read(field.name, field.default ?? ""), timeZone);
    const needed = field.place === "path" || (field.type === "picker" && field.required);
    if (needed && value === undefined) throw new Error(`${field.label} is missing`);
    if (field.place === "own") continue;
    if (field.place === "path") {
      path = path.replace(`{${field.key}}`, segment(field.label, String(value)));
    } else if (value === undefined) {
      continue;
    } else if (field.as === "object") {
      below = value as IDataObject;
    } else {
      (field.place === "query" ? query : body)[field.key] = value as IDataObject[string];
    }
  }
  const sendsBody = action.fields.some(({ place }) => place === "body");
  return {
    method: action.method,
    path,
    query,
    ...(sendsBody ? { body: { ...below, ...body } } : {}),
  };
}

/** The ID a picker holds. An expression can give the ID itself. */
export function picked(value: unknown): unknown {
  return value && typeof value === "object" ? (value as { value?: unknown }).value : value;
}

function valueOf(field: Field, raw: unknown, timeZone: string): unknown {
  const value = field.type === "picker" ? picked(raw) : raw;
  if (isEmpty(value)) return undefined;
  switch (field.type) {
    case "number":
      if (Number(value) === field.unset) return undefined;
      if (Number.isFinite(Number(value))) return Number(value);
      throw new Error(`${field.label} is not a number: ${String(value)}`);
    case "dateTime":
      return typeof value === "string" ? withOffset(field.label, value, timeZone) : value;
    case "json":
      return jsonOf(field, value);
    default:
      break;
  }
  if (field.as === "list" || field.as === "media") {
    const parts = [value]
      .flat()
      .flatMap((part) => String(part).split(","))
      .map((part) => part.trim())
      .filter(Boolean);
    if (parts.length === 0) return undefined;
    return field.as === "media" ? parts.map((id) => ({ media_id: id })) : parts;
  }
  return field.type === "options" || typeof value === "object" ? value : String(value);
}

function jsonOf(field: Field, value: unknown): unknown {
  let parsed = value;
  if (typeof value === "string") {
    if (!value.trim()) return undefined;
    const { json, fault } = parseJson(value);
    if (fault) throw new Error(`${field.label} is not valid JSON: ${fault}`);
    parsed = json;
  }
  if (field.as === "array") {
    if (!Array.isArray(parsed)) throw new Error(`${field.label} must be a JSON array`);
    return parsed.length === 0 && !field.required ? undefined : parsed;
  }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
    throw new Error(`${field.label} must be a JSON object`);
  }
  return parsed;
}

function parseJson(text: string): { json?: unknown; fault?: string } {
  try {
    return { json: JSON.parse(text) };
  } catch (error) {
    return { fault: (error as Error).message || "unreadable" };
  }
}

const isEmpty = (value: unknown) => value === undefined || value === null || value === "";

function segment(label: string, id: string): string {
  // An address reads a part made of dots as "go up", even when it is escaped.
  if (/^\.+$/.test(id)) throw new Error(`${label} is not an ID: ${id}`);
  return encodeURIComponent(id);
}
