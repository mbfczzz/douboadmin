const test = require("node:test");
const assert = require("node:assert/strict");
const { prepare, chooseSpec, tick } = require("./remake-fixture.cjs");

test("a pending preview doesn't lock switching; repeated input joins one read", async () => {
  const { task, h, videos } = await prepare();
  const first = task.data.remakePrompt;
  let resolve,
    reads = 0;
  h.service("hot-import").remakeBrief = () => {
    reads++;
    return new Promise((done) => {
      resolve = done;
    });
  };
  const slow = chooseSpec(task, "duration", 0);
  await tick();
  assert.equal(task.data.draftLoading, true);
  await chooseSpec(task, "duration", 1);
  assert.equal(task.data.draftLoading, false);
  assert.equal(task.data.remakePrompt, first);
  const again = chooseSpec(task, "duration", 0);
  await tick();
  assert.equal(reads, 1);
  await task.generateRemake();
  assert.equal(videos.length, 0);
  resolve({ prompt: "5 秒新稿" });
  await Promise.all([slow, again]);
  assert.equal(task.data.remakePrompt, "5 秒新稿");
});

test("same prompt inputs share a preview across models; submit checks again", async () => {
  const { task, models, requests, videos } = await prepare();
  models.push({ ...models[0], id: "other", name: "其他" });
  await task.loadRemakeModels();
  await task.chooseRemakeModel({ detail: { id: "other" } });
  assert.equal(task.data.remakeModel, "other");
  assert.equal(requests.length, 1);
  await task.generateRemake();
  assert.equal(requests.length, 2);
  assert.equal(videos[0].model, "other");
});

test("switch to reference immediately while editor capabilities are still pending", async () => {
  const { task, h, models } = await prepare();
  let finish;
  require("./remake-fixture.cjs").splitModels(models);
  h.service("../utils/config-cache").loadConfig = async () => ({ models, remakeVideoEdit: true });
  h.service("hot-import").editOptions = () =>
    new Promise((resolve) => {
      finish = resolve;
    });
  await task.loadRemakeModels();
  const opening = chooseSpec(task, "method", 0);
  await tick();
  assert.equal(task.data.draftLoading, true);
  await chooseSpec(task, "method", 1);
  assert.equal(task.data.draftLoading, false);
  finish({ seconds: 10, models: { video: 2 } });
  await opening;
  assert.equal(task.data.remakeSpecs[0].value, "omni_ref");
  assert.equal(task.draftPlan.edit, false);
});

test("switching back to editing reuses the draft and the selected subtitle setting", async () => {
  const { task, h, models, videos } = await prepare();
  let reads = 0;
  require("./remake-fixture.cjs").splitModels(models);
  h.service("../utils/config-cache").loadConfig = async () => ({ models, remakeVideoEdit: true });
  h.service("hot-import").editOptions = async () => ({ seconds: 10, models: { video: 2 } });
  h.service("hot-import").remakeBrief = async (...args) => {
    reads++;
    return { prompt: args[6] ? "编辑视频1。" : "参考@视频1。", edit: args[6] };
  };
  await task.loadRemakeModels();
  await chooseSpec(task, "method", 0);
  task.toggleCaptions({ detail: { value: true } });
  const before = task.data.remakePrompt;
  await chooseSpec(task, "method", 1);
  await chooseSpec(task, "method", 0);
  assert.equal(task.data.remakePrompt, before);
  assert.equal(reads, 1);
  await task.generateRemake();
  assert.equal(reads, 2);
  assert.equal(videos[0].mode, "video_edit");
  assert.equal(videos[0].prompt, before);
});

test("a failed request isn't cached, and a new breakdown invalidates old previews", async () => {
  const { task, h } = await prepare();
  let reads = 0;
  h.service("hot-import").remakeBrief = async () => {
    if (++reads === 1) throw new Error("网络超时");
    return { prompt: "新稿" + reads };
  };
  await chooseSpec(task, "duration", 0);
  assert.match(task.data.draftError, /网络超时/);
  await task.retryRemakeDraft();
  assert.equal(task.data.remakePrompt, "新稿2");
  await task.refreshRemake(true);
  assert.equal(task.data.remakePrompt, "新稿3");
  await chooseSpec(task, "duration", 1);
  assert.equal(task.data.remakePrompt, "新稿4");
});

async function slowEditors() {
  const f = await prepare();
  const { task, h, models } = f;
  let release,
    reads = 0;
  const response = new Promise((done) => {
    release = done;
  });
  require("./remake-fixture.cjs").splitModels(models);
  h.service("../utils/config-cache").loadConfig = async () => ({ models, remakeVideoEdit: true });
  h.service("hot-import").editOptions = () => {
    reads++;
    return response;
  };
  h.service("hot-import").remakeBrief = async (...args) => ({
    prompt: args[6] ? "编辑视频1" : "参考视频1",
    edit: args[6],
  });
  await task.loadRemakeModels();
  const opening = chooseSpec(task, "method", 0);
  await tick();
  return {
    ...f,
    reads: () => reads,
    finish: async () => {
      release({ seconds: 10, models: { video: 2 } });
      await opening;
    },
  };
}

test("the method sheet remains actionable when the editor finishes loading", async () => {
  const { task, finish, videos } = await slowEditors();
  task.openRemakeSpec({ currentTarget: { dataset: { key: "method" } } });
  await finish();
  await task.changeRemakeSpec({ detail: { id: "omni_ref" } });
  assert.equal(task.data.remakeSpecs[0].value, "omni_ref");
  await task.generateRemake();
  assert.equal(videos[0].mode, "omni_ref");
});

test("a late capability result can be reused without changing the chosen method", async () => {
  const { task, finish, reads } = await slowEditors();
  await chooseSpec(task, "method", 1);
  await finish();
  assert.equal(task.data.remakeSpecs[0].value, "omni_ref");
  await chooseSpec(task, "method", 0);
  assert.equal(reads(), 1);
  assert.equal(task.data.remakeSpecs[0].value, "video_edit");
});

test("a new original must not inherit the first original's editing capabilities", async () => {
  const { task, finish, reads } = await slowEditors();
  await finish();
  task.setData({ job: { ...task.data.job, resultAssetId: "changed" } });
  await task.refreshRemake();
  assert.equal(reads(), 2);
});

test("previews expire after one minute, stay on their page and evict the oldest of five", async () => {
  const { harness } = require("./harness.cjs");
  let now = 1000,
    reads = 0;
  const h = harness({ Date: { now: () => now } });
  const { preview } = h.service("../pages/task-detail/remake-preview");
  const page = {};
  const load = async (binding, target = page, limit = 1000) => {
    const entry = preview(target, { binding, limit, brief: async () => ({ prompt: String(++reads) }) });
    return (entry.value || (await entry.pending)).prompt;
  };
  assert.equal(await load("A"), "1");
  now += 59999;
  assert.equal(await load("A"), "1");
  now++;
  assert.equal(await load("A"), "2");
  assert.equal(await load("A", {}), "3");
  assert.equal(await load("A", page, 500), "4");
  for (const key of ["B", "C", "D"]) await load(key);
  assert.equal(await load("A"), "8");
});
