# postmovo

Run the PostMovo CLI and MCP proxy without installing Go or downloading release archives by hand. The `postmovo` and `postmovo-mcp` commands run the finished program from postmovo.com, whose checksum they verify, with your arguments.

```bash
npm install -g postmovo
postmovo --help
postmovo auth login
postmovo post create --help
```

`postmovo-mcp` exposes the same release's MCP proxy for agents and coding tools.

## Where the program comes from

1. `POSTMOVO_CLI_BIN` (or `POSTMOVO_MCP_BIN` for the proxy) names a program of your own. It is run as it is, and nothing is downloaded.
2. Otherwise the package downloads `postmovo-<os>-<arch>` of its release from `https://postmovo.com/downloads/<tag>/`, compares it with the published `.sha256` file and keeps it in `~/.cache/postmovo/cli/<tag>/`.
3. Every later start compares the kept file with its checksum before running it. A changed, replaced or linked file is downloaded again.
4. The program uses your terminal directly, so sign-in and prompts work as usual. Its exit code is passed on.

There are programs for `linux-x64`, `linux-arm64`, `darwin-arm64`, `darwin-x64` and `win32-x64`.

## Environment

| Variable           | Effect                                                    |
| ------------------ | --------------------------------------------------------- |
| `POSTMOVO_CLI_TAG` | Release to run (default: the one named in `package.json`) |
| `POSTMOVO_CLI_DIR` | Folder the programs are kept in                           |
| `POSTMOVO_CLI_BIN` | Path of your own `postmovo`, nothing is downloaded        |
| `POSTMOVO_MCP_BIN` | Path of your own `postmovo-mcp`, nothing is downloaded    |

A file without a checksum, or with another one, is never installed.

## Versioning

The npm package and the binaries share one version. `postmovo.releaseTag` in `package.json` names the release it downloads; `postmovo version` reports the installed binary's version.

## License

MIT. See [LICENSE](./LICENSE).
