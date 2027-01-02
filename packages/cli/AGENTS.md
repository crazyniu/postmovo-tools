# Rules for agents that use the postmovo command

`postmovo` writes, checks, schedules and publishes posts. Look a command up with `postmovo <command> --help`; the [reference](https://postmovo.com/docs/automate/cli/reference) lists them all.

## Before you begin

- `postmovo auth status` tells whether somebody is signed in, `postmovo doctor` what is set on this computer. A person signs in with `postmovo auth login`. Never ask them for the key in a chat.
- `postmovo workspace list`, then `--workspace <name or ID>` with each command.
- `postmovo account list` names the channels. In `--accounts` use the ID, the slug, `network:@user`, or the network alone when it has one channel.

## Rules

- **Add `--json`** and read that. The answer goes to standard output, a failure to standard error as `{"error": {"message", "status", "code", "issues", "retryable", "request_id"}}`.
- **Exit code 0** means that it worked, 1 that it did not. `post wait` also ends with 1 when a channel failed.
- **`post create` without `--schedule` saves a draft.** `--schedule`, `post schedule`, `post queue` and `post publish-now` send it out. Use them only when a person has asked for it.
- **Check first:** `postmovo post validate <post-id>`.
- **`--yes` answers every question**, also those that delete. Use it only for what a person has agreed to.
- **Repeat a create only with its name.** Give `--request-id` from the start. When a create breaks off, the error names the ID to repeat it with; then no second post is made. Run other changes again only when `retryable` is `true`.
- **Repair one channel at a time:** `postmovo post view <post-id>`, then `postmovo post retry <post-id> <account>`. Never publish the whole post again.
- **`post delete` leaves what is published on the networks.** `post unpublish` takes it off and cannot be undone. `post edit-published` changes the text of what is out, on networks that allow it.

## A whole run

```sh
postmovo post create --content "We are live." --accounts x,linkedin --request-id launch-2027 --json
postmovo post validate <post-id> --json
postmovo post publish-now <post-id> --json
postmovo post wait <post-id> --timeout 5m --json
```
