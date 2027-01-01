import type {
  IAuthenticateGeneric,
  ICredentialTestRequest,
  ICredentialType,
  INodeProperties,
} from "n8n-workflow";

export class PostMovoApi implements ICredentialType {
  name = "postMovoApi";

  displayName = "PostMovo API";

  icon = "file:postmovo.svg" as const;

  documentationUrl = "https://postmovo.com/docs/automate/authentication";

  properties: INodeProperties[] = [
    {
      displayName: "Base URL",
      name: "baseUrl",
      type: "string",
      default: "https://api.postmovo.com",
      required: true,
      description: "Address of the PostMovo server, without a path such as /v1",
    },
    {
      displayName: "API Token",
      name: "apiToken",
      type: "string",
      typeOptions: { password: true },
      default: "",
      required: true,
      description: "An API key from the page API keys in PostMovo",
    },
  ];

  authenticate: IAuthenticateGeneric = {
    type: "generic",
    properties: { headers: { Authorization: "=Bearer {{$credentials.apiToken}}" } },
  };

  test: ICredentialTestRequest = {
    request: {
      baseURL: '={{$credentials.baseUrl.trim().replace(new RegExp("/+$"), "")}}',
      url: "/api/v1/workspaces",
    },
  };

  httpRequestNode = {
    name: "PostMovo",
    docsUrl: "https://postmovo.com/docs/automate/authentication",
    apiBaseUrl: "https://api.postmovo.com/v1",
  };
}
