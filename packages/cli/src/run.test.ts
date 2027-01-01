import { readFileSync } from "node:fs";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { runBinary } from "./run.js";
import { CLI_WRAPPER_VERSION } from "./version.js";

let errors = "";

beforeEach(() => {
  errors = "";
  vi.stubEnv("POSTMOVO_CLI_BIN", process.execPath);
  vi.spyOn(process.stderr, "write").mockImplementation((text) => {
    errors += String(text);
    return true;
  });
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllEnvs();
  process.exitCode = undefined;
});

const script = (text: string) => runBinary("postmovo", ["-e", text]);

describe("the wrapper", () => {
  it("ends with the exit code of the program", async () => {
    await script("process.exit(7)");
    expect(process.exitCode).toBe(7);
    await script("");
    expect(process.exitCode).toBe(0);
    expect(errors).toBe("");
  });

  it("hands on every argument as it is", async () => {
    await runBinary("postmovo", ["-e", "process.exit(process.argv[1] === 'a b' ? 3 : 4)", "a b"]);
    expect(process.exitCode).toBe(3);
  });

  it("ends by the signal that ended the program", async () => {
    const kill = vi.spyOn(process, "kill").mockReturnValue(true);
    await script("process.kill(process.pid, 'SIGTERM'); setInterval(() => {}, 1000)");
    expect(kill).toHaveBeenCalledWith(process.pid, "SIGTERM");
    expect(process.exitCode).toBe(143);
  });

  it("passes a request to stop on and waits for the program's own end", async () => {
    const before = process.listenerCount("SIGTERM");
    const ended = script(
      "process.on('SIGTERM', () => process.exit(5)); process.kill(process.ppid, 0); setInterval(() => {}, 1000)",
    );
    await vi.waitFor(() => expect(process.listenerCount("SIGTERM")).toBe(before + 1));
    await new Promise((resolve) => setTimeout(resolve, 500));
    process.emit("SIGTERM", "SIGTERM");
    await ended;
    expect(process.exitCode).toBe(5);
    expect(process.listenerCount("SIGTERM")).toBe(before);
  });

  it("says in one line what it could not start or fetch", async () => {
    vi.stubEnv("POSTMOVO_CLI_BIN", "/nowhere/postmovo");
    await runBinary("postmovo", []);
    expect(errors).toBe("error: failed to launch /nowhere/postmovo\n");
    expect(process.exitCode).toBe(1);

    errors = "";
    vi.stubEnv("POSTMOVO_CLI_BIN", "");
    vi.stubEnv("POSTMOVO_CLI_TAG", "latest");
    await runBinary("postmovo", []);
    expect(errors).toMatch(/^error: "latest" is not a release\..*\n$/);
    expect(process.exitCode).toBe(1);
  });
});

it("says the version the package has", () => {
  const text = readFileSync(new URL("../package.json", import.meta.url), "utf8");
  expect(CLI_WRAPPER_VERSION).toBe(JSON.parse(text).version);
});
