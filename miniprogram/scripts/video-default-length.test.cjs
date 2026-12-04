const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// A 按次 video model (perRequest: every length priced the same, as the
// server's catalog says) starts at its longest length; one priced by length
// at its shortest. A length the user set is kept across models.
const video = (id, extra = {}) => ({ id, name: id, kind: "video", modes: ["t2v"], resolutions: ["720p"], ratios: ["9:16"], durations: [10, 5, 15], ...extra });
const models = [video("per-request", { perRequest: true }), video("per-second"), video("per-request-10", { perRequest: true, durations: [5, 10] })];
const pick = (id) => ({ currentTarget: { dataset: { id } } });

test("the shared rule: no length asked for is the longest for 按次, the shortest otherwise", () => {
  const { modelSettings } = harness().service("creation/models");
  const at = (model, duration) => modelSettings(model, { resolution: "", ratio: "9:16", duration }).duration;
  assert.deepEqual([at(models[0], 0), at(models[1], 0)], [15, 5]);
  assert.deepEqual([at(models[0], 10), at(models[1], 10), at(models[0], 12)], [10, 10, 10], "a length asked for (a plan, a remake) stays, or its closest");
});

test("创作 starts a 按次 model at its longest and follows each model until the user sets a length", async () => {
  const h = harness(), page = h.page("create");
  h.api.request = async () => ({ models });
  page.setData({ kind: "video" });
  await page.loadModels();
  assert.deepEqual([page.data.model, page.data.duration, page.data.durationIndex], ["per-request", 15, 2]);
  page.selectModel(pick("per-second"));
  assert.equal(page.data.duration, 5, "back to the shortest where length costs more");
  page.selectModel(pick("per-request-10"));
  assert.equal(page.data.duration, 10);
  await page.loadModels(); // a refresh on return keeps the default as it is
  assert.equal(page.data.duration, 10);
  // Set by the user: kept (or its closest) whatever the model.
  page.selectModel(pick("per-request"));
  page.duration({ detail: { value: 1 } });
  assert.deepEqual([page.data.duration, page.data.durationChosen], [10, true]);
  page.selectModel(pick("per-second"));
  assert.equal(page.data.duration, 10);
  await page.loadModels();
  assert.equal(page.data.duration, 10);
});

test("a draft's length (编辑, 去编辑页精调) is kept on a 按次 model", async () => {
  const h = harness(), page = h.page("create");
  h.api.request = async () => ({ models });
  h.storage.set("edit-draft", { kind: "video", model: "per-request", prompt: "海边", ratio: "9:16", resolution: "720p", duration: 5, assets: [] });
  page.onShow();
  await page.loadModels();
  assert.deepEqual([page.data.model, page.data.duration, page.data.durationChosen], ["per-request", 5, true]);
});
