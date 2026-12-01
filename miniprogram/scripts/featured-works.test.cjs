const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");
// 优秀作品 lives in a component shown inside the 模板 tab page; `visible`
// stands for the host's active flag.
const featured = (h) => { const c = h.component("components/featured-works"); c.self().visible = true; return c; };
const work = (id = "image") => ({ id, title: "优秀作品", kind: id === "video" ? "video" : "image", result: "https://fixture.test/1.png",
  results: id === "video" ? [] : [1, 2, 3, 4].map((n) => `https://fixture.test/${n}.png`), createdAt: "2026-11-15T00:00:00Z" });

test("featured pagination uses the shared compact horizontal layout", () => {
  const styles = fs.readFileSync("components/featured-works/index.wxss", "utf8");
  const template = fs.readFileSync("components/featured-works/index.wxml", "utf8");
  assert.match(styles, /@import "\.\.\/\.\.\/styles\/job-pagination\.wxss"/);
  assert.match(template, /class="job-pagination"/);
  assert.match(template, /第 \{\{page\}\} 页 · 共 \{\{total\}\} 个/);
});

test("featured videos use the approved short-video plugin", async () => {
  const template = fs.readFileSync("components/featured-works/index.wxml", "utf8");
  const app = JSON.parse(fs.readFileSync("app.json", "utf8"));
  const pack = app.subpackages.find((item) => item.root === "package-video");
  const player = JSON.parse(fs.readFileSync("package-video/pages/player/index.json", "utf8"));
  assert.deepEqual(pack.plugins.shortVideo, { version: "1.0.0", provider: "wxe82e33c7a0ea2129" });
  assert.equal(player.usingComponents["short-player"], "plugin://shortVideo/short-player");
  assert.match(fs.readFileSync("package-video/pages/player/index.wxml", "utf8"), /<short-player[^>]*src="\{\{work\.result\}\}"/);
  // The system bar (back, title) above; the plugin, which sizes itself to the
  // window height, in a box that tall (nothing cut off, fixed parts held)
  // ending above the home indicator.
  assert.equal(player.navigationStyle, "default");
  const css = fs.readFileSync("package-video/pages/player/index.wxss", "utf8");
  assert.match(css, /\.player-box \{[^}]*bottom: calc\(env\(safe-area-inset-bottom\) \+ 12px\);[^}]*height: 100vh;[^}]*transform: translateZ\(0\)/);
  assert.doesNotMatch(css, /\{[^}]*overflow: hidden/, "no rule clips the player: its progress bar was cut off");
  assert.match(fs.readFileSync("package-video/pages/player/index.wxml", "utf8"), /<view wx:elif="\{\{work\}\}" class="player-box"><short-player id="short-player"/);
  assert.doesNotMatch(template, /<video\b/);
  assert.match(template, /<t-popup wx:if="\{\{detail\}\}"/);
  const h = harness(), page = featured(h);
  page.setData({ works: [work("video")] });
  await page.open({ currentTarget: { dataset: { id: "video" } } });
  assert.match(h.nav.at(-1).url, /^\/package-video\/pages\/player\/index\?id=video&api=https%3A%2F%2Fmbygkj\.com$/);
  assert.equal(page.data.detail, null);
  // Back from the player, a video opens again (only one push while leaving).
  await page.open({ currentTarget: { dataset: { id: "video" } } });
  assert.equal(h.nav.length, 1, "a double tap opens one player");
  page.pageLifetimes.show.call(page);
  await page.open({ currentTarget: { dataset: { id: "video" } } });
  assert.equal(h.nav.length, 2, "the second visit opens");
  // It plays alone: the 模板 view shows its featured template as a cover.
  assert.doesNotMatch(fs.readFileSync("pages/templates/index.wxml", "utf8"), /<video[\s/>]/);
});

test("the plugin player validates its API, refreshes signed URLs and follows page lifecycle", async () => {
  const h = harness(), page = h.page("../package-video/pages/player"), calls = [], actions = [];
  page.selectComponent = () => ({ play: () => actions.push("play"), pause: () => actions.push("pause"), stop: () => actions.push("stop") });
  h.wx.setNavigationBarTitle = () => {};
  h.wx.request = (o) => { calls.push(o.url); o.success({ statusCode: 200, data: { ...work("video"), result: "/media/result.mp4" } }); };
  page.onLoad({ id: "a".repeat(32), api: encodeURIComponent("https://mbygkj.com") });
  assert.equal(page.data.canRetry, true, "a featured work can be fetched again");
  await page.load();
  assert.equal(calls[0], "https://mbygkj.com/api/featured-works/" + "a".repeat(32));
  assert.equal(page.data.work.result, "https://mbygkj.com/media/result.mp4");
  assert.deepEqual(actions, ["play"]);
  page.onHide(); page.onShow();
  assert.deepEqual(actions, ["play", "pause", "play"]);
  page.loadedAt -= 11 * 60 * 1000;
  page.onShow();
  await new Promise(setImmediate);
  assert.equal(calls.length, 2);
  page.onUnload();
  assert.deepEqual(actions, ["play", "pause", "play", "play", "stop"]);
});

test("leaving the page keeps a picture popup", async () => {
  const h = harness(), service = h.service("featured-works"), page = featured(h);
  service.featuredPage = async () => ({ items: [], total: 0 });
  service.featuredDetail = async () => work();
  await page.open({ currentTarget: { dataset: { id: "image" } } });
  page.hide();
  assert.equal(page.data.detail.id, "image");
});

