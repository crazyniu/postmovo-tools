import { expect, it } from "vitest";
import { fakeServer, json } from "../test/fake-server.js";
import * as sdk from "./index.js";
import {
  type CreatePostInput,
  describeVariant,
  iterateOffsetPages,
  type Post,
  PostMovo,
  PostMovoError,
  type PostMovoOptions,
  type PostVariantInput,
  summarizePost,
} from "./index.js";
import * as testing from "./testing/index.js";

/** Every type a program may import. A missing one stops the type check. */
export type Promised = [
  sdk.ContentProfile,
  sdk.CreatePostInput,
  sdk.CreationSource,
  sdk.DestinationOption,
  sdk.DestinationOptionGroups,
  sdk.EngagementAttachment,
  sdk.EngagementDetail,
  sdk.EngagementItem,
  sdk.EngagementPage,
  sdk.EngagementSubject,
  sdk.EngagementSyncState,
  sdk.InboxActionInput,
  sdk.InboxFilters,
  sdk.InboxListQuery,
  sdk.Job,
  sdk.JobStatus,
  sdk.LinkBreakdown,
  sdk.LinkDay,
  sdk.LinkNetworkResult,
  sdk.LinkPlacement,
  sdk.LinkReportQuery,
  sdk.LinkVersion,
  sdk.ListJobsQuery,
  sdk.ListLinksQuery,
  sdk.ListPostsQuery,
  sdk.MediaAssetKind,
  sdk.MediaItem,
  sdk.MediaPage,
  sdk.MediaSource,
  sdk.MediaSummary,
  sdk.MediaUploadResult,
  sdk.MentionCandidate,
  sdk.MentionLookup,
  sdk.MentionSpan,
  sdk.MentionTarget,
  sdk.Mentions,
  sdk.NetworkDeletion,
  sdk.OffsetPageOptions,
  sdk.Post,
  sdk.PostAction,
  sdk.PostEvent,
  sdk.PostMovoClientOptions,
  sdk.PostMovoErrorCode,
  sdk.PostMovoOptions,
  sdk.PostMovoRetryDisposition,
  sdk.PostOutcomeStatus,
  sdk.PostOutcomeSummary,
  sdk.PostReference,
  sdk.PostSegment,
  sdk.PostSegmentInput,
  sdk.PostSegmentSettings,
  sdk.PostStatus,
  sdk.PostValidation,
  sdk.PostVariant,
  sdk.PostVariantInput,
  sdk.PostVariantSegment,
  sdk.PostVariantSegmentInput,
  sdk.PostVariantSourceOverride,
  sdk.PostVariantStatus,
  sdk.PrepareMediaImageInput,
  sdk.PreparedMediaImage,
  sdk.ProviderCredentialField,
  sdk.ProviderDelivery,
  sdk.ProviderInfo,
  sdk.ProviderReadiness,
  sdk.ProviderReadinessAccount,
  sdk.ProviderReadinessBlocker,
  sdk.ProviderReadinessDecision,
  sdk.ProviderReadinessFacts,
  sdk.ProviderReadinessProfile,
  sdk.RefreshCapabilityOutcome,
  sdk.ReviewContext,
  sdk.ReviewReply,
  sdk.SocialAccount,
  sdk.SocialSet,
  sdk.TrackedLink,
  sdk.TrackedLinkInput,
  sdk.TrackedLinkLibrary,
  sdk.TrackedLinkReport,
  sdk.TrackedLinkTarget,
  sdk.TrackedLinkUpdate,
  sdk.UpdatePostInput,
  sdk.UploadMediaInput,
  sdk.ValidationIssue,
  sdk.VariantOutcome,
  sdk.VariantOutcomeState,
  sdk.WaitOptions,
  sdk.Workspace,
  testing.MockHistoryEntry,
  testing.MockScenario,
];

it("exports the names programs import", () => {
  expect(Object.keys(sdk).sort()).toEqual([
    "HttpClient",
    "PostMovo",
    "PostMovoError",
    "SDK_VERSION",
    "describeVariant",
    "dispositionFor",
    "iterateOffsetPages",
    "summarizePost",
  ]);
  expect(Object.keys(testing).sort()).toEqual(["MockJobs", "MockPostMovo", "MockPosts"]);
});

/** A program as in the README, written against the types. */
async function publish(options: PostMovoOptions, optional: string | undefined): Promise<string[]> {
  const postmovo = new PostMovo(options);
  const input: CreatePostInput = {
    workspace_id: postmovo.workspaceId(),
    title: "Launch day",
    content_profile: "short_text",
    source_text: "We just shipped our TypeScript SDK.",
    social_account_ids: ["acc_1"],
    // Values that may be missing need no detour, also under exactOptionalPropertyTypes.
    source_url: optional,
  };
  const draft = await postmovo.posts.create(input);
  const variants: PostVariantInput[] = [
    { social_account_id: "acc_1", body: "Try it:", settings: { url: "https://example.org" } },
  ];
  await postmovo.posts.upsertVariants(draft.id, draft.revision, variants);
  await postmovo.posts.validate(draft.id, { throwOnInvalid: true });
  const action = await postmovo.posts.publishNow(draft.id, draft.revision);
  if (action.job_id) await postmovo.jobs.wait(action.job_id);
  const done: Post = await postmovo.posts.wait(draft.id);
  const status: string = done.status;
  const states = (done.renditions ?? []).map((variant) => describeVariant(variant).state);
  const known: string[] = [status, summarizePost(done).status, ...states];
  const posts = iterateOffsetPages((offset, limit) =>
    postmovo.posts.list({ workspace_id: "ws_1", offset, limit }),
  );
  for await (const post of posts) known.push(post.id);
  try {
    await postmovo.posts.schedule(draft.id, draft.revision);
  } catch (error) {
    if (error instanceof PostMovoError && error.code === "conflict") known.push(error.code);
  }
  return known;
}

it("carries a program from the draft to the outcome", async () => {
  const variant = { id: "v", status: "published", external_id: "1" };
  const post = { id: "p", revision: 1, status: "published", renditions: [variant] };
  const { fetch } = fakeServer(({ method, path }) => {
    if (path.endsWith("/validate")) return json({ valid: true, issues: null });
    if (path.endsWith("/publish-now")) return json({ message: "Queued", job_id: "j" });
    if (path.endsWith("/schedule")) return json({ detail: "The post changed." }, 409);
    if (path.endsWith("/jobs/j")) return json({ id: "j", status: "completed" });
    return json(method === "GET" && path.endsWith("/publications") ? [post] : post);
  });
  const options = { token: "key", baseUrl: "https://post.example", workspaceId: "ws_1", fetch };
  expect(await publish(options, undefined)).toEqual([
    "published",
    "complete",
    "published",
    "p",
    "conflict",
  ]);
});
