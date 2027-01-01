import type { INodeTypeBaseDescription, IVersionedNodeType } from "n8n-workflow";
import { VersionedNodeType } from "n8n-workflow";

import { PostMovoV1 } from "./v1/PostMovoV1.node";

export class PostMovo extends VersionedNodeType {
  constructor() {
    const description: INodeTypeBaseDescription = {
      displayName: "PostMovo",
      name: "postMovo",
      icon: { light: "file:postmovo.svg", dark: "file:postmovo.dark.svg" },
      group: ["output"],
      subtitle: '={{$parameter["resource"] + ": " + $parameter["operation"]}}',
      description: "Plan, schedule and publish posts with PostMovo",
      defaultVersion: 1,
    };
    const nodeVersions: IVersionedNodeType["nodeVersions"] = { 1: new PostMovoV1() };
    super(nodeVersions, description);
  }
}
