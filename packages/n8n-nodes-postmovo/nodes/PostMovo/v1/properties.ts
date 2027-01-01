import type { INodeProperties } from "n8n-workflow";

import { type Action, type Field, RESOURCES } from "./actions/table";

/** Shown for every operation that can answer with more than one page. */
const returnAll: INodeProperties = {
  displayName: "Return All",
  name: "returnAll",
  type: "boolean",
  default: false,
  description: "Whether to return all results or only up to a given limit",
  displayOptions: { show: { operation: ["getMany", "getEvents"] } },
};

const idempotencyKey: Field = {
  name: "idempotencyKey",
  label: "Idempotency Key",
  type: "string",
  help: "Use a stable upstream event ID when retrying a write across workflow executions, and give the same expected revision",
  place: "own",
  key: "",
};

/** What n8n shows for a field of the table. */
export function propertyOf(field: Field): INodeProperties {
  if (field.type === "picker") return pickerOf(field);
  const { name, label, type, help, required, options, rows, least } = field;
  return {
    displayName: label,
    name,
    type,
    default: field.default ?? "",
    ...(help ? { description: help } : {}),
    ...(required ? { required } : {}),
    ...(options ? { options: options.map(([value, text]) => ({ name: text, value })) } : {}),
    ...(rows ? { typeOptions: { rows } } : {}),
    ...(least === undefined ? {} : { typeOptions: { minValue: least } }),
  };
}

function pickerOf({ name, label, help, required, search }: Field): INodeProperties {
  return {
    displayName: label,
    name,
    type: "resourceLocator",
    default: { mode: "list", value: "" },
    ...(required ? { required } : {}),
    description: help,
    modes: [
      {
        displayName: "From List",
        name: "list",
        type: "list",
        typeOptions: { searchListMethod: search, searchable: true },
      },
      { displayName: "By ID", name: "id", type: "string" },
    ],
  };
}

function fieldsOf(resource: string, action: Action): INodeProperties[] {
  const fields = action.keyed ? [...action.fields, idempotencyKey] : action.fields;
  return fields.map((field) => ({
    ...propertyOf(field),
    displayOptions: {
      show: {
        resource: [resource],
        operation: [action.operation],
        ...(field.name === "limit" ? { returnAll: [false] } : {}),
      },
    },
  }));
}

/** The menus of the node and the fields of every action. */
export function nodeProperties(): INodeProperties[] {
  const operations = RESOURCES.map(
    ({ value, first, actions }): INodeProperties => ({
      displayName: "Operation",
      name: "operation",
      type: "options",
      noDataExpression: true,
      displayOptions: { show: { resource: [value] } },
      options: actions.map(({ operation, label, sentence }) => ({
        name: label,
        value: operation,
        description: sentence,
        action: sentence,
      })),
      default: first,
    }),
  );
  const fields = RESOURCES.flatMap(({ value, actions }) =>
    actions.flatMap((action) => fieldsOf(value, action)),
  );
  const isLimit = ({ name }: INodeProperties) => name === "limit";
  return [
    {
      displayName: "Resource",
      name: "resource",
      type: "options",
      noDataExpression: true,
      options: RESOURCES.map(({ value, label }) => ({ name: label, value })),
      default: "account",
    },
    ...operations,
    ...fields.filter((property) => !isLimit(property)),
    returnAll,
    ...fields.filter(isLimit),
  ];
}
