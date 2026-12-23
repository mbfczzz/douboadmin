const test = require("node:test");
const assert = require("node:assert/strict");
const { prepare, chooseSpec, tick } = require("./remake-fixture.cjs");

async function setup(preferred = false) {
  const f = await prepare();
  const { h, models, task } = f;
  const make = (id, extra) => ({ ...models[0], id, name: id, settings: { remakeVideoEditEnabled: true, remakeReferenceEnabled: true }, ...extra });
  models.push(make("editor"), make("editor2"), make("no-image", { referenceTypes: ["video"] }),
    make("wrong-length", { durations: [5] }), make("official", { key: "arkvideo:test" }));
  if (preferred) {
    models.find(m => m.id === "editor2").settings.remakePreferred = true;
    models.find(m => m.id === "wrong-length").settings.remakePreferred = true;
    models.push({ ...models[0], id: "ref2", settings: { remakePreferred: true } },
      { ...models[0], id: "ref3", key: "arkvideo:third", settings: { remakePreferred: true } });
    h.storage.set("model-pick:remake-edit", "editor");
  }
  const options = {
    seconds: 10,
    models: { editor: 1, editor2: 2, "no-image": 2, "wrong-length": 2, official: 2 },
    imageSizeMB: { editor: 1, editor2: 5 },
  };
  h.storage.set("model-pick:remake", "video");
  h.service("../utils/config-cache").loadConfig = async () => ({ models, remakeVideoEdit: true });
  h.service("hot-import").editOptions = async () => options;
  h.service("hot-import").remakeBrief = async (...args) => ({ prompt: args[6] ? "编辑视频1" : "参考@视频1", edit: args[6] });
  await task.loadRemakeModels();
  const ids = () => Array.from(task.data.remakeModels, m => m.id);
  const pick = id => task.chooseRemakeModel({ detail: { id } });
  const method = edit => chooseSpec(task, "method", edit ? 0 : 1);
  const pictures = async (...sizes) => {
    task.data.assets = sizes.map((size, i) => ({ id: "pic"+i, isImage: true, data: { type: "image/jpeg", size } }));
    await task.refreshRemake();
  };
  return { ...f, ids, pick, method, pictures, options };
}

test("a reference-only selection can enter editing and each method remembers its own model", async () => {
  const { task, h, videos, ids, method, pick } = await setup();
  assert.equal(task.data.remakeModel, "video");
  await method(true);
  assert.equal(task.data.remakeModel, "editor");
  await method(false);
  assert.equal(task.data.remakeModel, "video");
  const originals = ids();
  assert.ok(!originals.includes("editor") && !originals.includes("editor2"));
  await method(true);
  assert.deepEqual(ids(), ["editor", "editor2", "no-image"]);
  assert.equal(task.data.remakeModel, "editor");
  await pick("video");
  assert.equal(task.data.remakeModel, "editor");
  await pick("editor2");
  await task.generateRemake();
  assert.equal(videos[0].model, "editor2");
  assert.equal(videos[0].mode, "video_edit");
  await method(false);
  assert.deepEqual(ids(), originals);
  assert.equal(task.data.remakeModel, "video");
  assert.equal(h.storage.get("model-pick:remake"), "video");
  await method(true);
  assert.equal(task.data.remakeModel, "editor2");
});

test("a replacement filters editors by type, count and file size without falling back to reference generation", async () => {
  const { task, videos, ids, method, pictures } = await setup();
  await method(false);
  await pictures(20);
  assert.equal(task.draftPlan.mode, "omni_ref");
  assert.ok(!ids().includes("no-image"));
  await method(true);
  assert.deepEqual(ids(), ["editor", "editor2"]);
  await pictures(2 * 1024 * 1024);
  assert.deepEqual(ids(), ["editor2"]);
  assert.equal(task.data.remakeModel, "editor2");
  await pictures(10, 10);
  assert.deepEqual(ids(), ["editor2"]);
  await pictures(10, 10, 10);
  assert.deepEqual(ids(), []);
  assert.equal(task.data.remakeModel, "");
  assert.ok(task.data.draftError);
  await task.generateRemake();
  assert.equal(videos.length, 0);
  await method(false);
  assert.ok(ids().includes("video"));
  assert.equal(task.draftPlan.mode, "omni_ref");
});

