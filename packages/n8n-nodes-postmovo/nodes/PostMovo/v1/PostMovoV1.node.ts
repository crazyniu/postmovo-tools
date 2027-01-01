import type {
  IDataObject,
  IExecuteFunctions,
  INodeExecutionData,
  INodeType,
  INodeTypeDescription,
} from "n8n-workflow";
import { NodeConnectionTypes } from "n8n-workflow";

import { idempotencyKey, runName } from "./actions/idempotency";
import { type ApiRequest, buildRequest, type ReadField } from "./actions/request";
import { findAction } from "./actions/table";
import { toPostMovoNodeError } from "./errors";
import { allResults, resultsIn } from "./pages";
import { listSearch } from "./pickers";
import { nodeProperties } from "./properties";
import { optionsFor, originFor, send } from "./transport";
import { fileOf, finishUpload, type UploadFile } from "./upload";

export class PostMovoV1 implements INodeType {
  description: INodeTypeDescription = {
    displayName: "PostMovo",
    name: "postMovo",
    icon: { light: "file:postmovo.svg", dark: "file:postmovo.dark.svg" },
    group: ["output"],
    version: 1,
    subtitle: '={{$parameter["resource"] + ": " + $parameter["operation"]}}',
    description: "Plan, schedule and publish posts with PostMovo",
    defaults: { name: "PostMovo" },
    // The person picks the action, so an agent that may draft cannot publish.
    usableAsTool: true,
    inputs: [NodeConnectionTypes.Main],
    outputs: [NodeConnectionTypes.Main],
    credentials: [{ name: "postMovoApi", required: true }],
    properties: nodeProperties(),
  };

  methods = { listSearch };

  async execute(this: IExecuteFunctions): Promise<INodeExecutionData[][]> {
    const output: INodeExecutionData[] = [];
    for (let index = 0; index < this.getInputData().length; index += 1) {
      try {
        for (const result of await runAction(this, index)) {
          output.push({ json: asObject(result), pairedItem: { item: index } });
        }
      } catch (error) {
        const problem = toPostMovoNodeError(this.getNode(), error, index);
        if (!this.continueOnFail()) throw problem;
        output.push({ json: { error: problem.message }, pairedItem: { item: index } });
      }
    }
    return [output];
  }
}

/** Does what the node is set to for one item and returns the results. */
async function runAction(context: IExecuteFunctions, index: number): Promise<unknown[]> {
  const read: ReadField = (name, fallback) =>
    context.getNodeParameter(name, index, fallback as string);
  const resource = String(read("resource", ""));
  const action = findAction(resource, String(read("operation", "")));
  const origin = await originFor(context);
  const request = buildRequest(action, read, context.getTimezone());
  const { body } = request;

  let file: UploadFile | undefined;
  if (action.operation === "uploadBinary" && body) {
    file = await fileOf(context, index, String(read("binaryPropertyName", "data")));
    request.body = { filename: file.name, mime_type: file.type, ...body, size: file.bytes.length };
  }

  let key: string | undefined;
  if (action.keyed) {
    const name = `${resource}.${action.operation}`;
    // The print is of what the person asked for. A second try of the run may find a newer
    // revision, because the first one worked, and must still have the same key.
    key = idempotencyKey(read("idempotencyKey", ""), name, runName(context), index, request);
  }
  if (body && action.fields.some(({ name }) => name === "expectedRevision")) {
    body.expected_revision ||= await latestRevision(context, origin, read);
  }
  if (resource === "trackedLink" && action.operation === "create") {
    request.body = { request_id: key, links: [body as IDataObject] };
  }

  const options = optionsFor(origin, request, key);
  if (action.pages && read("returnAll", false)) return allResults(context, action, options);
  const mayRepeat = action.method === "GET" || Boolean(action.keyed ?? action.harmless);
  const answer = await send(context, options, mayRepeat);
  if (file) return [await finishUpload(context, origin, answer, file, body?.workspace_id)];
  return resultsIn(action, answer.body);
}

async function latestRevision(
  context: IExecuteFunctions,
  origin: string,
  read: ReadField,
): Promise<number> {
  const request: ApiRequest = buildRequest(findAction("post", "get"), read, "UTC");
  const { body } = await send(context, optionsFor(origin, request), true);
  return (body as { revision: number }).revision;
}

function asObject(result: unknown): IDataObject {
  const isObject = result && typeof result === "object" && !Array.isArray(result);
  return (isObject ? result : { value: result ?? null }) as IDataObject;
}
