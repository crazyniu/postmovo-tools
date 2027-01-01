import { describe, expect, test } from "bun:test";

import { listSearch } from "../../../../nodes/PostMovo/v1/pickers";
import { type Answer, fakeContext, type Sent } from "../../../fakeContext";

const open = (
  name: keyof typeof listSearch,
  answers: Answer[] | ((request: Sent) => Answer),
  { filter, token, workspace = "ws" }: { filter?: string; token?: string; workspace?: string } = {},
) => {
  const { context, sent } = fakeContext({
    parameters: { workspaceId: { __rl: true, mode: "list", value: workspace } },
    answers,
  });
  return { sent, list: listSearch[name].call(context, filter, token) };
};

describe("the pickers", () => {
  const accounts = [
    { id: "a1", platform: "x", display_name: "Studio", account_username: "studio_x" },
    { id: "a2", platform: "bluesky", account_username: "ada.example" },
  ];

  test("show accounts by network and name, and find them by a part of either or the ID", async () => {
    const all = await open("searchAccounts", [{ body: accounts }]).list;
    expect(all.results).toEqual([
      { name: "x - Studio", value: "a1" },
      { name: "bluesky - ada.example", value: "a2" },
    ]);
    for (const [filter, found] of [
      ["STUDIO", ["a1"]],
      ["bluesky", ["a2"]],
      ["A2", ["a2"]],
      ["nobody", []],
    ] as const) {
      const { results } = await open("searchAccounts", [{ body: accounts }], { filter }).list;
      expect(results.map(({ value }) => value)).toEqual([...found]);
    }
  });

  test("show workspaces and channel groups by name", async () => {
    const body = [{ id: "1", name: "Studio" }, { id: "2" }];
    const named = [
      { name: "Studio", value: "1" },
      { name: "2", value: "2" },
    ];
    expect((await open("searchWorkspaces", [{ body }]).list).results).toEqual(named);
    expect((await open("searchSocialSets", [{ body }]).list).results).toEqual(named);
  });

  test("are empty as long as no workspace is chosen", async () => {
    const needing = ["searchAccounts", "searchPosts", "searchSocialSets", "searchTrackedLinks"];
    for (const name of needing as (keyof typeof listSearch)[]) {
      const { list, sent } = open(name, [], { workspace: "" });
      expect((await list).results).toEqual([]);
      expect(sent).toEqual([]);
    }
  });

  test("turn the pages of posts, over those where nothing fits", async () => {
    const pages: Record<string, Answer> = {
      "": { body: [{ id: "p1", title: "Launch" }], headers: { "x-next-cursor": "two" } },
      two: { body: [{ id: "p2", title: "News" }], headers: { "x-next-cursor": "three" } },
      three: { body: [{ id: "p3", title: "", source_text: "Spring sale" }] },
    };
    const answer = ({ qs }: Sent) => pages[String(qs?.cursor ?? "")]!;
    const first = open("searchPosts", answer);
    expect(await first.list).toEqual({
      results: [{ name: "Launch", value: "p1" }],
      paginationToken: "two",
    });
    expect(first.sent[0]?.qs).toEqual({ workspace_id: "ws", limit: 50 });
    const second = await open("searchPosts", answer, { token: "two" }).list;
    expect(second.paginationToken).toBe("three");
    const found = await open("searchPosts", answer, { filter: "spring" }).list;
    expect(found).toEqual({
      results: [{ name: "Spring sale", value: "p3" }],
      paginationToken: undefined,
    });
  });

  test("let the server search tracked links, 50 at a time", async () => {
    const links = [
      { id: "l1", title: "Spring", short_url: "https://go.example/s" },
      { id: "l2", title: "", short_url: "https://go.example/t" },
    ];
    const { list, sent } = open("searchTrackedLinks", [{ body: { links, total: 60 } }], {
      filter: "spr",
      token: "50",
    });
    expect(await list).toEqual({
      results: [
        { name: "Spring - https://go.example/s", value: "l1" },
        { name: "https://go.example/t", value: "l2" },
      ],
      paginationToken: "52",
    });
    expect(sent[0]?.qs).toEqual({ q: "spr", limit: 50, offset: 50 });
    const last = open("searchTrackedLinks", [{ body: { links, total: 52 } }], { token: "50" });
    expect((await last.list).paginationToken).toBeUndefined();
  });
});
