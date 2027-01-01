import type { IDataObject, IExecuteFunctions, IHttpRequestMethods } from "n8n-workflow";

import { type ApiAnswer, send } from "./transport";

export interface UploadFile {
  bytes: Buffer;
  name: string;
  type: string;
}

interface Session {
  deduped?: boolean;
  complete_url?: string;
  upload?: { method?: string; url?: string; headers?: Record<string, string> | null };
}

/** The file in a binary property of the item. */
export async function fileOf(
  context: IExecuteFunctions,
  itemIndex: number,
  property: string,
): Promise<UploadFile> {
  const { fileName, mimeType } = context.helpers.assertBinaryData(itemIndex, property);
  return {
    bytes: await context.helpers.getBinaryDataBuffer(itemIndex, property),
    name: fileName || "postmovo-upload",
    type: mimeType || "application/octet-stream",
  };
}

/** Sends the bytes to the address of the session and tells the server that they are there. */
export async function finishUpload(
  context: IExecuteFunctions,
  origin: string,
  answer: ApiAnswer,
  file: UploadFile,
  workspaceId: IDataObject[string],
): Promise<unknown> {
  const session = (answer.body ?? {}) as Session;
  if (session.deduped) return answer.body;
  const { url, method, headers } = session.upload ?? {};
  if (!url || !method) throw new Error("PostMovo named no address for the file");
  const completeUrl = completeAddress(origin, session.complete_url);

  const target = new URL(url, origin);
  const request = {
    method: method as IHttpRequestMethods,
    url: target.toString(),
    headers: { ...headers },
    body: file.bytes,
  };
  if (target.origin === origin) {
    await send(context, request, true);
  } else {
    // Storage of somebody else: the address itself is the permission, our key stays here.
    await context.helpers.httpRequest({ ...request, sendCredentialsOnCrossOriginRedirect: false });
  }
  const body = { workspace_id: workspaceId };
  return (await send(context, { method: "POST", url: completeUrl, body, json: true }, true)).body;
}

/** This address gets the person's key, so it has to be exactly the one we expect. */
function completeAddress(origin: string, address: string | undefined): string {
  const url = address && URL.canParse(address, origin) ? new URL(address, origin) : undefined;
  const isOurs =
    url &&
    url.origin === origin &&
    /^\/api\/v1\/media\/upload-session\/.+\/complete$/.test(url.pathname) &&
    !url.search &&
    !url.hash &&
    !url.username &&
    !url.password;
  if (isOurs) return url.toString();
  throw new Error("PostMovo named an address for the end of the upload that is not its own");
}
