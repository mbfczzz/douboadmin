const test = require("node:test");
const assert = require("node:assert/strict");
const { prepare, chooseSpec } = require("./remake-fixture.cjs");

// 原片复刻 in 一键复刻: a third 复刻方式 beside 视频编辑 and 参考复刻, with the
// 原片复刻 models alone (视频编辑 no longer lists them). It needs a picture to
// put in. A server from before it offers the two ways it always did.
const WAYS = ["object_swap", "motion_transfer"];
async function setup(recast = true) {
  const f = await prepare();
  const { h, models, task } = f;
  const make = (id, extra) => ({ ...models[0], id, name: id, settings: { remakeVideoEditEnabled: true, remakeReferenceEnabled: true }, ...extra });
  models.push(make("editor"), make("recast", recast ? { recastModes: WAYS } : {}), make("lite", recast ? { recastModes: WAYS } : {}));
  const options = { seconds: 10, models: { editor: 2, recast: 9, lite: 9 }, ...(recast ? { recastModes: { recast: WAYS, lite: WAYS } } : {}) };
  const notes = [];
  h.storage.set("model-pick:remake", "video");
  h.service("../utils/config-cache").loadConfig = async () => ({ models, remakeVideoEdit: true });
  h.service("hot-import").editOptions = async () => options;
  h.service("hot-import").remakeBrief = async (...args) => ({ prompt: args[6] ? "编辑@视频1，把女主换成@图片1" : "参考@视频1", edit: args[6] });
  h.api.submitInput = async (input, _c, _q, details) => { f.videos.push(input); notes.push(details.notes); return { id: "video" }; };
  await task.loadRemakeModels();
  const ids = () => Array.from(task.data.remakeModels, (m) => m.id);
  const method = (index) => chooseSpec(task, "method", index);
  const pictures = async (...sizes) => {
    task.data.assets = sizes.map((size, i) => ({ id: "pic" + i, isImage: true, data: { type: "image/jpeg", size } }));
    await task.refreshRemake();
  };
  return { ...f, ids, method, pictures, options, notes };
}

test("原片复刻 is a way of its own, with its models alone and a picture to put in", async () => {
  const { task, h, videos, ids, method, pictures, notes } = await setup();
  const spec = () => task.data.remakeSpecs[0];
  assert.equal(spec().value, "omni_ref", "参考复刻 still comes first");
  assert.deepEqual([...spec().labels], ["视频编辑", "参考复刻", "原片复刻"]);
  task.openRemakeSpec({ currentTarget: { dataset: { key: "method" } } });
  const shown = task.data.specMenu.items.find((o) => o.id === "recast");
  assert.match(shown.description, /要带参考图/);
  await method(0);
  assert.deepEqual(ids(), ["editor"], "视频编辑 lists no 原片复刻 model");
  await method(2);
  assert.equal(spec().value, "recast");
  assert.equal(spec().text, "原片复刻");
  assert.deepEqual(ids(), [], "nothing to replace with yet");
  assert.match(task.data.draftError, /原片复刻要带至少一张参考图/);
  await pictures(1024);
  assert.deepEqual(ids(), ["recast", "lite"]);
  assert.equal(task.data.draftError, "");
  assert.equal(task.data.remakeModel, "recast");
  await task.chooseRemakeModel({ detail: { id: "lite" } });
  assert.equal(h.storage.get("model-pick:remake-recast"), "lite", "remembered apart from the editor of 视频编辑");
  await task.generateRemake();
  assert.deepEqual({ model: videos[0].model, mode: videos[0].mode, ratio: videos[0].ratio, way: videos[0].recastMode, assets: [...videos[0].assets] },
    { model: "lite", mode: "video_edit", ratio: "", way: undefined, assets: ["orig", "pic0"] }, "the server reads the way from the words");
  assert.ok(notes[0].some((n) => /复刻模型生成较慢/.test(n)) && notes[0].some((n) => /按完整原片计费/.test(n)));
  // Back in 视频编辑 its own model is remembered, and nothing of 原片复刻 is said.
  await method(0);
  assert.equal(task.data.remakeModel, "editor");
  await task.generateRemake();
  assert.equal(videos[1].model, "editor");
  assert.ok(!notes[1].some((n) => /复刻模型/.test(n)));
});

test("a server from before 原片复刻 offers the two ways, its models among the editors", async () => {
  const { task, ids, method } = await setup(false);
  assert.deepEqual([...task.data.remakeSpecs[0].labels], ["视频编辑", "参考复刻"]);
  await method(0);
  assert.deepEqual(ids(), ["editor", "recast", "lite"]);
});

test("with 原片复刻 models alone, editing is 原片复刻", async () => {
  const { task, models, method, pictures, ids } = await setup();
  models.splice(models.findIndex((m) => m.id === "editor"), 1);
  await task.loadRemakeModels(true);
  assert.deepEqual([...task.data.remakeSpecs[0].labels], ["参考复刻", "原片复刻"]);
  await pictures(1024);
  await method(1);
  assert.equal(task.data.remakeSpecs[0].value, "recast");
  assert.deepEqual(ids(), ["recast", "lite"]);
});