test("featured works display mixed media, filters and paginates without login", async () => {
  const h = harness(), service = h.service("featured-works"), page = featured(h);
  const calls = [];
  service.featuredPage = async (number, kind) => { calls.push([number, kind]); return { items: [work(), work("video")], total: 25 }; };
  await page.load();
  assert.equal(page.data.works.length, 2);
  assert.equal(page.data.works[1].kind, "video");
  page.next();
  await new Promise(setImmediate);
  assert.deepEqual(calls.at(-1), [2, "video"], "全部 asks for videos only");
  page.choose({ currentTarget: { dataset: { kind: "image" } } });
  await new Promise(setImmediate);
  assert.deepEqual(calls.at(-1), [1, "image"]);
  assert.equal(h.loginCount(), 0);
});

test("late featured lists cannot overwrite a newer filter or a hidden page", async () => {
  const h = harness(), service = h.service("featured-works"), page = featured(h);
  let release;
  service.featuredPage = () => new Promise((resolve) => { release = resolve; });
  const first = page.load();
  service.featuredPage = async () => ({ items: [work("video")], total: 1 });
  page.choose({ currentTarget: { dataset: { kind: "video" } } });
  await new Promise(setImmediate);
  release({ items: [work()], total: 99 });
  await first;
  assert.equal(page.data.works[0].kind, "video");
  service.featuredPage = () => new Promise((resolve) => { release = resolve; });
  const pending = page.load();
  page.hide();
  release({ items: [], total: 0 });
  await pending;
  assert.equal(page.data.works[0].kind, "video");
});

test("public image previews retain all four results and close on withdrawal", async () => {
  const h = harness(), service = h.service("featured-works"), page = featured(h);
  service.featuredDetail = async () => work();
  service.featuredPage = async () => ({ items: [], total: 0 });
  await page.open({ currentTarget: { dataset: { id: "image" } } });
  assert.equal(page.data.detail.results.length, 4);
  let shown;
  h.wx.previewImage = (value) => { shown = value; };
  await page.preview({ detail: { index: 2 } });
  assert.equal(shown.current, work().results[2]);
  assert.equal(shown.urls.length, 4);
  service.featuredDetail = async () => { throw new Error("作品已下架"); };
  await page.preview({ detail: { index: 0 } });
  assert.equal(page.data.detail, null);
});

test("late detail responses cannot open a popup after leaving", async () => {
  const h = harness(), service = h.service("featured-works"), page = featured(h);
  let release;
  service.featuredDetail = () => new Promise((resolve) => { release = resolve; });
  const pending = page.open({ currentTarget: { dataset: { id: "video" } } });
  page.hide();
  release(work("video"));
  await pending;
  assert.equal(page.data.detail, null);
  assert.equal(page.data.opening, "");
});

test("my common functions open the 优秀 tab, not a new page", () => {
  const h = harness(), page = h.page("mine"), switches = [];
  h.wx.switchTab = (options) => switches.push(options);
  assert.ok(page.data.menus.some((item) => item.mode === "featured-works" && item.label === "优秀作品"));
  page.menu({ currentTarget: { dataset: { mode: "featured-works" } } });
  assert.equal(h.nav.length, 0);
  assert.equal(switches[0].url, "/pages/templates/index");
  assert.equal(h.service("../utils/featured-mode").featuredOn(), true);
});

test("page changes clear the previous page cards while the next page is loading", async () => {
  const h = harness(), service = h.service("featured-works"), page = featured(h);
  service.featuredPage = async () => ({ items: [work()], total: 25 });
  await page.load();
  let release;
  service.featuredPage = () => new Promise((resolve) => { release = resolve; });
  page.next();
  assert.equal(page.data.page, 2);
  assert.equal(page.data.works.length, 0);
  release({ items: [work("video")], total: 25 });
  await new Promise(setImmediate);
  assert.equal(page.data.works[0].id, "video");
});

test("coming back from a preview shows the list and popup as they were, without reloading", async () => {
  const h = harness(), service = h.service("featured-works"), page = featured(h);
  let calls = 0;
  service.featuredPage = async () => { calls++; return { items: [work()], total: 1 }; };
  service.featuredDetail = async () => work();
  page.show();
  await new Promise(setImmediate);
  await page.open({ currentTarget: { dataset: { id: "image" } } });
  page.hide(); // the native preview hides the page
  page.show();
  await new Promise(setImmediate);
  assert.equal(calls, 1, "no reload: the covers stay as they were");
  assert.equal(page.data.detail.id, "image", "the open popup stays");
  assert.equal(page.data.loading, false);
  // After a while the covers' signatures run out: the list loads again.
  page.hide();
  page.self().loaded.at -= 11 * 60 * 1000;
  page.show();
  await new Promise(setImmediate);
  assert.equal(calls, 2);
});

test("a refresh cut short by leaving runs again on return", async () => {
  const h = harness(), service = h.service("featured-works"), page = featured(h);
  let calls = 0, release;
  service.featuredPage = async () => { calls++; return { items: [work()], total: 1 }; };
  page.show();
  await new Promise(setImmediate);
  service.featuredPage = () => { calls++; return new Promise((resolve) => { release = resolve; }); };
  const pending = page.refresh();
  page.hide();
  release({ items: [], total: 0 });
  await pending;
  service.featuredPage = async () => { calls++; return { items: [work("video")], total: 1 }; };
  page.show();
  await new Promise(setImmediate);
  assert.equal(calls, 3);
  assert.equal(page.data.loading, false);
  assert.equal(page.data.works[0].id, "video");
});
