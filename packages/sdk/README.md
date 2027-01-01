# @postmovo/sdk

Write, schedule and publish social posts from TypeScript and JavaScript, through the API of [PostMovo](https://postmovo.com).

It runs on Node.js 20 and later, on Bun and on Workers. It installs nothing else.

```bash
npm install @postmovo/sdk
```

Make an API key in PostMovo under **API keys** and put it where your program finds it:

| Variable                | Holds                                                     |
| ----------------------- | --------------------------------------------------------- |
| `POSTMOVO_TOKEN`        | the API key                                               |
| `POSTMOVO_WORKSPACE_ID` | the workspace that `client.workspaceId()` answers with    |
| `POSTMOVO_URL`          | the address of your own server; without it the hosted one |

The same can be given to the constructor as `token`, `workspaceId` and `baseUrl`. A key never belongs into a browser.

## The first post

```ts
import { PostMovo } from "@postmovo/sdk";

const client = new PostMovo();
const workspace_id = client.workspaceId();
const accounts = await client.accounts.list(workspace_id);

const post = await client.posts.create({
  workspace_id,
  title: "Launch",
  content_profile: "short_text",
  source_text: "We are live.",
  social_account_ids: accounts.map(({ id }) => id),
});
await client.posts.validate(post.id, { throwOnInvalid: true });
await client.posts.publishNow(post.id, post.revision);

const done = await client.posts.wait(post.id);
console.log(done.status);
```

`create` only saves a draft. To send it later, give `scheduled_at` to `create` and call `schedule` in place of `publishNow`.

## Another text for one channel

A variant is one channel's version. What it leaves out comes from the post.

```ts
await client.posts.create({
  workspace_id,
  title: "Launch",
  content_profile: "short_text",
  source_text: "We are live. Read the whole story on our blog.",
  renditions: [
    { social_account_id: "acc_linkedin" },
    { social_account_id: "acc_x", body: "We are live." },
  ],
});
```

What each network takes and which settings it has: [media limits](https://postmovo.com/docs/guides/media-limits) and [API reference](https://postmovo.com/docs/api-reference).

## Pictures and videos

```ts
import { readFile } from "node:fs/promises";

const picture = await client.media.upload({
  workspaceId: workspace_id,
  file: await readFile("kite.jpg"),
  filename: "kite.jpg",
  mimeType: "image/jpeg",
  altText: "A red kite over the sea",
});
await client.posts.create({
  workspace_id,
  title: "Kite",
  content_profile: "image_post",
  source_text: "Look up.",
  social_account_ids: ["acc_instagram"],
  media: [{ media_id: picture.id }],
});
```

`upload` answers when the file can be used. Large files go up in parts; `onProgress` tells how far it is and `signal` stops it.

## Short links with clicks

```ts
const [link] = await client.links.create(workspace_id, "launch-2027", [
  { destination: "https://example.org/launch", campaign: "launch" },
]);
const report = await client.links.report(workspace_id, { link_id: link?.id, days: 30 });
```

The second value names your request. The same name with the same links returns the first result instead of making new ones.

## Errors

Every failure is a `PostMovoError`. `code` says what happened, `disposition` what your program may do next, `details` holds the server's answer.

| `code`                         | Meaning                                          | Next                                                               |
| ------------------------------ | ------------------------------------------------ | ------------------------------------------------------------------ |
| `missing_config`               | key, workspace or address is missing or unusable | correct the settings                                               |
| `unauthorized`                 | the key is not valid any more                    | make a new one                                                     |
| `payment_required`             | the plan does not include this                   | a person decides                                                   |
| `forbidden`, `not_found`       | the key may not do this, or the thing is gone    | stop                                                               |
| `conflict`                     | the post was changed after you read it           | read it again, then decide                                         |
| `validation`                   | the request or the post is not right             | read `message` and `details`                                       |
| `rate_limited`                 | too many requests                                | wait `retryAfterMs`                                                |
| `server`, `network`, `timeout` | no usable answer                                 | repeat a read after a pause; before repeating a change, look it up |
| `operation_failed`             | a job ended with a failure                       | look at the post                                                   |
| `ambiguous`                    | nobody knows whether it worked                   | look at the post, do not send it again                             |

A `GET` is repeated once by itself when the server is busy. Nothing else ever is.

## When one channel fails

A post can succeed on one channel and fail on another. `summarizePost` says what became of each:

```ts
import { summarizePost } from "@postmovo/sdk";

const result = summarizePost(await client.posts.get(post.id));
for (const { platform, state, errorMessage } of result.outcomes) {
  console.log(platform, state, errorMessage ?? "");
}
if (result.outcomes.some(({ retryable }) => retryable)) await client.posts.retryFailed(post.id);
```

`retryFailed` touches only the channels where the post failed. `unknown` means that the network has not said what became of it: wait, never publish again.

## Tests without a server

```ts
import { MockPostMovo } from "@postmovo/sdk/testing";

const mock = new MockPostMovo("mixed-success-failure");
```

It has the same `posts` and `jobs` in memory, without a network or a clock. Its scenarios also show slow networks, limits, a lost sign-in and an uncertain result; `history()` lists every call.

## More

[Guide](https://postmovo.com/docs/automate/sdk) · [All resources](https://postmovo.com/docs/automate/sdk/resources) · [API reference](https://postmovo.com/docs/api-reference) · [Rules for coding agents](./AGENTS.md)

MIT. See [LICENSE](./LICENSE).
