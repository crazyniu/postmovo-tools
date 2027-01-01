# Rules for programs that use @postmovo/sdk

What an agent has to know before it writes code with this package. Examples: [README](./README.md).

- **Creating never publishes.** `posts.create` saves a draft. Only `posts.schedule` and `posts.publishNow` send something out. Call them only when a person has asked for that.
- **Pass on the revision you read last.** `update`, `schedule`, `publishNow`, `cancel`, `remove`, `upsertVariants` and `deleteVariant` need it, and every change raises it. After a `conflict` read the post again and look at what changed; never raise the number yourself.
- **Check first.** `posts.validate` tells what a network would refuse. With `throwOnInvalid` it ends in a `validation` error.
- **Only a `GET` is repeated by itself.** A change whose answer is lost ends in `ambiguous`: find out what happened before you send it again, with `posts.get`, `posts.list` or `posts.events`.
- **Repeat with the same name.** `posts.create` takes an `idempotencyKey`, `links.create` a `requestId` and `inbox.act` a `client_operation_id`. Make it once, keep it, and use it again for the same request. With a name, a lost answer is `network`, `timeout` or `server`, and sending it again is safe.
- **Never publish again to repair a failure.** `posts.retryFailed` sends only where it failed, `posts.retryVariant` for one channel. An outcome with the state `unknown` is not a failure: wait.
- **A finished job is not a published post.** Read the post and use `summarizePost`; each channel has its own result.
- **`upsertVariants` replaces all variants.** Send every one that shall stay. `links.update` clears what you leave out.
- **Follow `disposition`, not the message.** `never`: stop. `after-delay`: wait, `retryAfterMs` if it is there. `after-reconnect`: a person has to act. `reconcile-first`: read the state first.
- **Unknown words may come.** New networks and states can appear in `platform` and `status`; do not throw because of one.
- **Keep the key out of code, logs and browsers.** It is sent only to the address of the client. `allowInsecureHttp` is for a server in one's own network.
- **Test with `MockPostMovo`** from `@postmovo/sdk/testing`, never with real channels.