test("losing the configured editor keeps manual text and blocks stale selections", async () => {
  const { task, videos, ids, method, options, pick, dialogs } = await setup();
  await method(true);
  task.editRemakePrompt({ detail: { value: "保留台词" } });
  const pending = pick("editor2");
  await tick();
  options.models = {};
  await task.loadRemakeModels(true);
  dialogs[0].resolve(true);
  await pending;
  assert.deepEqual(ids(), []);
  assert.equal(task.data.remakePrompt, "保留台词");
  await task.generateRemake();
  assert.equal(videos.length, 0);
});

test("a revoked editor is cleared on quote rejection and retry only refreshes the list", async () => {
  const { h, task, ids, method, options } = await setup();
  await method(true);
  const { RequestError } = h.service("errors");
  let attempts = 0;
  h.api.submitInput = async () => {
    attempts++;
    throw new RequestError(400, "该模型未开放一键复刻视频编辑，请重新选择模型");
  };
  await task.generateRemake();
  assert.deepEqual(ids(), []);
  assert.ok(task.data.draftError);
  options.models = { editor2: 2 };
  await task.retryRemakeDraft();
  assert.deepEqual(ids(), ["editor2"]);
  assert.equal(task.data.remakeModel, "editor2");
  assert.equal(task.draftPlan.mode, "video_edit");
  assert.equal(attempts, 1);
});

test("each mode can use a separate list, including edit-only and disabled entries", async () => {
  const { task, models, ids, method, videos, options, h } = await setup();
  await method(false);
  const reference = models[0], editor = models.find(m => m.id === "editor");
  for (const m of models) m.settings = {
    remakeReferenceEnabled: m === reference,
    remakeVideoEditEnabled: m === editor,
  };
  options.models.video = 2; // A cached response must not override a local switch.
  h.storage.set("model-pick:remake", "editor");
  h.storage.set("model-pick:remake-edit", "video");
  await task.loadRemakeModels(true);
  assert.deepEqual(ids(), ["video"]);
  assert.equal(task.data.remakeModel, "video");
  await method(true);
  assert.deepEqual(ids(), ["editor"]);
  await task.generateRemake();
  assert.equal(videos[0].model, "editor");
  assert.equal(videos[0].mode, "video_edit");
  await method(false);
  await task.generateRemake();
  assert.equal(videos[1].model, "video");
  assert.equal(videos[1].mode, "omni_ref");
});

test("explicit reference stays selected when empty and skips editor queries", async () => {
  const { task, models, ids, method, videos, h, options } = await setup();
  await method(false);
  let reads = 0;
  h.service("hot-import").editOptions = async () => { reads++; return options; };
  for (const m of models) m.settings = { ...m.settings, remakeReferenceEnabled: false }; // 视频编辑 stays as configured
  await task.loadRemakeModels(true);
  assert.equal(reads, 0);
  assert.equal(task.data.remakeSpecs[0].value, "omni_ref");
  assert.deepEqual(ids(), []);
  await task.generateRemake();
  assert.equal(videos.length, 0);
  await method(true);
  assert.equal(reads, 1);
  assert.equal(task.data.remakeModel, "editor");
  assert.equal(task.draftPlan.mode, "video_edit");
});

test("the selected reference cannot silently change between reviewing and submitting", async () => {
  const { task, models, videos, ids, method } = await setup();
  await method(false);
  task.editRemakePrompt({ detail: { value: "保留手写内容" } });
  models[0].settings = { remakeReferenceEnabled: false };
  await task.generateRemake();
  assert.equal(videos.length, 0);
  assert.ok(task.data.draftError);
  await task.retryRemakeDraft();
  assert.ok(!ids().includes("video"));
  assert.equal(task.data.remakePrompt, "保留手写内容");
  assert.ok(task.data.draftError);
});

