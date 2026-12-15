const test = require("node:test");
const assert = require("node:assert/strict");
const { prepare, chooseSpec, tick } = require("./remake-fixture.cjs");

async function setup() {
  const f = await prepare();
  const { h, models, task } = f;
  const make = (id, extra) => ({ ...models[0], id, name: id, ...extra });
  models.push(make("editor"), make("editor2"), make("no-image", { referenceTypes: ["video"] }),
    make("wrong-length", { durations: [5] }), make("official", { key: "arkvideo:test" }));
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
  const method = edit => chooseSpec(task, "method", edit ? 1 : 0);
  const pictures = async (...sizes) => {
    task.data.assets = sizes.map((size, i) => ({ id: "pic"+i, isImage: true, data: { type: "image/jpeg", size } }));
    await task.refreshRemake();
  };
  return { ...f, ids, pick, method, pictures, options };
}

test("a reference-only selection can enter editing and each method remembers its own model", async () => {
  const { task, h, videos, ids, method, pick } = await setup();
  assert.equal(task.data.remakeModel, "video");
  const originals = ids();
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
  await pictures(20);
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
