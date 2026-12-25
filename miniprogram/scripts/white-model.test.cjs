const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");

// 视频转白模: a tile of the 创作 page that opens the editor as an edit of one
// video (编辑模式) with the prompt written; upload, models, price and
// generation are the editor's own.
const editor = { id: "edit", name: "编辑", kind: "video", modes: ["video_edit"], settings: { remakeVideoEditEnabled: true },
  durations: [5, 10], resolutions: ["480p", "720p"], ratios: [], referenceTypes: ["video", "image"] };
const plain = { ...editor, id: "ref", name: "参考", modes: ["omni_ref"], settings: {} };
const video = { id: "v", data: { type: "video/mp4", size: 1024, duration: 9.2, url: "https://oss/v.mp4" } };

function open() {
  const h = harness(), page = h.page("create");
  h.api.request = async (path) =>
    path === "/config" ? { models: [plain, editor] } : path.startsWith("/agent/edit-options/") ? { seconds: 10, models: { edit: 1 }, resolutions: { edit: ["720p"] } } : {};
  page.onLoad({ feature: "whitemodel" });
  return { h, page };
}

test("the tile opens the editor as an edit with the prompt written", async () => {
  const studio = harness().page("studio");
  const tile = studio.data.tools.find((t) => t.key === "whitemodel");
  assert.deepEqual([tile.title, tile.url], ["视频转白模", "/pages/create/index?feature=whitemodel"]);
  const { page } = open();
  const d = page.data;
  assert.deepEqual([d.featureTitle, d.kind, d.manualEdit, d.featureFixed, d.featureUpload, d.featureScript], ["视频转白模", "video", true, true, "上传视频", false]);
  assert.match(d.prompt, /^把视频中的所有人物替换成纯白色的人体模型（白模）/);
  assert.equal(d.hasPrompt, true);
  assert.doesNotMatch(d.prompt, /[@＠]/); // names no material: nothing to bind before the upload
  await page.loadModels();
  assert.deepEqual(Array.from(page.data.availableModels, (m) => m.id), ["edit"]); // the editors alone
  // Its words stay: no 清空, no 优化提示词.
  page.clearPrompt();
  await page.optimizePrompt();
  assert.equal(page.data.prompt, d.prompt);
  const wxml = fs.readFileSync("pages/create/index.wxml", "utf8") + fs.readFileSync("pages/create/parts/feature.wxml", "utf8");
  assert.match(wxml, /hasPrompt&&!busy&&!featureFixed/);
  assert.match(wxml, /promptOptimize&&feature!=='remake'&&!featureFixed/);
  assert.match(wxml, /wx:if="\{\{!feature\}\}" class="mode-tabs/); // a preset shows no other way
});

test("the server's Agent hands out the same prompt", () => {
  const go = fs.readFileSync("../server/internal/core/agent_whitemodel.go", "utf8");
  const body = /const WhiteModelPrompt = ([\s\S]*?)\n\n/.exec(go)[1];
  const text = Array.from(body.matchAll(/"((?:[^"\\]|\\.)*)"/g), (m) => JSON.parse('"' + m[1] + '"')).join("");
  assert.equal(open().page.data.prompt, text);
});

test("上传视频 picks the video at once; the edit goes out with the video first", async () => {
  const { h, page } = open();
  await page.loadModels();
  const picked = [], WORDS = page.data.prompt;
  h.api.chooseReferenceFile = async (kind) => { picked.push(kind); return { path: "tmp.mp4", size: 1024, duration: 9.2, name: "v.mp4" }; };
  h.api.upload = async () => video;
  page.showAssets();
  await new Promise((resolve) => setTimeout(resolve, 0));
  await page.loadModels();
  assert.deepEqual(picked, ["video"]);
  assert.equal(page.data.assetsOpen, false);
  assert.deepEqual(Array.from(page.data.assets, (a) => a.id), ["v"]);
  assert.deepEqual([page.data.model, page.data.resolution, page.data.duration], ["edit", "720p", 10]);
  const { creationInput } = h.service("../pages/create/input");
  const input = creationInput(page.data, page.data.availableModels[0]);
  assert.deepEqual([input.mode, input.feature, Array.from(input.assets).join(), input.duration, input.prompt === page.data.prompt], ["video_edit", "video_edit", "v", 10, true]);
  // With the video in, the entry is gone (× on the video replaces or removes it).
  assert.match(fs.readFileSync("pages/create/index.wxml", "utf8"), /\(allowImage\|\|allowVideo\|\|allowAudio\)&&!\(featureFixed&&assets\.length\)/);
  page.removeAsset("v");
  assert.deepEqual([page.data.assets.length, page.data.prompt === WORDS], [0, true]); // the prompt stays
});

test("without a video it does not start; other presets and the plain editor are as before", async () => {
  const { h, page } = open();
  await page.loadModels();
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  h.api.submitInput = async () => assert.fail("nothing to send");
  await page.generate();
  assert.match(errors[0], /MP4 原视频/);
  for (const feature of ["ad", "idphoto", ""]) {
    const other = harness().page("create");
    other.onLoad(feature ? { feature } : {});
    assert.deepEqual([other.data.manualEdit, other.data.featureFixed], [false, false], feature);
    other.setData({ modelsLoading: false, maxReferences: 3 });
    other.showAssets();
    assert.equal(other.data.assetsOpen, true, feature); // the sheet, as before
  }
  assert.match(h.service("../services/client-capabilities").clientCapabilityHeaders["X-Doubo-Capabilities"], /(^|,)white-model-v1(,|$)/);
});
