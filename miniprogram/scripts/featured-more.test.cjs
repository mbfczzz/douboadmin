const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");

// 优秀作品 loads ten at a time; scrolling near the end of the 模板 page
// (its 优秀 view) loads the next ten, as the templates do.
const work = (n, kind = "video") => ({ id: kind + n, title: "作品" + n, kind, result: "https://cdn.test/" + n, results: [], createdAt: "2026-11-15T00:00:00Z" });
const batch = (from, count, kind) => Array.from({ length: count }, (_, i) => work(from + i, kind));
function featured(feed) {
  const h = harness(), service = h.service("featured-works"), page = h.component("components/featured-works"), calls = [];
  page.self().visible = true;
  service.featuredPage = async (n, kind) => (calls.push([n, kind]), feed(n, kind));
  return { h, page, calls, service };
}

test("ten at a time, the next ten when scrolled to the end, until all are shown", async () => {
  const { page, calls } = featured((n) => ({ items: n < 3 ? batch((n - 1) * 10, 10) : batch(20, 3), total: 23 }));
  await page.load();
  assert.deepEqual([calls, page.data.works.length, page.data.hasMore], [[[1, "video"]], 10, true]);
  await page.more();
  await page.more();
  assert.deepEqual(calls.map((c) => c[0]), [1, 2, 3]);
  assert.deepEqual([page.data.works.length, page.data.hasMore, page.data.page], [23, false, 3]);
  await page.more();
  assert.equal(calls.length, 3, "nothing left to ask for");
  const template = fs.readFileSync("components/featured-works/index.wxml", "utf8");
  assert.match(template, /hasMore\?\(loadingMore\?'加载中…':'上滑加载更多'\):'已经到底了'/);
  assert.doesNotMatch(template, /上一页|下一页|job-pagination/);
  assert.match(template, /<image [^>]*lazy-load \/>/, "covers load as they come into view");
  assert.match(fs.readFileSync("services/featured-works.ts", "utf8"), /featuredPage\(page: number, kind: string, size = FEATURED_BATCH\)[\s\S]*size=\$\{size\}/);
});

test("the 图片 view loads the same way, and a work featured meanwhile is not shown twice", async () => {
  const { page, calls } = featured((n, kind) => ({ items: n === 1 ? batch(0, 10, kind) : batch(9, 10, kind), total: 30 }));
  page.choose({ currentTarget: { dataset: { kind: "image" } } });
  await new Promise(setImmediate);
  await page.more();
  assert.deepEqual(calls, [[1, "image"], [2, "image"]]);
  assert.equal(page.data.works.length, 19, "image9 came back on the next page and stays once");
  assert.equal(new Set(page.data.works.map((w) => w.id)).size, 19);
});

test("one batch at a time; a failed one retries on tap; a reload or leaving drops a late one", async () => {
  let release;
  const { page, calls, service } = featured(() => ({ items: batch(0, 10), total: 40 }));
  await page.load();
  service.featuredPage = (n) => (calls.push([n]), new Promise((resolve) => { release = resolve; }));
  const pending = page.more();
  await page.more();
  assert.equal(calls.length, 2, "a second scroll waits for the first batch");
  page.hide(); // leaving the 优秀 view drops the answer and unblocks the next scroll
  release({ items: batch(10, 10), total: 40 });
  await pending;
  assert.deepEqual([page.data.works.length, page.data.loadingMore], [10, false]);
  page.self().visible = true;
  service.featuredPage = async () => { throw new Error("网络异常"); };
  await page.more();
  assert.equal(page.data.moreError, "网络异常");
  assert.match(fs.readFileSync("components/featured-works/index.wxml", "utf8"), /<view wx:if="\{\{moreError\}\}" class="end" bindtap="more">/);
  service.featuredPage = async () => ({ items: batch(10, 10), total: 40 });
  await page.more();
  assert.deepEqual([page.data.works.length, page.data.moreError], [20, ""]);
  // A pull-down reload starts over from the first ten.
  service.featuredPage = async () => ({ items: batch(0, 10), total: 40 });
  await page.refresh();
  assert.deepEqual([page.data.works.length, page.data.page], [10, 1]);
});

test("the 模板 page sends its scroll-to-end to 优秀作品 in that view", () => {
  const h = harness(), page = h.page("templates"), asked = [];
  page.selectComponent = (id) => (id === "#featured" ? { more: () => asked.push("featured") } : null);
  page.more = () => asked.push("templates");
  page.setData({ featured: true });
  page.onReachBottom();
  page.setData({ featured: false });
  page.onReachBottom();
  assert.deepEqual(asked, ["featured", "templates"]);
});

test("signatures running out or a withdrawn work refresh as many as are shown; a pull-down starts over", async () => {
  const sizes = [];
  const { page, service } = featured((n) => ({ items: batch((n - 1) * 10, 10), total: 50 }));
  service.featuredPage = async (n, kind, size = 10) => (sizes.push(size), { items: batch((n - 1) * 10, size), total: 50 });
  page.show();
  await new Promise(setImmediate);
  await page.more();
  await page.more();
  assert.equal(page.data.works.length, 30);
  page.hide();
  page.self().loaded.at -= 11 * 60 * 1000; // covers signed for 15 minutes
  page.show();
  await new Promise(setImmediate);
  assert.deepEqual([sizes.at(-1), page.data.works.length, page.data.page, page.data.hasMore], [30, 30, 3, true], "the list does not shrink under the reader");
  await page.more();
  assert.deepEqual([sizes.at(-1), page.data.works.length], [10, 40], "and goes on from there");
  await page.refresh();
  assert.deepEqual([sizes.at(-1), page.data.works.length, page.data.page], [10, 10, 1]);
});

test("a pull-down while the next batch loads drops that batch", async () => {
  let release;
  const { page, service } = featured(() => ({ items: batch(0, 10), total: 40 }));
  await page.load();
  service.featuredPage = () => new Promise((resolve) => { release = resolve; });
  const pending = page.more();
  const late = release;
  service.featuredPage = async () => ({ items: batch(100, 10), total: 40 });
  await page.refresh();
  late({ items: batch(10, 10), total: 40 });
  await pending;
  assert.deepEqual([page.data.works.map((w) => w.id)[0], page.data.works.length, page.data.loadingMore], ["video100", 10, false]);
});
