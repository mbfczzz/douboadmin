const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");

// While 模板 shows, 优秀's first batch is fetched ahead: the tab opens on the
// works (no placeholder cards) and refreshes them behind. Once per ten
// minutes, never while 优秀 shows or already has its list.
const work = (n) => ({ id: "v" + n, title: "作品" + n, kind: "video", result: "https://cdn.test/" + n, results: [], createdAt: "2026-12-06T00:00:00Z" });

test("优秀 opens on the works fetched while 模板 showed", async () => {
  const h = harness(), service = h.service("featured-works"), c = h.component("components/featured-works"), calls = [];
  let answer;
  service.featuredPage = async (n, kind) => (calls.push([n, kind]), answer());
  answer = async () => ({ items: [work(1), work(2)], total: 2 });
  await c.prefetch();
  await c.prefetch(); // fresh: not asked again
  assert.deepEqual(calls, [[1, "video"]]);
  assert.equal(c.data.works.length, 0, "nothing drawn while hidden");
  let seen;
  answer = () => new Promise((done) => setTimeout(() => done({ items: [work(1), work(2), work(3)], total: 3 }), 20));
  c.self().visible = true;
  const loading = c.load(true);
  seen = c.data.works.map((w) => w.id);
  assert.deepEqual(seen, ["v1", "v2"], "shown at once, not placeholders");
  await loading;
  assert.deepEqual(c.data.works.map((w) => w.id), ["v1", "v2", "v3"], "then the fresh list");
  await c.prefetch();
  assert.equal(calls.length, 2, "never while 优秀 shows");
});

test("a failed prefetch changes nothing; the 模板 page asks for it after its own list", async () => {
  const h = harness(), service = h.service("featured-works"), c = h.component("components/featured-works");
  service.featuredPage = async () => { throw new Error("网络异常"); };
  await c.prefetch();
  assert.deepEqual([c.data.works.length, c.data.loadError], [0, ""]);
  assert.match(fs.readFileSync("pages/templates/index.ts", "utf8"), /if \(!failed && !this\.data\.featured\) void this\.selectComponent\("#featured"\)\?\.prefetch\?\.\(\)/);
});
