# PostMovo tools: agent guide

The command-line tool, the TypeScript SDK and the n8n community node of [PostMovo](https://postmovo.com). They are written in PostMovo's own repository, beside the API they follow, and copied here to be checked, built and published. This repository is public.

## Rules

- Everything is in English and written for the public. No secrets, mail addresses, private remarks or business numbers.
- Do not change copied files here: `apps/`, `packages/` and most of `scripts/` are overwritten by the next copy. A fix goes into PostMovo's repository first. Only `README.md`, this file, the workflows, the root `package.json` and `bun.lock` live here.
- A pull request from outside is reviewed here, applied in PostMovo's repository with its author named, and arrives with the next copy.
- `packages/cli/AGENTS.md` and `packages/sdk/AGENTS.md` are part of the npm packages. They are written for the agents of the people who use them, not for work on this repository.
- Work on a short-lived `<type>/<slug>` branch and open a pull request against `main`; its title follows Conventional Commits.
- The repository stays public and keeps its name and place: npm's trusted publisher and n8n's review are bound to them.

## Commands

| Need                                                  | Command                                           |
| ----------------------------------------------------- | ------------------------------------------------- |
| Contract, types, tests, lint, build, package contents | `bun run check`                                   |
| Command-line tool                                     | `cd apps/cli && go vet ./... && go test ./...`    |
| Every download of the command-line tool               | `scripts/build-cli-release.sh <version> <folder>` |

## Where things are

| Area                | Start at                                                         |
| ------------------- | ---------------------------------------------------------------- |
| Command-line tool   | `apps/cli` (Go), its npm wrapper in `packages/cli`               |
| SDK                 | `packages/sdk`                                                   |
| n8n node            | `packages/n8n-nodes-openpost`                                    |
| Contract of the API | `apps/web/openapi.json`; the node's fields are generated from it |
| Releases            | `.github/workflows/release-packages.yml`                         |

## Releases

A new version number in a `package.json` on `main` publishes that package. Nothing else does, so a copy without a new number is safe to merge. A published version is never replaced: a mistake needs the next number.

## Finish

1. `bun run check` and the Go tests pass.
2. The pull request says what users of the tools notice, what was checked and what was not.
3. After a release, npm shows the new version with its provenance.
