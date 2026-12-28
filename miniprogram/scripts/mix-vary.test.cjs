const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const plain = (v) => JSON.parse(JSON.stringify(v));
const tap = (dataset) => ({ currentTarget: { dataset } });
const now = { enabled: true, maxVariants: 10, maxPlans: 5, pieces: [1.5, 2, 2.5, 3], captionPlaces: ["bottom", "middle", "top"], captionStyles: ["classic"], postCopy: true,
  model: { id: "ai-mix", durations: [15, 30], resolutions: ["720p"], ratios: ["9:16"] }, voiceModels: [] };

async function open(config) {
  const h = harness(), page = h.page("mix"), sent = [];
  h.api.request = async (path) => (path === "/mix/config" ? config : {});
  h.api.submitInput = async (input) => (sent.push(plain(input)), { id: "a" });
  h.api.submitBatch = async (input, count) => (sent.push([plain(input), count]), [{ id: "a" }]);
  h.wx.showToast = () => {};
  h.api.openTask = () => {}; // stays here, to send again
  await page.load();
  page.setData({ auto: false, assets: [{ id: "v1", data: { type: "video/mp4" } }] });
  return { h, page, sent };
}

test("nothing is left to chance until it is chosen, and only what is on goes", async () => {
  const { page, sent } = await open(now);
  await page.generate();
  assert.equal(sent[0].mix.vary, undefined);
  assert.equal(sent[0].mix.captionPlace, undefined);
  page.option(tap({ field: "piece", value: 1.5 }));
  for (const field of ["order", "flip", "filter", "filter"]) page.vary(tap({ field }));
  page.setFeature("captions", true);
  page.setData({ script: "你好" });
  page.option(tap({ field: "captionPlace", value: "top" }));
  await page.generate();
  assert.deepEqual(sent[1].mix.vary, { piece: 1.5, order: true, flip: true });
  assert.equal(sent[1].mix.captionPlace, "top");
});

test("a choice that another rules out is said, and not sent", async () => {
  const { page, sent } = await open(now), said = [];
  page.vary(tap({ field: "order" }));
  page.vary(tap({ field: "transitions" }));
  page.setData({ script: "你好" });
  page.setFeature("arrange", true);
  page.option(tap({ field: "style", value: "cinematic" }));
  await page.generate();
  assert.equal(sent[0].mix.vary, undefined);
  page.setData({ busy: false });
  page.vary(tap({ field: "order" }));
  assert.equal(page.data.varied.order, true, "left as it was");
  page.setFeature("arrange", false);
  await page.generate();
  assert.deepEqual(sent[1].mix.vary, { order: true });
  assert.deepEqual(said, []);
});

test("an older server is sent nothing it does not know", async () => {
  const { page, sent } = await open({ ...now, pieces: undefined, captionPlaces: undefined, postCopy: undefined, maxPlans: undefined, maxVariants: 5 });
  assert.deepEqual(plain(page.data.pieces), []);
  page.setData({ piece: 2, captions: true, script: "你好", captionPlace: "top", varied: { ...page.data.varied, flip: true }, count: 10 });
  await page.load();
  assert.equal(page.data.count, 5);
  await page.generate();
  assert.equal(sent[0][0].mix.vary, undefined);
  assert.equal(sent[0][0].mix.captionPlace, undefined);
});

test("a job edited again has its own choices", async () => {
  const { h, page } = await open(now);
  h.wx.getStorageSync = (key) => (key === "mix-draft" ? { kind: "mix", prompt: "", assets: [], ratio: "9:16", resolution: "720p", duration: 30,
    mix: { style: "clean", keepOriginalAudio: true, narration: false, captions: true, captionPlace: "middle", vary: { piece: 3, zoom: true } } } : "");
  page.onShow();
  assert.equal(page.data.piece, 3);
  assert.equal(page.data.captionPlace, "middle");
  assert.deepEqual(plain(page.data.varied), { order: false, transitions: false, filter: false, zoom: true, flip: false });
});

test("posting copy is written from the script, read, then copied", async () => {
  const { h, page } = await open(now), asked = [], copied = [];
  h.api.request = async (path, method, body) => (asked.push([path, method, plain(body)]), { title: "山脚下的咖啡", topics: ["咖啡", "周末"], deal: "现磨 18 元" });
  h.wx.showModal = (o) => o.success({ confirm: true });
  h.wx.setClipboardData = ({ data }) => copied.push(data);
  await page.postCopy();
  assert.deepEqual(asked, [], "nothing to write from");
  page.setData({ script: "山脚小店，现磨咖啡 18 元" });
  await page.postCopy();
  assert.deepEqual(asked, [["/mix/copy", "POST", { script: "山脚小店，现磨咖啡 18 元" }]]);
  assert.deepEqual(copied, ["山脚下的咖啡\n#咖啡 #周末\n现磨 18 元"]);
  assert.equal(page.data.copying, false);
});

test("电影色调 takes other transitions only where its pieces are too short to fade", async () => {
  const { page, sent } = await open(now);
  page.option(tap({ field: "style", value: "cinematic" }));
  for (const [piece, pool, free] of [[0, null, false], [1.5, null, true], [2, null, false], [0, { piece: 1 }, true], [1.5, { piece: 3 }, false]]) {
    page.setData({ piece, pool, busy: false, varied: { ...page.data.varied, transitions: false } });
    page.vary(tap({ field: "transitions" }));
    assert.equal(page.data.varied.transitions, free, JSON.stringify([piece, pool]));
  }
  page.setData({ piece: 1.5, pool: null, varied: { ...page.data.varied, transitions: true } });
  await page.generate();
  assert.deepEqual(sent[0].mix.vary, { piece: 1.5, transitions: true });
});
