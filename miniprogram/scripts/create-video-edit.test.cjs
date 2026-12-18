const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

test("creation only offers enabled editors and sends the original first at its real length", async () => {
  const h = harness(),
    page = h.page("create");
  const model = {
    id: "edit",
    name: "编辑",
    kind: "video",
    modes: ["video_edit"],
    settings: { remakeVideoEditEnabled: true },
    durations: [5, 10, 45],
    resolutions: ["480p", "720p"],
    ratios: [],
    referenceTypes: ["video", "image", "audio"],
  };
  const models = [
    model,
    { ...model, id: "other" },
    { ...model, id: "plain", modes: ["omni_ref"], settings: {} },
  ];
  h.api.request = async (path) =>
    path === "/config" ? { models } : { seconds: 10, models: { edit: 1 }, resolutions: { edit: ["720p"] } };
  page.setData({
    manualEdit: true,
    kind: "video",
    prompt: "换成@图片1",
    assets: [
      { id: "i", data: { type: "image/jpeg" }, isImage: true },
      { id: "v", data: { type: "video/mp4", duration: 9.2 }, isVideo: true },
    ],
  });
  await page.loadModels();
  assert.equal(page.data.modelError, "");
  assert.deepEqual(
    Array.from(page.data.availableModels, (m) => m.id),
    ["edit"],
  );
  assert.equal(page.data.allowAudio, false);
  const { creationInput, pricingInput } = h.service("../pages/create/input");
  const input = creationInput(page.data, page.data.availableModels[0]);
  assert.deepEqual(Array.from(input.assets), ["v", "i"]);
  assert.equal(input.mode, "video_edit");
  assert.equal(input.feature, "video_edit");
  assert.equal(input.duration, 10);
  assert.equal(input.ratio, "");
  assert.equal(input.resolution, "720p");
  assert.equal(pricingInput(page.data).mode, input.mode);
  assert.throws(() => creationInput({ ...page.data, assets: [] }, model), /原视频/);
  page.mode({ currentTarget: { dataset: { kind: "video" } } });
  assert.equal(page.data.manualEdit, false);
});
