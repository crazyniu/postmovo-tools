# Changes

## 1.2.5

- `posts.list` takes `account_ids` and `tag_ids`.
- An upload that breaks off, or is stopped, gives its room back.
- The types know notes about people, translations of comments and what can be changed on a published post.

## 1.2.4

- `media.upload` gives a file the workspace has already with its stored name, alt text and size, not with the ones of the call.
- A change whose answer is lost ends in `ambiguous` with `reconcile-first`, where it was `network`, `timeout` or `server`. Reads, and changes that carry a name of yours, keep these codes.
- `posts.create` takes an `idempotencyKey`. Repeating the call with it returns the same draft.
- `iterateOffsetPages` reads the whole list when `limit` is above 200. It ended after the first page.
- `posts.upsertVariants` takes the variants that are not sent off the post, as it always said.

## 1.2.2

- The types are made from the API's own description, with its explanations as comments.
- The words of `ContentProfile`, `PostStatus`, `PostVariantStatus` and `JobStatus` are typed as the known ones plus any text. A `switch` that ends in `never` needs a default.
- `describeVariant` answers `unknown` with `reconcile-first` for a status this version does not know, instead of throwing.
- `media.upload` calls `onProgress` once with 1 for a file that goes up in one piece.
- `projectAssetId`, `designDocumentId` and `designPageId` in `media.upload` have no effect, because the API does not take them.
- The mock takes over every field given to `posts.update`, and in `processing-then-success` the job, too, waits for `advance()`.
