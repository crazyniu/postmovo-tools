import { readFileSync } from "node:fs";
import { homedir } from "node:os";
import path from "node:path";

export type Program = "postmovo" | "postmovo-mcp";

const DOWNLOADS = "https://postmovo.com/downloads";
const HELP = "https://postmovo.com/docs/automate/cli";

// Node's name of a system and the one our releases use.
const SYSTEMS: Record<string, string> = {
  "linux-x64": "linux-amd64",
  "linux-arm64": "linux-arm64",
  "darwin-arm64": "darwin-arm64",
  "darwin-x64": "darwin-amd64",
  "win32-x64": "windows-amd64.exe",
};

const OWN_PROGRAM: Record<Program, string> = {
  postmovo: "POSTMOVO_CLI_BIN",
  "postmovo-mcp": "POSTMOVO_MCP_BIN",
};

export interface ReleaseFile {
  name: string;
  url: string;
  /** Where the checked file is kept. */
  path: string;
}

/** An environment variable that is empty counts as missing. */
const setting = (name: string): string | undefined => process.env[name] || undefined;

/** The program the person named themselves. It is run as it is. */
export function ownProgram(program: Program): string | undefined {
  return setting(OWN_PROGRAM[program]);
}

export function releaseFile(program: Program): ReleaseFile {
  const name = fileName(program, process.platform, process.arch);
  const tag = releaseTag();
  const root = setting("POSTMOVO_CLI_DIR") ?? path.join(homedir(), ".cache", "postmovo", "cli");
  return { name, url: `${DOWNLOADS}/${tag}/${name}`, path: path.resolve(root, tag, name) };
}

export function fileName(program: Program, platform: string, arch: string): string {
  const system = SYSTEMS[`${platform}-${arch}`];
  if (system) return `${program}-${system}`;
  const known = Object.keys(SYSTEMS).join(", ");
  throw new Error(`there is no ${program} for ${platform}-${arch}, only for ${known}. See ${HELP}`);
}

/** The tag becomes part of an address and of a path, so only one form of it is taken. */
function releaseTag(): string {
  const tag = setting("POSTMOVO_CLI_TAG") ?? pinnedTag();
  if (/^cli-v\d+\.\d+\.\d+$/.test(tag)) return tag;
  throw new Error(`"${tag}" is not a release. Set POSTMOVO_CLI_TAG to one such as cli-v1.2.3.`);
}

function pinnedTag(): string {
  const text = readFileSync(new URL("../package.json", import.meta.url), "utf8");
  return (JSON.parse(text) as { postmovo: { releaseTag: string } }).postmovo.releaseTag;
}
