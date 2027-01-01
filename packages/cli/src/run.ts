import { spawn } from "node:child_process";
import { constants } from "node:os";
import { installedProgram } from "./install.js";
import type { Program } from "./release.js";

/**
 * Runs the program with these arguments in the person's terminal and ends as it ended:
 * with its exit code, or by the same signal.
 */
export async function runBinary(program: Program, args: readonly string[]): Promise<void> {
  let file: string;
  try {
    file = await installedProgram(program);
  } catch (error) {
    return giveUp(error instanceof Error ? error.message : String(error));
  }
  const end = await run(file, args);
  if (end === undefined) return giveUp(`failed to launch ${file}`);
  if (end.signal === null) {
    process.exitCode = end.code ?? 1;
    return;
  }
  // For a signal that does not end us.
  process.exitCode = 128 + constants.signals[end.signal];
  process.kill(process.pid, end.signal);
}

interface End {
  code: number | null;
  signal: NodeJS.Signals | null;
}

function run(file: string, args: readonly string[]): Promise<End | undefined> {
  return new Promise((resolve) => {
    const child = spawn(file, args, { stdio: "inherit" });
    // The program decides what a signal means, so we stay until it has ended. A terminal
    // sends Ctrl-C to both of us; what is sent to us alone is passed on.
    const stay = () => undefined;
    const pass = (signal: NodeJS.Signals) => void child.kill(signal);
    process.on("SIGINT", stay).on("SIGTERM", pass).on("SIGHUP", pass);
    const finish = (end?: End) => {
      process.off("SIGINT", stay).off("SIGTERM", pass).off("SIGHUP", pass);
      resolve(end);
    };
    child.once("error", () => finish());
    child.once("close", (code, signal) => finish({ code, signal }));
  });
}

function giveUp(message: string): void {
  process.stderr.write(`error: ${message}\n`);
  process.exitCode = 1;
}
