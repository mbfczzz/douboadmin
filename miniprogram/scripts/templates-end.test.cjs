const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// The 模板 list's end (pages/templates, utils/end-watch): what ends it, what
// it never loads, and when it is watched again.
const wait = (ms = 10) => new Promise((r) => setTimeout(r, ms));
const rows = (prefix, n) => Array.from({ length: n }, (_, i) => ({ id: prefix + i, data: { cover: "/c.jpg" } }));
const pageOf = (path) => Number(new URL(path, "https://fixture").searchParams.get("page"));

// A stand-in for the end's IntersectionObserver: observing reports at once
// when the end is in view (as 微信's does from initialRatio 0).
function observer(page) {
  const end = { inView: false, callback: null, observed: 0, disconnects: 0 };
  page.createIntersectionObserver = () => ({
    relativeToViewport() { return this; },
    observe(selector, callback) {
      assert.equal(selector, ".templates-end");
      end.observed++;
      end.callback = callback;
      if (end.inView) callback({ intersectionRatio: 1 });
    },
    disconnect() { end.disconnects++; },
  });
  return end;
}

// A template published while reading shifts the pages: one repeats a row
// (dropped), so the list never reaches its total. Pages after the last come
// back empty: the list ends there instead of asking on for ever.
test("an empty or repeated page ends the templates list", async () => {
  const h = harness(), page = h.page("templates"), calls = [];
  const end = observer(page);
  end.inView = true; // a reader at the end throughout
  h.api.request = async (path) => {
    calls.push(path);
    if (calls.length > 10) return new Promise(() => {}); // a loop: stop answering, so the test fails instead of hanging
    const p = pageOf(path);
    const items = p === 1 ? rows("a", 10) : p === 2 ? [...rows("a", 10).slice(9), ...rows("b", 9)] : p === 3 ? rows("c", 10) : [];
    return { items, total: 30 };
  };
  page.onReady();
  await page.load();
  await wait(20);
  assert.deepEqual(calls.map(pageOf), [1, 2, 3, 4]);
  assert.deepEqual([page.data.items.length, page.data.hasMore], [29, false]);
  // Every row repeated: nothing added, the end too.
  const again = harness(), other = again.page("templates"), asked = [];
  observer(other).inView = true;
  again.api.request = async (path) => (asked.push(path), asked.length > 10 ? new Promise(() => {}) : { items: rows("a", 10), total: 30 });
  other.onReady();
  await other.load();
  await wait(20);
  assert.deepEqual([asked.length, other.data.hasMore], [2, false]);
});

// The error view is short, so the end comes into view under it: the
// category that failed never shows the one before's next page.
test("after a category fails to load, the end in view brings nothing", async () => {
  const h = harness(), page = h.page("templates"), calls = [];
  const end = observer(page);
  h.api.request = async (path) => {
    calls.push(decodeURIComponent(path));
    if (/category=美食/.test(decodeURIComponent(path))) throw new Error("网络异常");
    return { items: rows("t", 10), total: 30 };
  };
  page.onReady();
  await page.load();
  page.choose({ currentTarget: { dataset: { value: "美食" } } });
  await wait();
  end.inView = true;
  end.callback({ intersectionRatio: 1 });
  page.onReachBottom();
  await wait();
  assert.equal(calls.length, 2);
  assert.match(calls[1], /category=美食&q=&page=1/);
  assert.deepEqual([page.data.category, page.data.loadError, page.data.hasMore], ["美食", "网络异常", false]);
});

// Leaving while the next page loads drops it; back at the end, it loads.
test("back on 模板 at its end after leaving mid-load, the next page loads", async () => {
  const h = harness(), page = h.page("templates"), calls = [];
  const end = observer(page);
  h.api.request = (path) => {
    calls.push(path);
    if (calls.length === 2) return new Promise(() => {}); // cut short by leaving
    if (calls.length > 2) end.inView = false; // the page pushes the end down
    return Promise.resolve({ items: rows("p" + pageOf(path) + "-", 10), total: 30 });
  };
  page.onReady();
  await page.load();
  end.inView = true;
  end.callback({ intersectionRatio: 1 });
  assert.equal(pageOf(calls[1]), 2);
  page.onHide();
  page.onShow();
  await wait();
  const pages = calls.filter((c) => c.startsWith("/templates")).map(pageOf);
  assert.deepEqual(pages, [1, 2, 2]);
  assert.equal(page.data.items.length, 20);
});

// Both views share the page's scroll: one switched to starts at the other's
// position, and its end is watched only once its own scroll is back.
test("switching views watches the shown list's end once its scroll is restored", async () => {
  const h = harness(), page = h.page("templates");
  const end = observer(page);
  h.api.request = async () => ({ items: rows("t", 10), total: 30 });
  let restored, filled = 0;
  h.wx.createSelectorQuery = () => {
    const q = { selectViewport: () => q, scrollOffset: (fn) => ((q.fn = fn), q), exec: () => q.fn({ scrollTop: 0 }) };
    return q;
  };
  h.wx.pageScrollTo = (o) => (restored = o.complete);
  page.selectComponent = () => ({ close() {}, fill: () => filled++ });
  page.onReady();
  await page.load();
  const { setFeatured } = h.service("../utils/featured-mode");
  setFeatured(true);
  const disconnects = end.disconnects;
  page.applyTabView(); // to 优秀
  assert.equal(end.disconnects, disconnects + 1, "模板's end is not watched behind 优秀");
  assert.equal(filled, 0);
  restored();
  assert.equal(filled, 1, "优秀's end, at its own scroll");
  setFeatured(false);
  const observed = end.observed;
  page.applyTabView(); // back to 模板
  assert.equal(end.observed, observed);
  restored();
  assert.equal(end.observed, observed + 1);
  setFeatured(true);
  page.applyTabView();
  end.callback({ intersectionRatio: 1 }); // a late report from the hidden list
  await wait();
  assert.equal(page.data.page, 1, "nothing loads behind 优秀");
});
