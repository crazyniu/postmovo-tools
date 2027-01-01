# PostMovo for n8n

A community node for [n8n](https://n8n.io) that drafts, schedules and publishes social posts with [PostMovo](https://postmovo.com).

## Installation

In n8n open **Settings → Community nodes → Install** and enter `@postmovo/n8n-nodes-postmovo`. More ways are in n8n's [guide to community nodes](https://docs.n8n.io/integrations/community-nodes/installation/).

## Credentials

Make an API key in PostMovo under **API keys** and enter it as **PostMovo API**. **Base URL** stays as it is unless you run PostMovo on a server of your own. The key goes only to that address, never to the storage that takes your files.

## Operations

| Resource         | Operations                                                                                                              |
| ---------------- | ----------------------------------------------------------------------------------------------------------------------- |
| Account          | Get Destination Options, Get Many, Get Provider Readiness, Lookup Mentions                                              |
| Channel Group    | Get, Get Many                                                                                                           |
| Job              | Get                                                                                                                     |
| Media            | Get Many, Upload Binary                                                                                                 |
| Post             | Cancel, Create, Get, Get Events, Get Many, Publish Now, Retry Failed Variants, Schedule, Set Variants, Update, Validate |
| Posting Schedule | Get Next Available Slot                                                                                                 |
| Tracked Link     | Create, Get Many, Get QR Code, Get Report, Update                                                                       |
| Workspace        | Get Many                                                                                                                |

**Create** saves a draft and publishes nothing. **Schedule** and **Publish Now** are steps of their own, so a workflow can wait for a person in between.

The node starts nothing by itself. Use n8n's Schedule or Webhook trigger; PostMovo can call a webhook when a post is out or has failed.

## Good to know

- **Repeating is safe.** Operations that change a post, upload a file or make a link carry an `Idempotency-Key`. When n8n tries the same run again, PostMovo answers with what it has already made. For a repetition in another run, put the ID of the event that started it into **Idempotency Key**, and give the same **Expected Revision**.
- **One workspace at a time.** A post is changed only when it is in the chosen workspace, also when the key opens others.
- **Several items.** Each item is a request of its own. With **On Error → Continue** a failed item gives an `error`, and the others go on.
- **Errors** name the status and the `X-Request-ID`. Tell it to support.

## Examples

Import them from `examples/`. Neither publishes anything.

- `list-workspaces.json` shows whether the key works.
- `create-draft.json` saves a draft.

## Compatibility

Node.js 22.22 or later and version 1 of n8n's node API.

## Resources

- [PostMovo and n8n](https://postmovo.com/docs/automate/n8n)
- [API keys](https://postmovo.com/docs/automate/authentication)
- [API reference](https://postmovo.com/docs/api-reference)

MIT. See [LICENSE](./LICENSE).
