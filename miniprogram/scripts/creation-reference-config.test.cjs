const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const asset = (id, type = "image", mb = 1) => ({
  id,
  data: {
    type: type + "/test",
    size: mb * 1024 * 1024,
    url: "/media/test",
    name: id,
  },
});
const base = {
  id: "configured",
  name: "配置模型",
  kind: "image",
  resolutions: ["2k"],
  ratios: ["1:1"],
  modes: ["t2i", "i2i"],
  referenceTypes: ["image"],
  settings: { maxRefImages: 8, maxRefImageSizeMB: 2 },
};
async function editor(model = base) {
  const h = harness(),
    page = h.page("create");
  page.setData({ kind: model.kind });
  h.api.request = async () => ({ models: [model] });
  await page.loadModels();
  return { h, page };
}
const event = (kind) => ({ currentTarget: { dataset: { kind } } });

test("sixth reference is allowed when backend permits eight images", async () => {
  const { h, page } = await editor();
  let uploads = 0;
  h.api.chooseReferenceFile = async () => ({ path: "new.jpg", size: 1024 });
  h.api.upload = async () => {
    uploads++;
    return asset("new");
  };
  page.setData({
    assets: Array.from({ length: 5 }, (_, i) => asset(String(i))),
  });
  await page.addAsset(event("image"));
  assert.equal(uploads, 1);
  assert.equal(page.data.assets.length, 6);
  assert.equal(page.data.maxReferences, 8);
});
test("oversize references are rejected before upload according to model configuration", async () => {
  const { h, page } = await editor();
  let uploads = 0;
  h.api.chooseReferenceFile = async () => ({
    path: "large.jpg",
    size: 3 * 1024 * 1024,
  });
  h.api.upload = async () => {
    uploads++;
    return asset("new");
  };
  await page.addAsset(event("image"));
  assert.equal(uploads, 0);
  assert.equal(page.data.assets.length, 0);
});
test("text-only models hide and reject reference uploads", async () => {
  const { h, page } = await editor({
    ...base,
    referenceTypes: [],
    modes: ["t2i"],
  });
  let pickers = 0;
  h.api.chooseReferenceFile = async () => {
    pickers++;
  };
  page.showAssets();
  await page.addAsset(event("image"));
  assert.equal(page.data.allowImage, false);
  assert.equal(page.data.assetsOpen, false);
  assert.equal(pickers, 0);
});
test("updated backend limits preserve materials but prevent invalid submissions", async () => {
  const { h, page } = await editor();
  let submitted = 0;
  h.api.submitInput = async () => {
    submitted++;
    return { id: "job" };
  };
  page.setData({
    assets: [asset("a"), asset("b")],
    prompt: "我的画面",
    hasPrompt: true,
  });
  h.api.request = async () => ({
    models: [{ ...base, settings: { maxRefImages: 1 } }],
  });
  await page.loadModels();
  await page.generate();
  assert.equal(page.data.assets.length, 2);
  assert.equal(submitted, 0);
});
test("video references always go through 全能参考; a model without it is text-only", async () => {
  // A model offering every mode still sends 全能参考 for one image.
  const full = await editor({ ...base, kind: "video", modes: ["t2v", "i2v", "keyframe", "omni_ref"], durations: [5] });
  let input;
  full.h.api.submitInput = async (value) => { input = value; return { id: "job" }; };
  full.page.setData({ assets: [asset("a")], prompt: "转场", hasPrompt: true });
  await full.page.generate();
  assert.equal(input.mode, "omni_ref");
  // Text only stays 文生视频 (a fresh editor: the first one has submitted).
  const text = await editor({ ...base, kind: "video", modes: ["t2v", "i2v", "keyframe", "omni_ref"], durations: [5] });
  input = undefined;
  text.h.api.submitInput = async (value) => { input = value; return { id: "job" }; };
  text.page.setData({ assets: [], prompt: "转场", hasPrompt: true });
  await text.page.generate();
  assert.equal(input.mode, "t2v");
  // 首尾帧-only: no references can be added, so 图生视频/首尾帧 never appear.
  const { h, page } = await editor({ ...base, kind: "video", modes: ["keyframe"], durations: [5] });
  assert.equal(page.data.allowImage, false);
  assert.equal(page.data.maxReferences, 0);
  let sent;
  h.api.submitInput = async (value) => { sent = value; return { id: "job" }; };
  page.setData({ assets: [asset("a"), asset("b")], prompt: "转场", hasPrompt: true });
  await page.generate();
  assert.equal(sent, undefined);
});
test("upstream-constrained limits supplied by the backend take precedence", async () => {
  const { h, page } = await editor({
    ...base,
    referenceRules: { i2i: { image: { maxCount: 2, maxSizeMB: 1 } } },
  });
  let pickers = 0;
  page.setData({ assets: [asset("a"), asset("b")] });
  h.api.chooseReferenceFile = async () => {
    pickers++;
  };
  await page.addAsset(event("image"));
  assert.equal(page.data.maxReferences, 2);
  assert.equal(pickers, 0);
});

// 一键复刻 opened in the editor (调整后再生成): the original video goes cut to
// the model's reference limit and without sound; pictures go as they are.
test("the 一键复刻 preset sends the original as its reference clip", async () => {
  const model = { ...base, kind: "video", modes: ["t2v", "omni_ref"], durations: [10], referenceTypes: ["image", "video"], referenceRules: { omni_ref: { video: { maxCount: 3, maxSizeMB: 50, maxSeconds: 30 } } } };
  const { h, page } = await editor(model);
  let input;
  const clipped = [];
  h.service("reference-clip").referenceClip = async (id, m) => { clipped.push([id, m.referenceRules.omni_ref.video.maxSeconds]); return id + "-clip"; };
  let details;
  h.api.submitInput = async (value, _channel, _quiet, said) => { input = value; details = said; return { id: "job" }; };
  page.setData({ feature: "remake", assets: [{ ...asset("orig", "video"), isVideo: true }, { ...asset("pic"), isImage: true }], prompt: "复刻", hasPrompt: true });
  await page.generate();
  assert.equal(input.feature, "remake");
  assert.deepEqual(Array.from(input.assets), ["orig-clip", "pic"]);
  assert.deepEqual(clipped, [["orig", 30]]);
  // Confirmed with what the editor shows: its references by number, and how the original goes.
  assert.deepEqual(Array.from(details.rows, (r) => r.label).slice(-2), ["参考图片", "参考视频"]);
  assert.deepEqual(Array.from(details.rows, (r) => r.value).slice(-2), ["图片1", "视频1"]);
  // The original is cut to the limit, so the limit is no warning (nor 「超过会被拒绝」).
  assert.deepEqual([...details.notes], ["原视频会去掉声音，按模型的参考上限截取后作为参考"]);
  // An original a little over the limit is cut to it, not refused as too long.
  input = undefined;
  h.service("../utils/navigation").resetNavigation(page); // back from the task
  const long = { ...asset("long", "video"), isVideo: true };
  long.data = { ...long.data, duration: 30.4 };
  page.setData({ assets: [long], remakeSource: { title: "t", duration: 30 } });
  await page.generate();
  assert.deepEqual(Array.from(input.assets), ["long-clip"]);
});
