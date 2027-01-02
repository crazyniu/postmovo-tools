import type {
  IDataObject,
  IExecuteFunctions,
  INodeExecutionData,
  INodeType,
  INodeTypeDescription,
  NodeApiError,
} from "n8n-workflow";
import { NodeConnectionTypes, NodeOperationError } from "n8n-workflow";

import { idempotencyKey, revisionsOf, runName } from "./actions/idempotency";
import { buildRequest, picked, type ReadField } from "./actions/request";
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
  const changesPost = action.keyed && action.fields.some(({ name }) => name === "postId");
  const post = changesPost ? await chosenPost(context, origin, read) : undefined;
  const revisions = revisionsOf(context);
  // A person's own key may come again for another workspace or another action.
  const sent = JSON.stringify([picked(read("workspaceId", "")), resource, action.operation, key]);
  if (body && post && "expected_revision" in body) {
    body.expected_revision ||= revisions[sent] ??= post.revision;
  }
  if (resource === "trackedLink" && action.operation === "create") {
    request.body = { request_id: key, links: [body as IDataObject] };
  }

  const options = optionsFor(origin, request, key);
  if (action.pages && read("returnAll", false)) return allResults(context, action, options);
  const mayRepeat = action.method === "GET" || Boolean(action.keyed ?? action.harmless);
  const answer = await send(context, options, mayRepeat).catch((error: NodeApiError) => {
    // Somebody changed the post in between, so the next try has to read it anew.
    if (error.httpCode === "409") delete revisions[sent];
    throw error;
  });
  if (file) return [await finishUpload(context, origin, answer, file, body?.workspace_id)];
  return resultsIn(action, answer.body);
}

/** The post that is about to change. A key may open more workspaces than the chosen one. */
async function chosenPost(
  context: IExecuteFunctions,
  origin: string,
  read: ReadField,
): Promise<{ revision: number }> {
  const request = buildRequest(findAction("post", "get"), read, "UTC");
  const { body } = await send(context, optionsFor(origin, request), true);
  const post = body as { revision: number; workspace_id: string };
  if (post.workspace_id === picked(read("workspaceId", ""))) return post;
  const wrong = "This post is in another workspace than the one chosen";
  throw new NodeOperationError(context.getNode(), wrong);
}

function asObject(result: unknown): IDataObject {
  const isObject = result && typeof result === "object" && !Array.isArray(result);
  return (isObject ? result : { value: result ?? null }) as IDataObject;
}
