import type {
  CreatePostInput,
  Job,
  Post,
  PostAction,
  PostEvent,
  PostSegment,
  PostValidation,
  PostVariant,
  PostVariantInput,
  UpdatePostInput,
} from "../api.generated.js";
import { PostMovoError } from "../errors.js";
import { type Jobs, waitForJob } from "../resources/jobs.js";
import { type CreatePostOptions, FINAL_POST_STATUSES, type Posts } from "../resources/posts.js";
import type { ListJobsQuery, ListPostsQuery } from "../types.js";
import { waitForStatus, type WaitOptions } from "../waiting.js";

/** What happens when a post is published. */
export type MockScenario =
  | "immediate-success"
  | "processing-then-success"
  | "mixed-success-failure"
  | "rate-limited"
  | "reconnect-required"
  | "ambiguous-accept";

export interface MockHistoryEntry {
  /** 1 for the first operation. */
  sequence: number;
  /** Such as `posts.create`. A refused operation is listed too. */
  operation: string;
  postId?: string;
}

const NOW = "2026-01-01T00:00:00.000Z";
const NETWORK = "mock";
const ACCOUNT = "acc_mock";

const REFUSALS: Partial<Record<MockScenario, () => PostMovoError>> = {
  "rate-limited": () =>
    new PostMovoError("Too many requests.", { status: 429, retryAfterMs: 1_000 }),
  "reconnect-required": () => new PostMovoError("Connect the account again.", { status: 401 }),
  "ambiguous-accept": () =>
    new PostMovoError("The network did not say whether it took the post.", { code: "ambiguous" }),
};

interface StoredPost {
  post: Post;
  /** What was asked for each destination, without what it takes from the post. */
  variants: PostVariantInput[];
  events: PostEvent[];
}

type Authored = Omit<UpdatePostInput, "expected_revision"> &
  Pick<Partial<CreatePostInput>, "media">;

/** `force` changes the post whatever its revision is. Only the mock knows it. */
type MockUpdate = Omit<UpdatePostInput, "expected_revision"> & {
  expected_revision?: number;
  force?: boolean;
};

interface StoredJob {
  job: Job;
  workspaceId: string;
}

/** Everything the mock remembers. */
class MockState {
  scenario: MockScenario;
  posts = new Map<string, StoredPost>();
  jobs = new Map<string, StoredJob>();
  /** The posts that were made with an idempotency key. */
  named = new Map<string, string>();
  history: MockHistoryEntry[] = [];
  #posts = 0;
  #events = 0;
  #jobs = 0;

  constructor(scenario: MockScenario) {
    this.scenario = scenario;
  }

  clear(): void {
    this.posts.clear();
    this.jobs.clear();
    this.named.clear();
    this.history = [];
    this.#posts = 0;
    this.#events = 0;
    this.#jobs = 0;
  }

  nextPostId(): string {
    this.#posts += 1;
    return `pub-${this.#posts}`;
  }

  note(operation: string, postId?: string): void {
    const sequence = this.history.length + 1;
    this.history.push({ sequence, operation, ...(postId === undefined ? {} : { postId }) });
  }

  find(id: string): StoredPost {
    const stored = this.posts.get(id);
    if (stored) return stored;
    throw new PostMovoError(`There is no post ${id}.`, { status: 404 });
  }

  /** The post, when the caller knows its latest revision. */
  findAt(id: string, revision: number | undefined): StoredPost {
    const stored = this.find(id);
    if (stored.post.revision === revision) return stored;
    throw new PostMovoError(`The post is at revision ${stored.post.revision}, not ${revision}.`, {
      status: 409,
    });
  }

  /** Notes a change that the caller made. */
  changed(stored: StoredPost, type: string, jobId?: string): PostAction {
    const { post } = stored;
    post.revision += 1;
    this.record(stored, type);
    return {
      message: `Post ${type}`,
      publication_id: post.id,
      revision: post.revision,
      ...(jobId === undefined ? {} : { job_id: jobId }),
    };
  }

  record({ post, events }: StoredPost, type: string): void {
    this.#events += 1;
    events.unshift({
      id: `evt-${this.#events}`,
      type,
      summary: `Post ${type}`,
      status: post.status,
      actor: { kind: "automation" },
      publication_id: post.id,
      workspace_id: post.workspace_id,
      revision: post.revision,
      created_at: NOW,
      superseded: false,
    });
  }

