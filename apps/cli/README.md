# PostMovo command line

`postmovo` works with posts, channels, media, the Inbox and numbers from a terminal or a script. `postmovo-mcp` connects AI tools that start a program on your computer. Both are written in Go. Most people install them [with npm or a download](https://postmovo.com/docs/automate/cli).

## Sign in

```sh
postmovo auth login
```

The browser opens, you agree, and the key goes into the keyring of your system. On a server without a browser:

```sh
postmovo auth login --device
printf '%s\n' "$KEY" | postmovo auth login --with-token
```

In CI nothing is stored: set `POSTMOVO_TOKEN` and `POSTMOVO_WORKSPACE`. For a PostMovo of your own add its address: `postmovo auth login https://social.example.com`.

## From a draft to a published post

```sh
postmovo workspace use "My team"
postmovo account list
postmovo post create --content "We are live." --media kite.jpg --media-alt "A red kite" --accounts x,linkedin
postmovo post validate <post-id>
postmovo post schedule <post-id> --at "tomorrow 9am"
```

`post create` saves a draft unless `--schedule` names a time. `--at next-slot` takes the next free time in the queue, `post publish-now` does not wait.

```sh
postmovo post view <post-id>
postmovo post wait <post-id>
postmovo post retry <post-id> x
```

`post view` shows how each channel is doing, `post wait` waits for the result, and `post retry` sends the post again only on the channel you name.

## In scripts

- `--json` prints the answer as JSON, `--quiet` only errors, `--yes` answers every question with yes.
- The exit code is 0 when the command worked and 1 when it did not. Errors go to standard error.
- `--request-id` names a new post, so that running the command again makes no second one.

| Variable                    | Stands for                                  |
| --------------------------- | ------------------------------------------- |
| `POSTMOVO_TOKEN`            | `--token`                                   |
| `POSTMOVO_WORKSPACE`        | `--workspace`                               |
| `POSTMOVO_INSTANCE`         | `--instance`                                |
| `POSTMOVO_PROFILE`          | `--profile`                                 |
| `POSTMOVO_OUTPUT_JSON`      | `--json`                                    |
| `POSTMOVO_QUIET`            | `--quiet`                                   |
| `POSTMOVO_YES`              | `--yes`                                     |
| `POSTMOVO_CONFIG_DIR`       | the folder of the settings                  |
| `POSTMOVO_INSECURE_STORAGE` | keeps the key in a file, not in the keyring |

A flag counts more than its variable, and a variable more than the profile. All commands: `postmovo --help` or the [reference](https://postmovo.com/docs/automate/cli/reference).

## Build

```sh
go build -o postmovo ./cmd/postmovo
go test ./...
```

MIT. See [LICENSE](./LICENSE).
