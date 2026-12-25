const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// 复刻模式 on 创作: a tab beside 编辑模式 with the 原片复刻 models alone. It
// needs an original and a picture, lets the way be chosen, and is sent as an
// edit with that way. A server from before it shows no such tab.
const WAYS = ["object_swap", "motion_transfer"];
const card = (id, name, recastModes) => ({ id, name, kind: "video", modes: ["video_edit"], settings: { remakeVideoEditEnabled: true }, durations: [5, 10, 30],
  resolutions: ["480p", "720p"], ratios: [], referenceTypes: ["video", "image"], ...(recastModes ? { recastModes } : {}) });
const video = { id: "v", data: { type: "video/mp4", duration: 9.2 }, isVideo: true }, picture = { id: "i", data: { type: "image/jpeg" }, isImage: true };
const tab = (page, kind) => page.mode({ currentTarget: { dataset: { kind } } });
const settled = async (page) => { for (let i = 0; page.data.modelsLoading && i < 100; i++) await new Promise((r) => setTimeout(r, 5)); };

function setup(on = true) {
  const h = harness(), page = h.page("create");
  const models = [card("edit", "HappyWan 编辑"), card("recast", "原片复刻", on && WAYS), card("creative", "原片复刻 创意改写", on && ["creative_recast"]),
    { ...card("plain", "视频"), modes: ["t2v", "omni_ref"], ratios: ["9:16"], settings: {} }];
  const options = { seconds: 10, models: { edit: 2, recast: 9, creative: 9 }, resolutions: {}, ...(on ? { recastModes: { recast: WAYS, creative: ["creative_recast"] } } : {}) };
  h.api.request = async (path) => (path === "/config" ? { models } : options);
  return { h, page, models, options };
}

test("复刻模式 lists the 原片复刻 models alone and is sent as an edit with the way chosen", async () => {
  const { h, page } = setup();
  page.setData({ kind: "video", prompt: "把女主换成@图片1", hasPrompt: true, assets: [picture, video] });
  await page.loadModels();
  assert.equal(page.data.recastOn, true, "its tab shows");
  tab(page, "recast");
  await settled(page);
  assert.deepEqual({ manualEdit: page.data.manualEdit, recast: page.data.recast, kind: page.data.kind }, { manualEdit: true, recast: true, kind: "video" });
  assert.deepEqual(Array.from(page.data.availableModels, (m) => m.id), ["recast", "creative"]);
  assert.deepEqual([...page.data.availableModels[0].recastModes], WAYS);
  assert.equal(page.data.modelError, "");
  const { creationInput, pricingInput } = h.service("../pages/create/input");
  const first = creationInput(page.data, page.data.availableModels[0]);
  assert.deepEqual({ mode: first.mode, feature: first.feature, way: first.recastMode, ratio: first.ratio, duration: first.duration, assets: [...first.assets] },
    { mode: "video_edit", feature: "video_edit", way: "object_swap", ratio: "", duration: 10, assets: ["v", "i"] }, "the model's first way until another is chosen");
  assert.equal(pricingInput(page.data).recastMode, undefined, "the way does not change the price");
  page.chooseWay({ currentTarget: { dataset: { value: "motion_transfer" } } });
  assert.equal(creationInput(page.data, page.data.availableModels[0]).recastMode, "motion_transfer");
  assert.equal(creationInput(page.data, page.data.availableModels[1]).recastMode, "creative_recast", "a model without that way works its own");
  // 编辑模式 is the other editors' alone, and sends no way.
  tab(page, "video_edit");
  await settled(page);
  assert.deepEqual({ manualEdit: page.data.manualEdit, recast: page.data.recast }, { manualEdit: true, recast: false });
  assert.deepEqual(Array.from(page.data.availableModels, (m) => m.id), ["edit"]);
  assert.equal(creationInput(page.data, page.data.availableModels[0]).recastMode, undefined);
  tab(page, "video");
  assert.deepEqual({ manualEdit: page.data.manualEdit, recast: page.data.recast }, { manualEdit: false, recast: false });
  page.onUnload();
});

