# Changes

## 1.2.7

- `automation` lists, makes, changes and deletes the automations of a workspace.
- `inbox note` keeps a note about the person behind a comment.
- `post edit-published --title` changes the title of a post on its network, where the network can.
- `post list` takes `--accounts` and `--tags`.
- `postmovo-mcp` speaks the protocol version `2026-07-28` as well.
- An upload that breaks off gives its room back.

## 1.2.6

- `POSTMOVO_CLI_ALLOW_UNVERIFIED` is gone. Every release has a checksum, and a file without one is not installed.
- An environment variable that is empty counts as missing.
