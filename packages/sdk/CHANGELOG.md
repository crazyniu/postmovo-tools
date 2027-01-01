# Changes

## Next version

- The types are made from the API's own description, with its explanations as comments.
- The words of `ContentProfile`, `PostStatus`, `PostVariantStatus` and `JobStatus` are typed as the known ones plus any text. A `switch` that ends in `never` needs a default.
- `describeVariant` answers `unknown` with `reconcile-first` for a status this version does not know, instead of throwing.
- `media.upload` calls `onProgress` once with 1 for a file that goes up in one piece.
- `projectAssetId`, `designDocumentId` and `designPageId` in `media.upload` have no effect, because the API does not take them.
- The mock takes over every field given to `posts.update`, and in `processing-then-success` the job, too, waits for `advance()`.
