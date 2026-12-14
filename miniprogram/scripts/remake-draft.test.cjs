const test = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const tick = () => new Promise(setImmediate);
const tap = (index) => ({ currentTarget: { dataset: { index } } });
const job = { id: "j", status: "succeeded", resultAssetId: "orig", input: {
  kind: "import", purpose: "remake", prompt: "一键复刻：我上传的视频", sourceId: "uorig", duration: 10, assets: [],
} };
const video = {
  id: "v", name: "视频", kind: "video", referenceTypes: ["image", "video"], modes: ["omni_ref"],
  ratios: ["9:16", "16:9"], durations: [5, 10], resolutions: ["720p", "1080p"], settings: {},
};
const breakdown = {
  subjects: [{ name: "女生", kind: "person", look: "长发", when: "0-10秒" }],
  shots: [{ scene: "窗边", action: "【女生】转身", camera: "中景", start: 0, end: 10 }],
};
function fixture({ chat = true } = {}) {
  const h = harness(), p = h.page("task-detail"), calls = [], drafts = [], videos = [], clips = [];
  const models = [video, ...(chat ? [{ id: "chat", kind: "chat", name: "编剧" }] : [])];
  h.service("../utils/config-cache").loadConfig = async () => ({ models });
  h.service("hot-breakdown").fetchBreakdown = async () => breakdown;
  h.service("hot-import").remakeBrief = async (id, seconds, limit, count, swaps, pictures) => {
    drafts.push({ id, seconds, limit, count, swaps, pictures });
    return { prompt: count ? "编辑@视频1 换成@图片1" : "参考@视频1 侧身转向窗户", width: 1200, height: 800 };
  };
  h.service("reference-clip").referenceClip = async () => { clips.push("clip"); return "clip"; };
  h.service("request").request = async (url, method, input) => {
    calls.push({ url, input });
    throw Error(url);
  };
  h.api.submitInput = async (input, channel) => {
    assert.equal(channel, "remake");
    videos.push(input);
    return { id: "video", status: "queued", input };
  };
  p.setData({ job });
  const enter = async () => {
    await Promise.all([p.loadSwaps(), p.loadRemakeModels()]);
    await tick();
  };
  return { h, p, calls, drafts, videos, clips, enter };
}

test("remake text uses page scrolling for both the folded preview and the full editor", () => {
  const fs = require("node:fs");
  const markup = fs.readFileSync("pages/task-detail/index.wxml", "utf8");
  const card = markup.slice(markup.indexOf('class="detail-card remake-draft"'), markup.indexOf('class="remake-specs"'));
  assert.match(card, /<view wx:if="{{draftFolded}}"[^>]*bindtap="expandRemake"[^>]*>{{remakePrompt}}<\/view>/);
  const editor = card.match(/<textarea\b[\s\S]*?\/>/)?.[0] || "";
  for (const name of ["wx:else", "auto-height", "always-embed", 'bindinput="editRemakePrompt"'])
    assert.ok(editor.includes(name), name);
  assert.doesNotMatch(card, /catchtouchmove|<scroll-view|draft-expanded|model-picker|优化|optimize/i);
  const css = fs.readFileSync("pages/task-detail/prompt.wxss", "utf8");
  const style = css.match(/\.draft-text\s*\{([^}]+)\}/)[1];
  assert.doesNotMatch(style, /(?:^|\s)(?:max-)?height\s*:|overflow/);
});

test("long server prompt survives expand, editing, collapse, page return and generation", async () => {
  const { h, p, enter, videos } = fixture();
  const text = "@视频1\n" + "中景，固定镜头。🎬\n\n".repeat(80) + "最后一秒";
  h.service("hot-import").remakeBrief = async () => ({ prompt: text });
  await enter();
  assert.equal(p.data.draftFolded, true);
  p.expandRemake();
  assert.equal(p.data.draftFolded, false);
  assert.equal(p.data.remakePrompt, text);
  const edited = text + "，镜头拉远";
  p.editRemakePrompt({ detail: { value: edited } });
  assert.equal(p.data.draftFolded, false);
  p.expandRemake();
  await enter();
  assert.equal(p.data.draftFolded, true);
  assert.equal(p.data.remakeCount, Array.from(edited).length);
  await p.generateRemake();
  assert.equal(videos[0].prompt, edited);
});

test("typing past the preview threshold never replaces the active editor", async () => {
  const { p, enter } = fixture({ chat: false });
  await enter();
  for (const n of [90, 91, 20000, 89, 0]) {
    p.editRemakePrompt({ detail: { value: "字".repeat(n) } });
    assert.equal(p.data.draftFolded, false);
    assert.equal(p.data.remakeCount, n);
  }
});

