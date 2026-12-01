const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { harness } = require("./harness.cjs");

// 微信审核 (播放、观看服务): every video plays on the approved plugin's page.
const PLAYER = "/package-video/pages/player/index";

// What a navigation handed the player: the url and the emitted video.
function handed(h) {
  const nav = h.nav.at(-1), sent = [];
  nav.success({ eventChannel: { emit: (name, data) => sent.push([name, { ...data }]) } });
  return { url: nav.url, sent };
}

test("no page plays a video outside the plugin, and the build check catches one", async () => {
  const { videoPlaybackErrors } = await import("./video-playback.mjs");
  assert.deepEqual(videoPlaybackErrors(process.cwd()), []);
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "video-check-"));
  fs.mkdirSync(path.join(dir, "pages"));
  fs.writeFileSync(path.join(dir, "pages", "a.wxml"), '<video-cover src="a" />\n<view><video\n  src="a" controls /></view>\n<live-player src="b" />\n<channel-live feed-id="c" />\n<!-- <video src="d"> -->\n');
  fs.writeFileSync(path.join(dir, "pages", "a.ts"), 'wx.previewMedia({ sources: [] });\nwx.createVideoContext("v");\n// never wx.previewMedia(...)\nwx.openChannelsActivity({ feedId: "f" });\n');
  const found = videoPlaybackErrors(dir).map((e) => e.split(": ")[0] + " " + e.split(": ")[1].split(" ")[0]);
  assert.deepEqual(found.sort(), ["pages/a.ts:1 wx.previewMedia", "pages/a.ts:2 wx.createVideoContext", "pages/a.ts:4 wx.openChannelsActivity", "pages/a.wxml:2 <video>", "pages/a.wxml:4 <live-player>", "pages/a.wxml:5 <channel-live>"]);
});

test("a video cover opens the player with its video, and again after coming back", () => {
  const h = harness(), cover = h.component("components/video-cover");
  cover.setData({ src: "https://cdn.test/a.mp4", cover: "https://cdn.test/a.jpg", title: "作品" });
  cover.play();
  assert.deepEqual(handed(h), { url: PLAYER, sent: [["video", { src: "https://cdn.test/a.mp4", title: "作品" }]] });
  cover.play();
  assert.equal(h.nav.length, 1, "a double tap opens one player");
  cover.pageLifetimes.show.call(cover);
  cover.play();
  assert.equal(h.nav.length, 2);
  // On a page, the cover locks the page: a quick tap on its own buttons opens nothing more.
  const onPage = harness(), host = {}, again = onPage.component("components/video-cover");
  onPage.pages.push(host);
  again.setData({ src: "https://cdn.test/b.mp4" });
  again.play();
  const nav = onPage.service("../utils/navigation");
  assert.equal(nav.openPage(host, { url: "/pages/create/index" }), false, "the page is locked until it shows again");
  assert.equal(onPage.nav.length, 1);
  const shapes = [];
  cover.triggerEvent = (name, detail) => shapes.push([name, { ...detail }]);
  cover.loaded({ detail: { width: 1080, height: 1920 } });
  assert.deepEqual(shapes, [["shape", { width: 1080, height: 1920 }]], "the first frame gives the video's shape");
});

test("the player plays a handed-over video, and says so when none comes", () => {
  let wait;
  const h = harness({ setTimeout: (f) => ((wait = f), 7), clearTimeout() {} });
  const page = h.page("../package-video/pages/player"), plays = [], titles = [];
  page.selectComponent = () => ({ play: () => plays.push("play") });
  h.wx.setNavigationBarTitle = (o) => titles.push(o.title);
  let listener;
  page.getOpenerEventChannel = () => ({ on: (name, f) => { assert.equal(name, "video"); listener = f; } });
  page.onLoad({});
  page.onShow();
  listener({ src: "https://cdn.test/a.mp4", title: "参考视频" });
  assert.equal(page.data.work.result, "https://cdn.test/a.mp4");
  assert.deepEqual([titles, plays, page.data.loading], [["参考视频"], ["play"], false]);
  // A tap on a play icon asked for it: it plays whatever the old 自动播放
  // setting says, and plays on after the app comes back.
  h.storage.set("autoplay-preference", false);
  page.onHide(); page.onShow();
  assert.deepEqual(plays, ["play", "play"]);
  // Opened without a video (a link to the page): an error, not a spinner.
  const lone = harness({ setTimeout: (f) => ((wait = f), 8), clearTimeout() {} }).page("../package-video/pages/player");
  lone.getOpenerEventChannel = () => ({ on() {} });
  lone.onLoad({});
  wait();
  assert.deepEqual([lone.data.loading, lone.data.loadError, lone.data.canRetry], [false, "视频地址无效，请返回重试", false], "nothing to fetch again");
  page.show({ src: "javascript:alert(1)" });
  assert.equal(page.data.loadError, "视频地址无效，请返回重试");
});