test("复刻模式 asks for the original and a picture before it prices or makes anything", async () => {
  const { h, page } = setup();
  let sent = 0;
  const said = [];
  h.api.submitInput = async (_input, _c, _q, details) => { sent++; said.push(details.notes); return { id: "job" }; };
  h.api.error = (e) => said.push(e.message);
  h.wx.showToast = (o) => said.push(o.title);
  page.visible = true;
  page.setData({ kind: "video", prompt: "把女主换成图里的人", hasPrompt: true, assets: [video] });
  await page.loadModels();
  tab(page, "recast");
  await settled(page);
  const { updateEstimate } = h.service("../pages/create/estimate");
  updateEstimate(page, true);
  assert.equal(page.data.quoteText, "请再添加一张参考图");
  await page.generate();
  assert.equal(sent, 0);
  page.setData({ assets: [] });
  updateEstimate(page, true);
  assert.equal(page.data.quoteText, "请先添加原视频");
  // With both it goes out, and the dialog says it is slow.
  page.setData({ assets: [picture, video], prompt: "把女主换成@图片1" });
  await page.loadModels();
  await page.generate();
  assert.equal(sent, 1, said.join(" | "));
  assert.deepEqual([...said.at(-1)], ["复刻模式（物体替换）：时长和画幅跟随原片", "复刻模型生成较慢，一般要等十几到四十分钟"]);
  page.onUnload();
});

test("a plan sent over from the Agent's 复刻模式 opens here in it, with its way", async () => {
  const { h, page } = setup();
  h.storage.set("edit-draft", { kind: "video", mode: "video_edit", recast: "motion_transfer", prompt: "编辑@视频1，让@图片1的人做原片的动作", model: "recast", ratio: "", resolution: "720p", duration: 10, assets: [] });
  page.restoreAssets = async () => {};
  page.onShow();
  await settled(page);
  await page.loadModels();
  assert.deepEqual({ manualEdit: page.data.manualEdit, recast: page.data.recast, way: page.data.recastWay }, { manualEdit: true, recast: true, way: "motion_transfer" });
  assert.deepEqual(Array.from(page.data.availableModels, (m) => m.id), ["recast", "creative"]);
  page.onUnload();
});

test("a finished 复刻模式 video edited again opens in it too, with the way it was made", async () => {
  for (const feature of ["video_edit", "remake"]) {
    const { h, page } = setup();
    h.storage.set("edit-draft", { kind: "video", mode: "video_edit", feature, recastMode: "motion_transfer", prompt: "让@图片1的人做原片的动作", model: "recast", ratio: "", resolution: "720p", duration: 10, assets: [] });
    page.restoreAssets = async () => {};
    page.onShow();
    await settled(page);
    await page.loadModels();
    assert.deepEqual({ manualEdit: page.data.manualEdit, recast: page.data.recast, way: page.data.recastWay, model: page.data.model }, { manualEdit: true, recast: true, way: "motion_transfer", model: "recast" });
    page.onUnload();
  }
});

test("the counter shows how many words the 原片复刻 model takes, as the server checks it", async () => {
  const { page, options } = setup();
  options.promptLimits = { recast: 2000 };
  page.setData({ manualEdit: true, recast: true, kind: "video", prompt: "字".repeat(2001), assets: [picture, video] });
  await page.loadModels();
  assert.equal(page.data.maxPromptChars, 2000);
  tab(page, "video_edit");
  await settled(page);
  assert.equal(page.data.maxPromptChars, 20000, "another editor's own");
  page.onUnload();
});

test("a server from before 复刻模式 shows no such tab, its models among the editors", async () => {
  const { page } = setup(false);
  page.setData({ manualEdit: true, kind: "video", prompt: "换成@图片1", assets: [picture, video] });
  await page.loadModels();
  assert.equal(page.data.recastOn, false);
  assert.deepEqual(Array.from(page.data.availableModels, (m) => m.id), ["edit", "recast", "creative"]);
  page.onUnload();
});

test("published but not switched on in the admin: no 复刻模式 tab to lead nowhere", async () => {
  const { page, models } = setup();
  for (const m of models) if (m.recastModes) m.settings = {};
  page.setData({ kind: "video", prompt: "一只猫", hasPrompt: true });
  await page.loadModels();
  assert.equal(page.data.recastOn, false);
  page.onUnload();
});