test("legacy remake drafts and upload limits respect the flags without hiding regular creation models", async () => {
  const { h, models } = await setup();
  const video = (id, seconds, reference, edit) => ({
    ...models[0], id, referenceRules: { omni_ref: { video: { maxSeconds: seconds } } },
    settings: { remakeReferenceEnabled: reference, remakeVideoEditEnabled: edit },
  });
  const catalog = [video("reference", 10, true, false), video("editor", 15, false, true), video("ordinary", 30, false, false)];
  const { modelChoices } = h.service("creation/models");
  const ids = feature => Array.from(modelChoices(catalog, "video", feature), m => m.id);
  assert.deepEqual(ids("remake"), ["reference"]);
  assert.deepEqual(ids(""), ["reference", "editor", "ordinary"]);
  const { longestReference } = h.service("reference-clip");
  h.service("../utils/config-cache").loadConfig = async () => ({ models: catalog, remakeVideoEdit: true });
  assert.equal(await longestReference(), 15);
  catalog[1].settings.remakeVideoEditEnabled = false;
  assert.equal(await longestReference(), 10);
});

test("a transient catalog failure in editing waits for retry or an explicit reference choice", async () => {
  const { task, h, models, videos } = await prepare();
  require("./remake-fixture.cjs").splitModels(models);
  h.service("../utils/config-cache").loadConfig = async () => ({ models, remakeVideoEdit: true });
  h.service("hot-import").editOptions = async () => { throw Error("network"); };
  await task.loadRemakeModels();
  await chooseSpec(task, "method", 0);
  assert.equal(task.data.remakeSpecs[0].value, "video_edit");
  assert.match(task.data.draftError, /重试/);
  await task.generateRemake();
  assert.equal(videos.length, 0);
  await chooseSpec(task, "method", 1);
  await task.generateRemake();
  assert.equal(videos[0].mode, "omni_ref");
});

test("confirmation checks a refreshed catalog for a reference moved to editing", async () => {
  const { task, models, h, videos, method, ids } = await setup();
  await method(false);
  assert.equal(task.data.remakeModel, "video");
  h.service("../utils/config-cache").loadConfig = async force => ({
    models: force ? models.map(m => m.id === "video" ? { ...m, settings: { remakeVideoEditEnabled:true } } : m) : models,
    remakeVideoEdit: true,
  });
  await task.generateRemake();
  assert.equal(videos.length, 0);
  assert.ok(!ids().includes("video"));
  assert.ok(task.data.draftError);
});

test("compatible recommendations precede remembered choices in each mode", async () => {
  const { task, ids, pick, method, videos } = await setup(true);
  await method(true);
  assert.equal(task.data.remakeModel, "editor2");
  assert.equal(ids()[0], "editor2");
  assert.ok(!ids().includes("wrong-length"));
  await method(false);
  assert.equal(task.data.remakeModel, "ref2");
  assert.deepEqual(ids().slice(0, 2), ["ref2", "ref3"]);
  assert.doesNotMatch(task.data.remakeModels[0].description, /推荐/);
  await pick("video");
  await task.generateRemake();
  assert.equal(videos[0].model, "video");
});

test("priority cannot select an editor or reference with no matching mode resolution", async () => {
  const { task, models, ids, method, options } = await setup(true);
  await method(true);
  models.find(m => m.id === "editor2").resolutionByMode = { omni_ref: [] };
  models.find(m => m.id === "ref2").resolutionByMode = { omni_ref: ["1080p"] };
  options.resolutions = { editor: ["720P"] };
  await task.refreshRemake();
  assert.ok(!ids().includes("editor2"));
  assert.equal(task.data.remakeModel, "editor");
  assert.equal(task.draftPlan.settings.resolution, "720p");
  await method(false);
  assert.ok(!ids().includes("ref2"));
  assert.equal(task.data.remakeModel, "ref3");
  assert.equal(task.data.draftError, "");
});
