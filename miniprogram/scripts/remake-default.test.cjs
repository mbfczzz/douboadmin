const test = require("node:test");
const assert = require("node:assert/strict");
const { prepare, chooseSpec, splitModels } = require("./remake-fixture.cjs");

// Both ways are on; reference and editors say which has a model that fits.
async function setup({ reference = true, editors = { video: 2 }, failing = false, agent = false } = {}) {
  const f = await prepare({ agent });
  const { task, models, h } = f;
  splitModels(models);
  if (!reference) for (const m of models) m.settings = { ...m.settings, remakeReferenceEnabled: false };
  let reads = 0;
  h.service("../utils/config-cache").loadConfig = async () => ({ models, remakeVideoEdit: true });
  h.service("hot-import").editOptions = async () => {
    reads++;
    if (failing) throw Error("network");
    return { seconds: 10, models: editors };
  };
  h.service("hot-import").remakeBrief = async (...args) => ({ prompt: args[6] ? "编辑视频1" : "参考@视频1", edit: args[6] });
  await task.loadRemakeModels();
  return { ...f, reads: () => reads, method: () => task.data.remakeSpecs[0].value };
}

for (const agent of [false, true]) {
  test((agent ? "Agent" : "standalone") + " opens with reference, without asking what can be edited", async () => {
    const { task, videos, reads, method } = await setup({ agent });
    assert.equal(method(), "omni_ref");
    assert.deepEqual(Array.from(task.data.remakeSpecs[0].values), ["video_edit", "omni_ref"]);
    assert.equal(task.data.draftError, "");
    assert.equal(reads(), 0);
    await task.generateRemake();
    assert.equal(videos[0].mode, "omni_ref");
  });
}

test("editing chosen by hand stays on return", async () => {
  const { task, videos, method, open } = await setup();
  await chooseSpec(task, "method", 0);
  await open();
  assert.equal(method(), "video_edit");
  await task.generateRemake();
  assert.equal(videos[0].mode, "video_edit");
});

test("editing is the default only where no reference model fits", async () => {
  const { task, videos, reads, method } = await setup({ reference: false });
  assert.equal(method(), "video_edit");
  assert.equal(reads(), 1);
  assert.equal(task.data.draftError, "");
  await task.generateRemake();
  assert.equal(videos[0].mode, "video_edit");
});

test("with no model for either way nothing is submitted", async () => {
  const { task, videos, method } = await setup({ reference: false, editors: {} });
  assert.equal(method(), "omni_ref");
  assert.match(task.data.draftError, /暂无适合当前素材的参考复刻模型/);
  await task.generateRemake();
  assert.equal(videos.length, 0);
});

test("without a reference model a failed capability read can be retried", async () => {
  const { task, h, videos, method } = await setup({ reference: false, failing: true });
  assert.match(task.data.draftError, /重试/);
  h.service("hot-import").editOptions = async () => ({ seconds: 10, models: { video: 2 } });
  await task.retryRemakeDraft();
  assert.equal(method(), "video_edit");
  assert.equal(task.data.draftError, "");
  await task.generateRemake();
  assert.equal(videos[0].mode, "video_edit");
});
