import type { Job } from "../api.generated.js";
import { type HttpClient, segment } from "../client.js";
import { PostMovoError } from "../errors.js";
import type { ListJobsQuery } from "../types.js";
import { waitForStatus, type WaitOptions } from "../waiting.js";

export class Jobs {
  readonly #http: HttpClient;

  constructor(http: HttpClient) {
    this.#http = http;
  }

  async list(query: ListJobsQuery = {}): Promise<Job[]> {
    return (await this.#http.get<Job[] | null>("/jobs", { query })) ?? [];
  }

  async get(id: string): Promise<Job> {
    return this.#http.get(`/jobs/${segment(id)}`);
  }

  /** Reads the job until it is `completed`. A failed job throws `operation_failed`. */
  async wait(id: string, options?: WaitOptions): Promise<Job> {
    return waitForJob(() => this.get(id), options);
  }
}

export async function waitForJob(read: () => Promise<Job>, options?: WaitOptions): Promise<Job> {
  const job = await waitForStatus(read, ["completed", "failed"], options);
  if (job.status !== "failed") return job;
  throw new PostMovoError(`Job ${job.id} failed: ${job.last_error || "no reason given"}`, {
    code: "operation_failed",
    details: job,
  });
}