  addJob(post: Post, status: Job["status"], fields: Partial<Job> = {}): string {
    this.#jobs += 1;
    const id = `job-${this.#jobs}`;
    const job: Job = {
      id,
      type: "publish",
      status,
      attempts: status === "pending" ? 0 : 1,
      max_attempts: 3,
      publication_id: post.id,
      created_at: NOW,
      run_at: NOW,
      ...fields,
    };
    this.jobs.set(id, { job, workspaceId: post.workspace_id });
    return id;
  }

  /** The jobs of a post that are not over. */
  openJobs(postId: string): Job[] {
    return [...this.jobs.values()]
      .map(({ job }) => job)
      .filter((job) => job.publication_id === postId)
      .filter(({ status }) => status === "pending" || status === "processing");
  }
}

/** Stands in for `posts` of the real client. */
export class MockPosts implements Pick<
  Posts,
  | "list"
  | "get"
  | "create"
  | "update"
  | "remove"
  | "validate"
  | "schedule"
  | "publishNow"
  | "cancel"
  | "retryFailed"
  | "events"
  | "upsertVariants"
  | "wait"
> {
  readonly #state: MockState;

  constructor(state: MockState) {
    this.#state = state;
  }

  async list(query: ListPostsQuery): Promise<Post[]> {
    this.#state.note("posts.list");
    const found = [...this.#state.posts.values()].map(({ post }) => post);
    return copy(page(found.filter((post) => matches(post, query)).reverse(), query));
  }

  async get(id: string): Promise<Post> {
    this.#state.note("posts.get", id);
    return copy(this.#state.find(id).post);
  }

  async create(input: CreatePostInput, options: CreatePostOptions = {}): Promise<Post> {
    const key = options.idempotencyKey?.trim();
    const known = key && this.#state.named.get(key);
    if (known) {
      this.#state.note("posts.create", known);
      return copy(this.#state.find(known).post);
    }
    const id = this.#state.nextPostId();
    if (key) this.#state.named.set(key, id);
    this.#state.note("posts.create", id);
    const accounts = input.social_account_ids?.length ? input.social_account_ids : [ACCOUNT];
    const variants = input.renditions?.length
      ? input.renditions
      : accounts.map((account) => ({ social_account_id: account }));
    const post: Post = {
      id,
      workspace_id: input.workspace_id,
      title: input.title,
      source_text: input.source_text,
      content_profile: input.content_profile,
      creation_preset: "post",
      creation_source: "sdk",
      intent: "post",
      status: "draft",
      revision: 1,
      metadata: {},
      media: [],
      segments: [],
      renditions: [],
      random_delay_inherited: true,
      random_delay_minutes: 0,
      created_by: "mock",
      created_at: NOW,
      updated_at: NOW,
    };
    const stored: StoredPost = { post, variants: copy(variants), events: [] };
    author(stored, input);
    this.#state.posts.set(id, stored);
    this.#state.record(stored, "created");
    return copy(post);
  }

  async update(id: string, input: MockUpdate): Promise<Post> {
    this.#state.note("posts.update", id);
    const stored = input.force
      ? this.#state.find(id)
      : this.#state.findAt(id, input.expected_revision);
    if (input.renditions) stored.variants = copy(input.renditions);
    author(stored, input);
    this.#state.changed(stored, "updated");
    return copy(stored.post);
  }

  async remove(id: string, revision: number): Promise<PostAction> {
    this.#state.note("posts.remove", id);
    this.#state.findAt(id, revision);
    this.#state.posts.delete(id);
    return { message: "Post deleted", publication_id: id };
  }

  async validate(id: string): Promise<PostValidation> {
    this.#state.note("posts.validate", id);
    this.#state.find(id);
    return { valid: true, issues: [] };
  }

  async schedule(id: string, revision: number): Promise<PostAction> {
    this.#state.note("posts.schedule", id);
    const stored = this.#state.findAt(id, revision);
    setStatus(stored.post, "scheduled");
    const time = stored.post.scheduled_at;
    const job = this.#state.addJob(stored.post, "pending", time ? { run_at: time } : {});
    return this.#state.changed(stored, "scheduled", job);
  }

  async publishNow(id: string, revision: number): Promise<PostAction> {
    this.#state.note("posts.publishNow", id);
    const stored = this.#state.findAt(id, revision);
    const { scenario } = this.#state;
    const refusal = REFUSALS[scenario]?.();
    if (refusal) throw refusal;
    const { post } = stored;
    if (scenario === "processing-then-success") {
      setStatus(post, "publishing");
      return this.#state.changed(stored, "publishing", this.#state.addJob(post, "processing"));
    }
    if (scenario === "mixed-success-failure") {
      const [first, ...others] = variantsOf(post);
      if (first) publish(first);
      others.forEach(fail);
      post.status = "failed";
      const fields = { last_error: "Some destinations failed." };
      return this.#state.changed(stored, "failed", this.#state.addJob(post, "failed", fields));
    }
    finish(post);
    return this.#state.changed(stored, "published", this.#state.addJob(post, "completed"));
  }

  async cancel(id: string, revision: number): Promise<PostAction> {
    this.#state.note("posts.cancel", id);
    const stored = this.#state.findAt(id, revision);
    setStatus(stored.post, "draft");
    for (const job of this.#state.openJobs(id)) this.#state.jobs.delete(job.id);
    return this.#state.changed(stored, "canceled");
  }

  async retryFailed(id: string): Promise<PostAction> {
    this.#state.note("posts.retryFailed", id);
    const stored = this.#state.find(id);
    const variants = variantsOf(stored.post);
    variants.filter(({ status }) => status === "failed").forEach(publish);
    if (variants.every(({ status }) => status === "published")) stored.post.status = "published";
    const job = this.#state.addJob(stored.post, "completed");
    return this.#state.changed(stored, "retried", job);
  }

  async events(id: string, limit?: number): Promise<PostEvent[]> {
    this.#state.note("posts.events", id);
    return copy(this.#state.find(id).events.slice(0, limit));
  }

  async upsertVariants(id: string, revision: number, variants: PostVariantInput[]): Promise<Post> {
    this.#state.note("posts.upsertVariants", id);
    const stored = this.#state.findAt(id, revision);
    stored.variants = copy(variants);
    author(stored, {});
    this.#state.changed(stored, "updated");
    return copy(stored.post);
  }

  async wait(id: string, options?: WaitOptions): Promise<Post> {
    return waitForStatus(() => this.get(id), FINAL_POST_STATUSES, options);
  }
}

/** Stands in for `jobs` of the real client. */
export class MockJobs implements Pick<Jobs, "list" | "get" | "wait"> {
  readonly #state: MockState;

  constructor(state: MockState) {
    this.#state = state;
  }

  async list(query: ListJobsQuery = {}): Promise<Job[]> {
    this.#state.note("jobs.list");
    const found = [...this.#state.jobs.values()]
      .filter(({ workspaceId }) => !query.workspace_id || query.workspace_id === workspaceId)
      .map(({ job }) => job)
      .filter(({ status }) => !query.status || query.status === status);
    return copy(page(found.reverse(), query));
  }

  async get(id: string): Promise<Job> {
    this.#state.note("jobs.get");
    const stored = this.#state.jobs.get(id);
    if (stored) return copy(stored.job);
    throw new PostMovoError(`There is no job ${id}.`, { status: 404 });
  }

  async wait(id: string, options?: WaitOptions): Promise<Job> {
    return waitForJob(() => this.get(id), options);
  }
}

/** A server in memory for tests: no network, no clock, the same IDs in every run. */
export class MockPostMovo {
  readonly posts: MockPosts;
  readonly jobs: MockJobs;
  readonly #state: MockState;

  constructor(scenario: MockScenario = "immediate-success") {
    this.#state = new MockState(scenario);
    this.posts = new MockPosts(this.#state);
    this.jobs = new MockJobs(this.#state);
  }

  get scenario(): MockScenario {
    return this.#state.scenario;
  }

  setScenario(scenario: MockScenario): void {
    this.#state.scenario = scenario;
  }

  /** Lets the network finish what `processing-then-success` left open. */
  advance(): void {
    for (const stored of this.#state.posts.values()) {
      if (stored.post.status !== "publishing") continue;
      finish(stored.post);
      this.#state.record(stored, "published");
      for (const job of this.#state.openJobs(stored.post.id)) job.status = "completed";
    }
  }

  /** Every operation so far, each read of a `wait` included. */
  history(): MockHistoryEntry[] {
    return copy(this.#state.history);
  }

  /** Forgets posts, jobs, history and counters. The scenario stays. */
  reset(): void {
    this.#state.clear();
  }
}

/** Takes over what the author wrote and derives the variants from it anew. */
function author(stored: StoredPost, input: Authored): void {
  const { post } = stored;
  const intent = input.creation_preset ?? input.intent;
  const written: Partial<Post> = {
    title: input.title,
    source_text: input.source_text,
    source_url: input.source_url,
    content_profile: input.content_profile,
    audience: input.audience,
    goal: input.goal,
    creation_preset: intent,
    intent,
    metadata: input.metadata,
    scheduled_at: input.scheduled_at,
    social_set_id: input.social_set_id,
    random_delay_minutes: input.random_delay_minutes,
    random_delay_inherited: input.random_delay_minutes === undefined ? undefined : false,
  } as Partial<Post>;
  for (const [name, value] of Object.entries(written)) {
    if (value !== undefined) Object.assign(post, { [name]: copy(value) });
  }
  if (input.inherit_random_delay) {
    post.random_delay_inherited = true;
    post.random_delay_minutes = 0;
  }
  if (input.clear_schedule) delete post.scheduled_at;
  if (input.media) post.media = input.media.map(({ media_id: id }) => picture(id));
  if (input.segments) {
    post.segments = input.segments.map(
      (part, position): PostSegment => ({
        id: part.id ?? `${post.id}-s${position}`,
        position,
        title: part.title ?? "",
        body: part.body ?? "",
        description: part.description ?? "",
        settings: part.settings ?? {},
        media: (part.media ?? []).map(({ media_id: id }) => picture(id)),
        ...(part.url ? { url: part.url } : {}),
      }),
    );
  }
  const before = variantsOf(post);
  post.renditions = stored.variants.map((variant, index) => {
    const old = before.find((item) => item.social_account_id === variant.social_account_id);
    return variantOf(post, variant, index, old);
  });
}

function variantOf(
  post: Post,
  input: PostVariantInput,
  index: number,
  old: PostVariant | undefined,
): PostVariant {
  return {
    // What the network said stays when only the text changes.
    ...old,
    id: `${post.id}-r${index}`,
    publication_id: post.id,
    social_account_id: input.social_account_id,
    platform: NETWORK,
    profile: input.profile ?? post.content_profile,
    output_profile: input.output_profile ?? `${NETWORK}.post`,
    target_key: input.target_key ?? "",
    title: input.title ?? post.title,
    body: input.body ?? post.source_text,
    description: input.description ?? "",
    media: input.media ? input.media.map(({ media_id: id }) => picture(id)) : post.media,
    segments: old?.segments ?? [],
    settings: input.settings ?? {},
    delivery_mode: input.delivery_mode ?? "automatic",
    format_locked: input.format_locked ?? false,
    error_retryable: old?.error_retryable ?? false,
    status: old?.status ?? "draft",
  };
}

function picture(id: string): NonNullable<Post["media"]>[number] {
  return {
    id,
    url: `/media/${id}`,
    mime_type: "image/png",
    dominant_type: "image",
    original_filename: `${id}.png`,
    size: 0,
    width: 0,
    height: 0,
    aspect_ratio: "",
    duration_ms: 0,
    frame_rate: 0,
    analysis_status: "completed",
    public_url_ready: true,
    public_url_status: 200,
  };
}

const variantsOf = (post: Post): PostVariant[] => post.renditions ?? [];

function setStatus(post: Post, status: "draft" | "scheduled" | "publishing"): void {
  post.status = status;
  for (const variant of variantsOf(post)) variant.status = status;
}

function finish(post: Post): void {
  variantsOf(post).forEach(publish);
  post.status = "published";
}

function publish(variant: PostVariant): void {
  const id = `mock-post-${variant.id.replace(/-r(\d+)$/, "-$1")}`;
  variant.status = "published";
  variant.external_id = id;
  variant.external_url = `https://mock.test/posts/${id}`;
  variant.published_at = NOW;
  variant.error_retryable = false;
  delete variant.error_message;
  delete variant.error_code;
}

function fail(variant: PostVariant): void {
  variant.status = "failed";
  variant.error_code = "mock_failure";
  variant.error_message = "The network refused the post.";
  variant.error_retryable = true;
}

function matches(post: Post, query: ListPostsQuery): boolean {
  const { calendar_from: from, calendar_before: before, platform } = query;
  const time = Date.parse(post.scheduled_at ?? "");
  return (
    post.workspace_id === query.workspace_id &&
    (!query.status || post.status === query.status) &&
    (!query.activity_bucket || post.status === query.activity_bucket) &&
    (!query.content_profile || post.content_profile === query.content_profile) &&
    (!platform || variantsOf(post).some((variant) => variant.platform === platform)) &&
    (!from || time >= Date.parse(from)) &&
    (!before || time < Date.parse(before))
  );
}

function page<T>(items: T[], query: { limit?: number | undefined; offset?: number | undefined }) {
  const start = query.offset ?? 0;
  return items.slice(start, start + (query.limit ?? 50));
}

const copy = <T>(value: T): T => structuredClone(value);