test("ready task uses the server draft without a chat request; only Generate clips and submits the reviewed draft", async () => {
  const { h, p, calls, drafts, videos, clips, enter } = fixture();
  await enter();
  assert.deepEqual(calls, []);
  assert.equal(p.data.remakePrompt, "参考@视频1 侧身转向窗户");
  assert.equal(videos.length + clips.length + h.nav.length, 0);
  p.editRemakePrompt({ detail: { value: "我修改的@视频1 🎬" } });
  await enter();
  assert.equal(drafts.length, 1);
  assert.deepEqual(calls, []);
  assert.equal(p.data.remakeCount, Array.from(p.data.remakePrompt).length);
  const resolution = p.data.remakeSpecs.findIndex((s) => s.key === "resolution");
  await p.changeRemakeSpec({ ...tap(resolution), detail: { value: "1" } });
  assert.equal(drafts.length, 1);
  await p.generateRemake();
  assert.equal(videos.length, 1);
  assert.equal(videos[0].prompt, "我修改的@视频1 🎬");
  assert.equal(videos[0].ratio, "16:9");
  assert.equal(videos[0].resolution, "1080p");
  assert.equal(videos[0].feature, "remake");
  assert.deepEqual(Array.from(videos[0].assets), ["clip"]);
  assert.equal(h.nav[0].url, "/pages/task-detail/index?id=video");
});

test("changing the mapped photo updates the prompt and references without a chat job", async () => {
  const { h, p, calls, drafts, videos, enter } = fixture();
  await enter();
  assert.deepEqual(calls, []);
  h.api.chooseReferenceFile = async () => ({ path: "picked" });
  h.api.upload = async () => ({ id: "face", data: { type: "image/jpeg", url: "photo" } });
  await p.uploadSwap(tap(0));
  await tick();
  assert.deepEqual(calls, []);
  assert.equal(p.data.remakeLabels.face, "图片1");
  assert.equal(drafts.at(-1).swaps[0].name, "女生");
  assert.equal(p.data.remakePrompt, "参考@视频1 换成@图片1");
  assert.deepEqual(calls, []);
  await p.generateRemake();
  assert.deepEqual(Array.from(videos[0].assets), ["clip", "face"]);
  assert.equal(videos[0].prompt, p.data.remakePrompt);
  await p.clearSwap(tap(0));
  await tick();
  assert.equal(drafts.at(-1).count, 0);
  assert.doesNotMatch(p.data.remakePrompt, /图片1/);
  p.onUnload();
});

test("cancelling a change keeps the user's edits", async () => {
  const { p, calls, enter } = fixture();
  await enter();
  p.editRemakePrompt({ detail: { value: "保留手写文字" } });
  await p.changeRemakeSpec({ ...tap(0), detail: { value: "0" } });
  await tick();
  assert.equal(p.data.remakePrompt, "保留手写文字");
  assert.equal(p.data.remakeSpecs[0].value, 10);
  assert.deepEqual(calls, []);
});

test("a late draft never replaces a newer selection; no chat model still allows editing", async () => {
  const { h, p, videos, clips } = fixture({ chat: false });
  let finish;
  h.service("hot-import").remakeBrief = () => new Promise((resolve) => { finish = resolve; });
  await p.loadSwaps();
  const opening = p.loadRemakeModels();
  await tick();
  assert.equal(p.data.draftLoading, true);
  await p.generateRemake();
  assert.equal(clips.length, 0);
  h.service("hot-import").remakeBrief = async () => ({ prompt: "新选择 @视频1" });
  await p.refreshRemake(true);
  finish({ prompt: "过期草稿" });
  await opening;
  assert.equal(p.data.remakePrompt, "新选择 @视频1");
  p.editRemakePrompt({ detail: { value: "" } });
  await p.generateRemake();
  assert.equal(videos.length, 0);
  assert.equal(p.data.busy, false);
});

test("changing the duration refreshes the timed draft and generation uses the displayed choices", async () => {
  const { p, videos, drafts, enter } = fixture({ chat: false });
  await enter();
  const change = (key, index) => p.changeRemakeSpec({
    ...tap(p.data.remakeSpecs.findIndex((spec) => spec.key === key)), detail: { value: String(index) },
  });
  await change("duration", 0);
  assert.equal(drafts.at(-1).seconds, 5);
  await change("ratio", 0);
  assert.equal(drafts.length, 2);
  await p.generateRemake();
  assert.equal(videos[0].duration, 5);
  assert.equal(videos[0].ratio, "9:16");
});

test("a removed replacement stays removed when the breakdown is refreshed", async () => {
  const { p, h, enter, drafts } = fixture({ chat: false });
  await enter();
  h.api.chooseReferenceFile = async () => ({ path: "picked" });
  h.api.upload = async () => ({ id: "face", data: { type: "image/jpeg", url: "photo" } });
  await p.uploadSwap(tap(0));
  await tick();
  await p.clearSwap(tap(0));
  h.service("hot-breakdown").rerunBreakdown = async () => breakdown;
  await p.retryBreakdown();
  assert.equal(p.data.swaps[0].pick, "");
  assert.equal(drafts.at(-1).pictures.length, 0);
});

test("an invalid reference in a manual draft cannot submit the wrong material", async () => {
  const { p, enter, clips, videos } = fixture({ chat: false });
  await enter();
  p.editRemakePrompt({ detail: { value: "把 @视频1 里面的女生改成 @图片3" } });
  await p.generateRemake();
  assert.equal(clips.length + videos.length, 0);
  assert.match(p.data.remakePrompt, /图片3/);
});
