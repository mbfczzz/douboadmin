const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// What a picture or video generation will make, as its confirm dialog says it.
const rows = (d) => Array.from(d.rows, (r) => r.label + " " + r.value);
const asset = (id, type, duration) => ({ id, data: { type, size: 1, ...(duration ? { duration } : {}) } });

test("the model, length, resolution, ratio and quality sent, and each kind of reference numbered on its own", () => {
  const { generationDetails } = harness().service("generation-confirm");
  const models = [{ id: "sd20", name: "Seedance 2.0 官方", key: "arkvideo:sd20", kind: "video", referenceRules: { omni_ref: { video: { maxCount: 3, maxSizeMB: 50, maxSeconds: 15 } } } }];
  const assets = [asset("i1", "image/jpeg"), asset("v1", "video/mp4", 4.04), asset("i2", "image/png"), asset("a1", "audio/mpeg"), asset("v2", "video/mp4")];
  const d = generationDetails({ kind: "video", model: "sd20", duration: 10, resolution: "1080p", ratio: "9:16", assets: ["i2", "v1", "v2", "a1"] }, models, assets);
  assert.deepEqual(rows(d), ["模型 Seedance 2.0 官方", "时长 10 秒", "分辨率 1080p", "比例 9:16", "参考图片 图片2", "参考视频 视频1（4.1 秒）\n视频2", "参考音频 音频1"]);
  assert.deepEqual([...d.notes], ["Seedance 2.0 官方 参考视频合计最长 15 秒，视频2 的时长未读到，超过会被拒绝"]);
  const picture = generationDetails({ kind: "image", model: "x", resolution: "2k", ratio: "adaptive", quality: "high", assets: [] }, [], []);
  assert.deepEqual(rows(picture), ["模型 模型信息暂缺", "分辨率 2K", "比例 自适应", "质量 高"], "never the model's id");
  // Settings the model hides from the editor (still sent as its default) are not shown either.
  const hidden = [{ id: "x", name: "Seedream", kind: "image", settings: { hideResolution: true, hideQuality: true } }];
  assert.deepEqual(rows(generationDetails({ kind: "image", model: "x", resolution: "2k", ratio: "1:1", quality: "high", assets: [] }, hidden, [])), ["模型 Seedream", "比例 1:1"]);
});

test("without the page's references their count; a job carrying no references at all", () => {
  const { generationDetails } = harness().service("generation-confirm");
  assert.deepEqual(rows(generationDetails({ kind: "video", model: "m", duration: 5, ratio: "16:9", assets: ["a", "b"] }, [])), ["模型 模型信息暂缺", "时长 5 秒", "比例 16:9", "参考素材 2 个"]);
  assert.deepEqual(rows(generationDetails({ kind: "video", model: "m", duration: 0 }, [])), ["模型 模型信息暂缺", "时长 由模型决定", "比例 自适应"], "a retried job without assets");
});

test("the model is named from the config last read", async () => {
  const h = harness();
  await h.api.signIn();
  h.wx.request = (o) => o.success({ statusCode: 200, data: { models: [{ id: "sd25", name: "Seedance 2.5 官方", kind: "video" }] } });
  await h.service("../utils/config-cache").loadConfig();
  const { knownModels } = h.service("model-names");
  const { generationDetails } = h.service("generation-confirm");
  assert.equal(generationDetails({ kind: "video", model: "sd25", duration: 5, ratio: "9:16", assets: [] }, knownModels()).rows[0].value, "Seedance 2.5 官方");
});