test("referenced videos in 任务详情, 创作 and Agent play on the plugin's page", () => {
  const clip = { id: "clip", isImage: false, isVideo: true, label: "视频1", data: { type: "video/mp4", url: "https://cdn.test/c.mp4", thumbnailUrl: "https://cdn.test/c.jpg" } };
  let h = harness();
  const detail = h.page("task-detail");
  detail.setData({ assets: [clip] });
  detail.previewChip({ currentTarget: { dataset: { id: "clip" } } });
  assert.deepEqual(handed(h).sent, [["video", { src: "https://cdn.test/c.mp4", title: "视频1" }]]);
  h = harness();
  const create = h.page("create");
  create.setData({ assets: [clip] });
  create.previewReference({ currentTarget: { dataset: { id: "clip" } } });
  assert.deepEqual(handed(h).sent, [["video", { src: "https://cdn.test/c.mp4", title: "参考视频" }]]);
  h = harness();
  const agent = h.page("agent");
  agent.setData({ materials: [clip] });
  agent.previewMaterial({ currentTarget: { dataset: { id: "clip" } } });
  assert.deepEqual(handed(h).sent, [["video", { src: "https://cdn.test/c.mp4", title: "视频1" }]]);
});

test("pages show videos as covers that open the player", () => {
  const read = (p) => fs.readFileSync(p, "utf8");
  for (const [page, cover] of [
    ["template-detail", /<video-cover wx:if="\{\{template\.data\.preview\}\}"[^>]*src="\{\{template\.data\.preview\}\}" cover="\{\{template\.data\.cover\}\}"/],
    ["hot-detail", /<video-cover\s+wx:if="\{\{video\.url\}\}"[^>]*src="\{\{video\.url\}\}"\s+cover="\{\{video\.cover\}\}"/],
    ["share", /<video-cover\s+wx:else[^>]*src="\{\{job\.result\}\}"\s+cover="\{\{job\.thumbnailUrl\}\}"/],
    ["shared-work", /<video-cover wx:else[^>]*src="\{\{work\.result\}\}" cover="\{\{work\.thumbnailUrl\}\}"/],
    ["task-detail", /<video-cover\s+wx:else[^>]*src="\{\{job\.result\}\}"\s+cover="\{\{job\.thumbnailUrl\}\}"[^>]*bind:shape="videoShape"/],
    ["remake", /<video-cover wx:if="\{\{video\.url\}\}"[^>]*src="\{\{video\.url\}\}" cover="\{\{video\.cover\}\}"/],
  ]) {
    assert.match(read(`pages/${page}/index.wxml`), cover, page);
    assert.equal(JSON.parse(read(`pages/${page}/index.json`)).usingComponents["video-cover"], "/components/video-cover/index", page);
  }
  // Nothing previews inline any more, so 设置 has no 作品预览自动播放.
  assert.doesNotMatch(read("pages/preferences/index.wxml"), /自动播放|data-field="autoplay"/);
  // The home page's featured template shows its cover; tapping opens the template.
  assert.match(read("pages/templates/index.wxml"), /bindtap="detail" hover-class="card-pressed">\n\s*<image class="hero-media" mode="aspectFill" src="\{\{hero\.data\.cover\}\}" \/>/);
});

// TEMPORARY: 开发版/体验版 try the player in three layouts (the drag test).
test("only test builds offer the layout switch, which cycles three layouts", () => {
  const build = (envVersion) => {
    const h = harness(), page = h.page("../package-video/pages/player");
    h.wx.getAccountInfoSync = () => ({ miniProgram: { envVersion } });
    page.onLoad({ id: "a".repeat(32), api: encodeURIComponent("https://mbygkj.com") });
    return page;
  };
  assert.equal(build("release").data.trial, false);
  const page = build("trial");
  assert.equal(page.data.trial, true);
  const seen = [];
  for (let i = 0; i < 3; i++) { page.switchLayout(); seen.push([page.data.layout, page.data.layoutName]); }
  assert.deepEqual(seen, [[1, "上移·无transform"], [2, "铺满"], [0, "上移"]]);
  const wxml = fs.readFileSync("package-video/pages/player/index.wxml", "utf8");
  assert.match(wxml, /class="player-box layout-\{\{layout\}\}"/);
  assert.match(wxml, /<view wx:if="\{\{trial&&work\}\}" class="layout-switch" bindtap="switchLayout">/);
});
