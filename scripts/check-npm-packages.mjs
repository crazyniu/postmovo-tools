#!/usr/bin/env node
// Looks at the npm packages as they would be published, after they were built.
//   check-npm-packages.mjs [sdk] [cli] [n8n]     without a name: all three
import { execFileSync } from "node:child_process";
import { readFileSync, statSync } from "node:fs";
import { createRequire } from "node:module";
import { basename, join, posix } from "node:path";
import { fileURLToPath } from "node:url";

import { parseNpmPackResult } from "./npm-registry.mjs";

const REPOSITORY = "git+https://github.com/crazyniu/postmovo-tools.git";
const NODE_TYPE = "@postmovo/n8n-nodes-postmovo.postMovo";
const ALWAYS = ["README.md", "LICENSE", "package.json"];

/** A name in `may` that ends in a slash stands for everything below that folder. */
const PACKAGES = {
  sdk: {
    folder: "packages/sdk",
    name: "@postmovo/sdk",
    may: ["dist/", "AGENTS.md"],
    must: [],
  },
  cli: {
    folder: "packages/cli",
    name: "postmovo",
    may: ["dist/", "bin/", "AGENTS.md"],
    must: ["bin/postmovo.js", "bin/postmovo-mcp.js"],
    more: programFaults,
  },
  n8n: {
    folder: "packages/n8n-nodes-postmovo",
    name: "@postmovo/n8n-nodes-postmovo",
    may: ["dist/", "icons/", "examples/"],
    must: ["examples/create-draft.json", "examples/list-workspaces.json"],
    more: (...given) => [
      ...peerFaults(...given),
      ...nodeFaults(...given),
      ...exampleFaults(...given),
    ],
  },
};

const root = fileURLToPath(new URL("..", import.meta.url));

function faultsOf({ folder, name, may, must, more }) {
  const at = join(root, folder);
  const manifest = readJson(join(at, "package.json"));
  const faults = manifestFaults(manifest, name);
  const packed = packedFiles(at, manifest.name);

  const allowed = [...ALWAYS, ...may];
  for (const file of packed) {
    if (
      !allowed.some((entry) => file === entry || (entry.endsWith("/") && file.startsWith(entry)))
    ) {
      faults.push(`${file} does not belong into the package`);
    }
    if (/\.test\./.test(file) || file.startsWith("dist/test/")) faults.push(`${file} is a test`);
  }
  for (const file of new Set([...ALWAYS, ...must, ...targetsOf(manifest)])) {
    if (!packed.includes(file)) faults.push(`${file} is missing${built(file)}`);
  }
  return [...faults, ...(more?.({ at, manifest, packed }) ?? [])];
}

const built = (file) => (file.startsWith("dist/") ? ", was the package built?" : "");
const readJson = (file) => JSON.parse(readFileSync(file, "utf8"));

function manifestFaults(manifest, name) {
  const faults = [];
  if (manifest.name !== name) faults.push(`the name is ${manifest.name}, not ${name}`);
  if (!/^\d+\.\d+\.\d+$/.test(manifest.version ?? "")) {
    faults.push(`the version ${manifest.version} is not three numbers`);
  }
  // npm refuses the proof of origin when this is not the repository that publishes.
  if (manifest.repository?.url !== REPOSITORY) faults.push(`the repository is not ${REPOSITORY}`);
  for (const kind of ["dependencies", "optionalDependencies"]) {
    const names = Object.keys(manifest[kind] ?? {});
    if (names.length > 0) faults.push(`it has ${kind}: ${names.join(", ")}`);
  }
  return faults;
}

function packedFiles(at, name) {
  const output = execFileSync("npm", ["pack", "--dry-run", "--ignore-scripts", "--json"], {
    cwd: at,
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
  });
  return parseNpmPackResult(output, name).files.map(({ path }) => path);
}

/** Every file of the package that its package.json points to. */
function targetsOf({ main, types, exports, bin, n8n }) {
  const paths = (value) => {
    if (typeof value === "string") return [value];
    return value && typeof value === "object" ? Object.values(value).flatMap(paths) : [];
  };
  return [main, types, exports, bin, n8n?.nodes, n8n?.credentials]
    .flatMap(paths)
    .map((path) => posix.normalize(path));
}

function programFaults({ at, manifest, packed }) {
  const faults = [];
  for (const program of ["postmovo", "postmovo-mcp"]) {
    const file = manifest.bin?.[program];
    if (!file) faults.push(`the program ${program} is not in "bin"`);
    else if (packed.includes(posix.normalize(file)) && !(statSync(join(at, file)).mode & 0o111)) {
      faults.push(`${file} is not executable`);
    }
  }
  return faults;
}

function peerFaults({ manifest }) {
  const peers = Object.keys(manifest.peerDependencies ?? {});
  if (peers.join() === "n8n-workflow") return [];
  return [`its peer dependencies are ${peers.join(", ") || "none"}, not n8n-workflow alone`];
}

function nodeFaults({ at, manifest, packed }) {
  const files = (manifest.n8n?.nodes ?? []).filter((file) =>
    packed.includes(posix.normalize(file)),
  );
  if (!manifest.n8n?.nodes?.length) return ["it names no node for n8n"];
  return files.flatMap((file) => {
    let description;
    try {
      // n8n looks for the class that has the name of the file.
      const Node = createRequire(import.meta.url)(join(at, file))[basename(file, ".node.js")];
      ({ description } = new Node());
    } catch (error) {
      return [`${file} cannot be loaded: ${String(error?.message ?? error).split("\n")[0]}`];
    }
    const wanted = { name: "postMovo", displayName: "PostMovo", defaultVersion: 1 };
    return Object.entries(wanted)
      .filter(([key, value]) => description?.[key] !== value)
      .map(([key, value]) => `${file} has the ${key} ${description?.[key]}, not ${value}`);
  });
}

function exampleFaults({ at, packed }) {
  const examples = packed.filter((file) => /^examples\/.*\.json$/.test(file));
  return examples.flatMap((file) => {
    let workflow;
    try {
      workflow = readJson(join(at, file));
    } catch {
      return [`${file} is not JSON`];
    }
    const types = (workflow.nodes ?? []).map(({ type }) => type);
    return [
      ...(workflow.active === false ? [] : [`${file} is active`]),
      ...(types.includes("n8n-nodes-base.manualTrigger") ? [] : [`${file} has no manual trigger`]),
      ...(types.includes(NODE_TYPE) ? [] : [`${file} has no node ${NODE_TYPE}`]),
    ];
  });
}

const asked = process.argv.slice(2);
const unknown = asked.filter((name) => !Object.hasOwn(PACKAGES, name));
if (unknown.length > 0) {
  console.error(
    `Unknown package ${unknown.join(", ")}. There are: ${Object.keys(PACKAGES).join(", ")}`,
  );
  process.exit(1);
}
for (const name of asked.length > 0 ? asked : Object.keys(PACKAGES)) {
  let faults;
  try {
    faults = faultsOf(PACKAGES[name]);
  } catch (error) {
    faults = [`it cannot be read: ${error.stderr?.trim() || error.message}`];
  }
  for (const fault of faults) console.error(`${name}: ${fault}`);
  if (faults.length > 0) process.exitCode = 1;
  else console.log(`${name}: ready to be published`);
}
