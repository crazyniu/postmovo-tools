import { fromEnvironment, HttpClient } from "./client.js";
import { PostMovoError } from "./errors.js";
import { Accounts } from "./resources/accounts.js";
import { Inbox } from "./resources/inbox.js";
import { Jobs } from "./resources/jobs.js";
import { Links } from "./resources/links.js";
import { Media } from "./resources/media.js";
import { Posts } from "./resources/posts.js";
import { SocialSets } from "./resources/social-sets.js";
import { Workspaces } from "./resources/workspaces.js";
import type { PostMovoOptions } from "./types.js";

/** The PostMovo API. Nothing is sent before the first call. */
export class PostMovo {
  readonly workspaces: Workspaces;
  readonly accounts: Accounts;
  readonly socialSets: SocialSets;
  readonly posts: Posts;
  readonly media: Media;
  readonly jobs: Jobs;
  readonly inbox: Inbox;
  readonly links: Links;
  readonly #workspaceId: string | undefined;

  constructor(options: PostMovoOptions = {}) {
    const http = new HttpClient(options);
    this.workspaces = new Workspaces(http);
    this.accounts = new Accounts(http);
    this.socialSets = new SocialSets(http);
    this.posts = new Posts(http);
    this.media = new Media(http);
    this.jobs = new Jobs(http);
    this.inbox = new Inbox(http);
    this.links = new Links(http);
    this.#workspaceId =
      options.workspaceId || fromEnvironment("POSTMOVO_WORKSPACE_ID", "POSTMOVO_WORKSPACE");
  }

  /** This ID, or the one of the options or the environment. */
  workspaceId(override?: string): string {
    const id = override || this.#workspaceId;
    if (id) return id;
    throw new PostMovoError("Set `workspaceId` or POSTMOVO_WORKSPACE_ID to a workspace's ID.", {
      code: "missing_config",
    });
  }
}
