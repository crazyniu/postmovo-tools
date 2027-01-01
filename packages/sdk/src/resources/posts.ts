import type {
  CreatePostInput,
  Post,
  PostAction,
  PostEvent,
  PostValidation,
  PostVariantInput,
  UpdatePostInput,
} from "../api.generated.js";
import { type HttpClient, segment } from "../client.js";
import { invalid } from "../errors.js";
import type { ListPostsQuery } from "../types.js";
import { waitForStatus, type WaitOptions } from "../waiting.js";

export const FINAL_POST_STATUSES = ["published", "failed"] as const;

export interface ValidateOptions {
  /** Throws `validation` when the post cannot go out, with the result in `details`. */
  throwOnInvalid?: boolean | undefined;
}

export interface CreatePostOptions {
  /** A name of your own for this post. Repeating the call with it returns the same draft. */
  idempotencyKey?: string | undefined;
}

export class Posts {
  readonly #http: HttpClient;

  constructor(http: HttpClient) {
    this.#http = http;
  }

  async list(query: ListPostsQuery): Promise<Post[]> {
    return (await this.#http.get<Post[] | null>("/publications", { query })) ?? [];
  }

  async get(id: string): Promise<Post> {
    return this.#http.get(postPath(id));
  }

  /** Saves a draft. Nothing goes out before `schedule` or `publishNow`. */
  async create(input: CreatePostInput, options: CreatePostOptions = {}): Promise<Post> {
    const key = options.idempotencyKey?.trim();
    const named = key ? { headers: { "Idempotency-Key": key }, repeatable: true } : {};
    return this.#http.post("/publications", input, named);
  }

  async update(id: string, input: UpdatePostInput): Promise<Post> {
    return this.#http.put(postPath(id), input);
  }

  async remove(id: string, revision: number): Promise<PostAction> {
    const query = { confirm: true, expected_revision: revision };
    return this.#http.delete(postPath(id), { query });
  }

  async validate(id: string, options: ValidateOptions = {}): Promise<PostValidation> {
    const path = postPath(id, "/validate");
    const result = await this.#http.post<PostValidation>(path, {}, { repeatable: true });
    if (options.throwOnInvalid && !result.valid) {
      const messages = (result.issues ?? []).map(({ message }) => message).filter(Boolean);
      throw invalid(messages.join("; ") || "The post cannot go out as it is.", result);
    }
    return result;
  }

  async schedule(id: string, revision: number): Promise<PostAction> {
    return this.#http.post(postPath(id, "/schedule"), { expected_revision: revision });
  }

  async publishNow(id: string, revision: number): Promise<PostAction> {
    return this.#http.post(postPath(id, "/publish-now"), { expected_revision: revision });
  }

  /** Takes a scheduled post back to a draft. */
  async cancel(id: string, revision: number): Promise<PostAction> {
    return this.#http.post(postPath(id, "/cancel"), { expected_revision: revision });
  }

  /** Publishes again where it failed, and only there. */
  async retryFailed(id: string): Promise<PostAction> {
    return this.#http.post(postPath(id, "/retry-failed"));
  }

  async events(id: string, limit?: number): Promise<PostEvent[]> {
    const query = { limit };
    return (await this.#http.get<PostEvent[] | null>(postPath(id, "/events"), { query })) ?? [];
  }

  /** Replaces all variants of the post, so send every one that shall stay. */
  async upsertVariants(id: string, revision: number, variants: PostVariantInput[]): Promise<Post> {
    const body = { expected_revision: revision, renditions: variants };
    return this.#http.put(postPath(id), body);
  }

  async deleteVariant(
    id: string,
    accountId: string,
    revision: number,
    targetKey?: string,
  ): Promise<PostAction> {
    const query = { confirm: true, expected_revision: revision, target_key: targetKey };
    return this.#http.delete(postPath(id, `/renditions/${segment(accountId)}`), { query });
  }

  async retryVariant(id: string, accountId: string, targetKey?: string): Promise<PostAction> {
    const path = postPath(id, `/renditions/${segment(accountId)}/retry`);
    return this.#http.post(path, undefined, { query: { target_key: targetKey } });
  }

  /** Reads the post until it is `published` or `failed`. */
  async wait(id: string, options?: WaitOptions): Promise<Post> {
    return waitForStatus(() => this.get(id), FINAL_POST_STATUSES, options);
  }
}

const postPath = (id: string, rest = "") => `/publications/${segment(id)}${rest}`;
