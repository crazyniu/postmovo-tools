import type {
  MediaItem,
  MediaUploadResult,
  MediaUsage,
  PreparedMediaImage,
  PrepareMediaImageInput,
} from "../api.generated.js";
import { type HttpClient, segment } from "../client.js";
import type { MediaPage } from "../types.js";
import { uploadMedia, type UploadMediaInput } from "../upload.js";

export class Media {
  readonly #http: HttpClient;

  constructor(http: HttpClient) {
    this.#http = http;
  }

  async list(workspaceId: string, limit?: number): Promise<MediaPage> {
    const query = { workspace_id: workspaceId, limit };
    const answer = await this.#http.get<{
      media?: MediaItem[] | null;
      total?: number;
    } | null>("/media", { query });
    return { media: answer?.media ?? [], total: answer?.total ?? 0 };
  }

  /** Sends a file of any size and waits until it can be used in a post. */
  async upload(input: UploadMediaInput): Promise<MediaUploadResult> {
    return uploadMedia(this.#http, input);
  }

  /** Makes a copy of a picture that fits what one account's format takes. */
  async prepareImage(id: string, input: PrepareMediaImageInput): Promise<PreparedMediaImage> {
    return this.#http.post(`/media/${segment(id)}/prepare-image`, input);
  }

  async remove(id: string): Promise<void> {
    await this.#http.delete(`/media/${segment(id)}`);
  }

  /** Where a file is used. */
  async usage(id: string): Promise<MediaUsage> {
    return this.#http.get(`/media/${segment(id)}/usage`);
  }
}
