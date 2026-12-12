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
function fixture({ paid = false, chat = true } = {}) {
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
    if (url === "/jobs/quote") return { units: paid ? 32 : 0, perToken: true, billingEnabled: true, sufficient: true, availableUnits: 500 };
    if (url === "/jobs") return { id: "script", status: "succeeded",
      result: input.prompt.includes("换成@图片1") ? "编辑@视频1 人物来自@图片1" : "参考@视频1 优化后" };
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

test("ready task prepares and optimizes in place once; only Generate clips and submits the reviewed draft", async () => {
  const { h, p, calls, drafts, videos, clips, enter } = fixture();
  await enter();
  assert.deepEqual(calls.map((x) => x.url), ["/jobs/quote", "/jobs"]);
  assert.match(calls[0].input.prompt, /窗边.*转身/);
  assert.equal(p.data.remakePrompt, "参考@视频1 优化后");
  assert.equal(p.data.optimized, true);
  assert.equal(videos.length + clips.length + h.nav.length, 0);
  p.editRemakePrompt({ detail: { value: "我修改的@视频1 🎬" } });
  await enter();
  assert.equal(drafts.length, 1);
  assert.equal(calls.length, 2);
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

test("an inline price needs one explicit approval; switching the mapped photo drops the prior quote", async () => {
  const { h, p, calls, drafts, videos, enter } = fixture({ paid: true });
  await enter();
  assert.equal(p.data.optimizePrice, "最多 0.32 积分");
  assert.deepEqual(calls.map((r) => r.url), ["/jobs/quote"]);
  h.api.chooseReferenceFile = async () => ({ path: "picked" });
  h.api.upload = async () => ({ id: "face", data: { type: "image/jpeg", url: "photo" } });
  await p.uploadSwap(tap(0));
  await tick();
  assert.equal(calls.length, 2);
  assert.equal(p.data.remakeLabels.face, "图片1");
  assert.equal(drafts.at(-1).swaps[0].name, "女生");
  assert.equal(calls[1].url, "/jobs/quote");
  assert.match(calls[1].input.prompt, /编辑@视频1 换成@图片1/);
  p.optimizeRemake();
  p.optimizeRemake();
  await tick();
  assert.equal(calls.filter((r) => r.url === "/jobs").length, 1);
  assert.equal(calls[2].input.expectedCostUnits, 32);
  assert.equal(p.data.remakePrompt, "编辑@视频1 人物来自@图片1");
  await p.generateRemake();
  assert.deepEqual(Array.from(videos[0].assets), ["clip", "face"]);
  assert.equal(videos[0].prompt, p.data.remakePrompt);
  await p.clearSwap(tap(0));
  await tick();
  assert.equal(drafts.at(-1).count, 0);
  assert.doesNotMatch(p.data.remakePrompt, /图片1/);
  p.onUnload();
});

test("typing cancels a pending price and cancelling a change keeps the user's edits", async () => {
  const { p, calls, enter } = fixture({ paid: true });
  await enter();
  p.editRemakePrompt({ detail: { value: "保留手写文字" } });
  await p.changeRemakeSpec({ ...tap(0), detail: { value: "0" } });
  await tick();
  assert.equal(p.data.remakePrompt, "保留手写文字");
  assert.equal(p.data.optimizePrice, "");
  assert.equal(p.data.remakeSpecs[0].value, 10);
  assert.equal(calls.length, 1);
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

test("broken AI output cannot lose selected references or overwrite the server draft", async () => {
  const { h, p, enter } = fixture();
  h.service("ai-script").writeScript = async () => "参考@视频1 改成@图片8";
  await enter();
  assert.equal(p.data.optimized, false);
  assert.match(p.data.optimizeError, /素材编号/);
  assert.equal(p.data.remakePrompt, "参考@视频1 侧身转向窗户");
});

test("unloading while a script quote is open does not submit or deduct anything", async () => {
  const { p, enter, calls } = fixture({ paid: true });
  await enter();
  p.onUnload();
  await tick();
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, "/jobs/quote");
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

test("a retry with cached paid script input still waits for approval and reuses the idempotency key", async () => {
  const { h, p, calls, enter } = fixture({ paid: true });
  await enter();
  const input = calls[0].input;
  h.storage.set("pending-remake-script", { fingerprint: JSON.stringify(input), key: "first", input: { ...input, expectedCostUnits: 32 } });
  let key;
  const original = h.service("request").request;
  h.service("request").request = (...args) => {
    if (args[0] === "/jobs") key = args[3];
    return original(...args);
  };
  await p.refreshRemake(true);
  await tick();
  assert.equal(key, undefined);
  assert.equal(p.data.optimizePrice, "最多 0.32 积分");
  p.optimizeRemake();
  await tick();
  assert.equal(key, "first");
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
