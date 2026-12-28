# PostMovo tools

[PostMovo](https://postmovo.com) plans, publishes and measures social media posts. This repository holds the tools that work with a PostMovo account from outside the app.

| Tool               | npm package                                                                                  | Source                                                       | Documentation                                 |
| ------------------ | -------------------------------------------------------------------------------------------- | ------------------------------------------------------------ | --------------------------------------------- |
| Command-line tool  | [`postmovo`](https://www.npmjs.com/package/postmovo)                                         | [`apps/cli`](apps/cli), [`packages/cli`](packages/cli)       | [CLI](https://postmovo.com/docs/automate/cli) |
| TypeScript SDK     | [`@postmovo/sdk`](https://www.npmjs.com/package/@postmovo/sdk)                               | [`packages/sdk`](packages/sdk)                               | [SDK](https://postmovo.com/docs/automate/sdk) |
| n8n community node | [`@postmovo/n8n-nodes-postmovo`](https://www.npmjs.com/package/@postmovo/n8n-nodes-postmovo) | [`packages/n8n-nodes-openpost`](packages/n8n-nodes-openpost) | [n8n](https://postmovo.com/docs/automate/n8n) |

`apps/web/openapi.json` is the contract of the PostMovo API that all three follow. The n8n node's fields are generated from it.

## Work on it

You need [Bun](https://bun.sh) 1.4, Node.js 24 and, for the command-line tool, Go 1.27.

```sh
bun install
bun run check                      # SDK, npm wrapper and n8n node: types, tests, lint, build, contents
cd apps/cli && go test ./...       # command-line tool
```

The code is written in PostMovo's own repository and copied here, so a pull request is applied there and arrives with the next copy. Questions and faults: [open an issue](https://github.com/crazyniu/postmovo-tools/issues).

## Releases

A new version number in a `package.json` on `main` starts [the release](.github/workflows/release-packages.yml): it builds the programs of the command-line tool, attaches them with their checksums to a GitHub release, and publishes the packages to npm with a provenance statement.

## License

The three npm packages are under the MIT license. The command-line tool in `apps/cli` is under the [AGPL-3.0](apps/cli/LICENSE); it began as part of [OpenPost](https://github.com/getopenpost/openpost). Each folder has its license text.
