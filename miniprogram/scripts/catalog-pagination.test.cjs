const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

test("templates fetch the next page and reset server search without duplicate loading", async () => {
  const h = harness(), page = h.page("templates"), calls = [];
  h.api.request = async path => {
    calls.push(path);
    const q = new URL(path, "https://fixture").searchParams;
    const p = Number(q.get("page"));
    // Pages come full (10) until the last (server/internal/api/catalog_pages.go).
    return { items: Array.from({length:p===1?10:1},(_,i)=>({id:`${p}-${i}`,data:{cover:"/test.jpg"}})), total:11 };
  };
  await page.load();
  assert.equal(page.data.items.length,10);
  page.more(); page.more();
  await new Promise(resolve=>setImmediate(resolve));
  assert.equal(calls.length,2);
  assert.equal(page.data.items.length,11);
  assert.match(calls[1],/page=2/);
  page.setData({search:"old"});
  await page.load();
  assert.equal(page.data.page,1);
  assert.equal(page.data.items.length,10);
  assert.match(calls.at(-1),/q=old/);
});

test("notification pagination appends rows while keeping global unread count", async () => {
  const h=harness();await h.api.signIn();
  const page=h.page("notifications");
  h.api.request=async path=>({items:[{id:path.includes("page=2")?"old":"new",createdAt:"2026-11-10",data:{title:"notice"}}],total:2,unread:521});
  await page.load();await page.load(true);
  assert.equal(page.data.items.length,2);
  assert.equal(page.data.unread,521);
  assert.equal(page.data.page,2);
});

// Reaching the end while a page loads (a category just chosen) used to be
// lost: onReachBottom fires once. The end in view loads instead, once the
// page is shown; tapping 上滑加载更多 works too.
test("the templates' end in view loads the next page, also when reached during a load", async () => {
  const h = harness(), page = h.page("templates"), calls = [];
  let release, end = { inView: false, callback: null };
  page.createIntersectionObserver = () => ({
    relativeToViewport() { return this; },
    observe(selector, callback) { assert.equal(selector, ".templates-end"); end.callback = callback; if (end.inView) callback({ intersectionRatio: 1 }); },
    disconnect() {},
  });
  h.api.request = (path) => {
    calls.push(path);
    const p = Number(new URL(path, "https://fixture").searchParams.get("page"));
    const feed = { items: Array.from({ length: 10 }, (_, i) => ({ id: `${p}-${i}`, data: { cover: "/c.jpg" } })), total: 30 };
    if (p === 1) return new Promise((done) => (release = () => done(feed)));
    end.inView = false; // the next page pushes the end down
    return Promise.resolve(feed);
  };
  page.onReady();
  const loading = page.load();
  page.onReachBottom(); // during the load: nothing
  end.inView = true;
  end.callback({ intersectionRatio: 1 });
  release();
  await loading;
  await new Promise((r) => setTimeout(r, 5));
  assert.equal(calls.length, 2);
  assert.match(calls[1], /page=2/);
  assert.match(require("node:fs").readFileSync("pages/templates/index.wxml", "utf8"), /class="end" wx:if="\{\{items\.length&&!loadError\}\}" bindtap="more">[^]*<view class="templates-end" \/>/);
});

test("a templates page that fails to load waits for the reader, not a loop", async () => {
  const h = harness(), page = h.page("templates"), calls = [];
  const end = { inView: true, callback: null };
  page.createIntersectionObserver = () => ({
    relativeToViewport() { return this; },
    observe(_, callback) { end.callback = callback; if (end.inView) callback({ intersectionRatio: 1 }); },
    disconnect() {},
  });
  let toasts = 0;
  h.wx.showToast = () => toasts++;
  h.api.request = async (path) => {
    calls.push(path);
    if (calls.length > 10) return new Promise(() => {}); // a loop: stop answering, so the test fails instead of hanging
    if (/page=2/.test(path)) throw new Error("网络异常");
    return { items: Array.from({ length: 10 }, (_, i) => ({ id: "t" + i, data: { cover: "/c.jpg" } })), total: 30 };
  };
  page.onReady();
  await page.load();
  await new Promise((r) => setTimeout(r, 20));
  assert.equal(calls.length, 2, "one try at the next page");
  assert.equal(toasts, 1);
  end.callback({ intersectionRatio: 1 }); // the reader scrolls to the end again
  await new Promise((r) => setTimeout(r, 20));
  assert.equal(calls.length, 3, "tried again only when asked");
});
