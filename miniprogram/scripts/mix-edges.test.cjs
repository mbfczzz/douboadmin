const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const open = {
  enabled: true, maxVariants: 5, scriptLimit: 1000, rewrite: true,
  model: { id: "ai-mix", durations: [15, 30], resolutions: ["720p"], ratios: ["9:16"] },
  voiceModels: [],
};
const settle = () => new Promise(setImmediate);

// 开始混剪 waits for AI 改写: the job never goes with the text before it.
test("no mix is started while the text is being rewritten", async () => {
  const h = harness(), page = h.page("mix");
  let submits = 0, finish;
  h.api.request = async (path) => (path === "/mix/config" ? open : new Promise((r) => (finish = r)));
  h.api.submitInput = async () => (submits++, { id: "j" });
  await page.load();
  page.setData({ script: "原文", assets: [{ id: "v", data: { type: "video/mp4" } }] });
  const rewriting = page.rewrite();
  await page.generate();
  assert.equal(submits, 0);
  finish({ script: "改写后" });
  await rewriting;
  assert.equal(page.data.script, "改写后");
});

// 再编辑 of a job without music: the volume is the default, not its 0.
test("a job without music restores the default music volume", async () => {
  const h = harness(), page = h.page("mix");
  h.api.request = async () => open;
  h.storage.set("mix-draft", { kind: "mix", prompt: "", assets: [], duration: 15, ratio: "9:16", resolution: "720p", mix: { style: "clean", keepOriginalAudio: true, narration: false, captions: false, musicVolume: 0 } });
  page.onShow();
  await settle();
  assert.equal(page.data.musicVolume, 20);
});

// A server that now allows fewer versions: the choice comes down with it.
test("the count follows a smaller maxVariants", async () => {
  const h = harness(), page = h.page("mix");
  h.api.request = async () => open;
  await page.load();
  page.option({ currentTarget: { dataset: { field: "count", value: 5 } } });
  h.api.request = async () => ({ ...open, maxVariants: 3 });
  await page.load();
  assert.equal(page.data.count, 3);
  h.api.request = async () => ({ ...open, maxVariants: undefined });
  await page.load();
  assert.equal(page.data.count, 1);
});

// Restoring the materials again ends an upload in flight (it is cancelled
// with the list): the page is not left 上传中.
test("reloading the materials does not leave the page uploading", async () => {
  const h = harness(), page = h.page("mix");
  h.api.request = async (path) => (path === "/mix/config" ? open : { id: "v", data: { type: "video/mp4", url: "u" } });
  await page.load();
  page.setData({ uploading: true });
  page.restoreIds = ["v"];
  await page.retryAssets();
  assert.equal(page.data.uploading, false);
});

// The mix price is per second of the cut (per version in a batch).
test("the mix price is shown per second", async () => {
  const h = harness();
  await h.api.signIn();
  const asked = [];
  h.wx.showModal = async (o) => (asked.push(o.content), { confirm: true });
  h.wx.request = (o) => {
    if (o.url.endsWith("/jobs/quote")) return o.success({ statusCode: 200, data: { units: 3000, perSecond: true, billingEnabled: true, sufficient: true, availableUnits: 100000 } });
    return o.success({ statusCode: 202, data: { id: "j" } });
  };
  const input = { kind: "mix", model: "ai-mix", prompt: "", assets: ["v"], ratio: "9:16", resolution: "720p", duration: 30, voice: "", mix: { style: "clean", keepOriginalAudio: true, narration: false, captions: false, musicVolume: 0 } };
  await h.api.submitBatch(input, 3, "mix");
  assert.match(asked[0], /按秒 · 每秒 1 × 30 秒/);
  assert.match(asked[0], /生成数量 3 条 · 每条 30 积分/);
});
