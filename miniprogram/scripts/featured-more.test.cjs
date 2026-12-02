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

// A stand-in for the end's IntersectionObserver: observing reports at once
// when the end is in view (as 微信's does from initialRatio 0).
function watchEnd(page) {
  const end = { inView: false, callback: null, disconnects: 0 };
  page.createIntersectionObserver = () => ({
    relativeToViewport() { return this; },
    observe(selector, callback) {
      assert.equal(selector, ".more-sentinel");
      end.callback = callback;
      if (end.inView) callback({ intersectionRatio: 1 });
    },
    disconnect() { end.disconnects++; },
  });
  end.scrollTo = (inView) => { end.inView = inView; if (inView) end.callback({ intersectionRatio: 1 }); };
  return end;
}
const settle = () => new Promise((r) => setTimeout(r, 5));

// The page's onReachBottom fires once on arriving: one that came while a
// batch was loading (the 图片 filter just chosen) was lost, and the reader,
// already at the end, waited for nothing. The end in view loads instead.
test("the end in view loads the next batch, also when it was reached during a load", async () => {
  let release, end;
  const { page, calls } = featured((n, kind) => {
    if (n === 1) return new Promise((done) => (release = () => done({ items: batch(0, 10, kind), total: 25 })));
    end.inView = false; // the new batch pushes the end down
    return { items: batch(n * 10, 10, kind), total: 25 };
  });
  end = watchEnd(page);
  page.lifetimes.ready.call(page);
  page.choose({ currentTarget: { dataset: { kind: "image" } } }); // loading the first batch
  await page.more(); // the page's onReachBottom, during the load: nothing
  end.scrollTo(true); // at the end, still loading
  assert.deepEqual(calls, [[1, "image"]]);
  release();
  await settle();
  assert.deepEqual(calls, [[1, "image"], [2, "image"]], "the batch landed with the end in view: the next one loads");
  end.scrollTo(true); // scrolled to the end again
  await settle();
  assert.deepEqual(calls.at(-1), [3, "image"]);
  assert.equal(calls.length, 3);
  assert.match(fs.readFileSync("components/featured-works/index.wxml", "utf8"), /class="end" bindtap="more">\{\{hasMore\?[^]*<view class="more-sentinel" \/>/, "the line can be tapped too");
});

test("a failed batch with the end in view waits for a tap, not a loop", async () => {
  const { page, calls } = featured((n, kind) => {
    if (n === 2) throw new Error("网络异常");
    return { items: batch(0, 10, kind), total: 25 };
  });
  const end = watchEnd(page);
  end.inView = true;
  page.lifetimes.ready.call(page);
  await page.load();
  await settle();
  assert.deepEqual(calls.map((c) => c[0]), [1, 2]);
  assert.equal(page.data.moreError, "网络异常");
});

// 全部 (videos), 图片 and 视频 all load the same way: the end reached during a
// load, scrolled to again, and a pull-down that starts over.
for (const [label, key, kind] of [["全部", "", "video"], ["图片", "image", "image"], ["视频", "video", "video"]]) {
  test(`${label}: the end reached during a load still loads on; a pull-down starts over`, async () => {
    let release, end;
    const { h, page, calls } = featured((n, asked) => {
      if (n === 1 && !release) return new Promise((done) => (release = () => done({ items: batch(0, 10, asked), total: 25 })));
      if (n > 1) end.inView = false;
      return { items: n < 3 ? batch((n - 1) * 10, 10, asked) : batch(20, 5, asked), total: 25 };
    });
    let stopped = 0;
    h.wx.stopPullDownRefresh = () => stopped++;
    end = watchEnd(page);
    page.lifetimes.ready.call(page);
    page.setData({ kind: "image" }); // coming from another filter, scrolled down
    page.choose({ currentTarget: { dataset: { kind: key } } });
    await page.more(); // onReachBottom during the load: nothing
    end.scrollTo(true);
    release();
    await settle();
    assert.deepEqual(calls, [[1, kind], [2, kind]]);
    end.scrollTo(true);
    await settle();
    assert.deepEqual([page.data.works.length, page.data.hasMore], [25, false]);
    end.scrollTo(true); // all shown: nothing more to ask
    await settle();
    assert.equal(calls.length, 3);
    end.inView = false; // a pull-down happens at the top
    await page.refresh();
    assert.deepEqual([calls.at(-1), page.data.works.length, page.data.hasMore, stopped > 0], [[1, kind], 10, true, true]);
  });
}

test("back on 优秀作品 with the end in view, the next batch loads", async () => {
  let end;
  const { page, calls } = featured((n, kind) => {
    if (n > 1) end.inView = false; // the new batch pushes the end down
    return { items: batch((n - 1) * 10, 10, kind), total: 25 };
  });
  end = watchEnd(page);
  page.lifetimes.ready.call(page);
  await page.load();
  const disconnects = end.disconnects;
  page.hide(); // to the 模板 view: the end is no longer watched
  assert.equal(end.disconnects, disconnects + 1);
  end.inView = true; // the 优秀 view comes back at its end
  page.show(); // fresh: not reloaded, nor watched before its scroll is back
  await settle();
  assert.deepEqual(calls.map((c) => c[0]), [1]);
  page.fill(); // pages/templates, its scroll restored
  await settle();
  assert.deepEqual(calls.map((c) => c[0]), [1, 2]);
});
