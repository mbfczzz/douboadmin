const test = require("node:test");
const assert = require("node:assert/strict");
const { prepare, tick, chooseSpec } = require("./remake-fixture.cjs");

async function setup(agent = false, options = { seconds: 10, models: { video: 2 } }) {
  const f = await prepare({ agent });
  const { task, models, h } = f;
  require("./remake-fixture.cjs").splitModels(models);
  h.service("../utils/config-cache").loadConfig = async () => ({ models, remakeVideoEdit: true });
  h.service("hot-import").editOptions = async id => {
    assert.equal(id, "task");
    return options;
  };
  const requests = [];
  const normal = h.service("hot-import").remakeBrief;
  h.service("hot-import").remakeBrief = async (...args) => {
    if (!args[6]) return normal(...args);
    requests.push(args);
    return { edit: true, prompt: "编辑视频1。将杯子换成@图片1中的商品，人物换成@图片2中的人物。" };
  };
  task.data.job.input.duration = 9;
  task.data.swaps = [
    { name: "杯子", kind: "product", pick: "cup" },
    { name: "女生", kind: "person", pick: "face" },
  ];
  task.data.assets = ["face", "cup"].map(id => ({ id, isImage: true, data: { type: "image/jpeg", size: 20 } }));
  await task.loadRemakeModels();
  const spec = key => task.data.remakeSpecs.find(s => s.key === key);
  const select = (key, index) => chooseSpec(task, key, index);
  assert.deepEqual(Array.from(spec("method").values), ["video_edit", "omni_ref"]);
  return { ...f, requests, spec, select };
}

// 参考复刻 is the default, so an edit is chosen by hand.
async function editing(...args) {
  const f = await setup(...args);
  await f.select("method", 0);
  return f;
}

for (const agent of [false, true]) {
  test((agent ? "Agent" : "standalone") + " keeps a switch from editing to reference on return", async () => {
    const { task, videos, requests, open, spec, select } = await editing(agent);
    assert.equal(spec("method").value, "video_edit");
    assert.equal(requests.length, 1);
    await select("method", 1);
    await open();
    assert.equal(spec("method").value, "omni_ref");
    await task.generateRemake();
    assert.equal(requests.length, 1);
    assert.equal(videos.length, 1);
    assert.equal(videos[0].mode, "omni_ref");
    assert.equal(videos[0].feature, "remake");
    assert.deepEqual(Array.from(videos[0].assets), ["clip", "cup", "face"]);
  });

  test((agent ? "Agent" : "standalone") + " edits the full original with selected image order and measured duration", async () => {
    const { task, videos, requests, spec, open, h } = await editing(agent);
    h.service("reference-clip").referenceClip = () => { throw Error("must not mute"); };
    assert.equal(spec("method").text, "视频编辑");
    assert.equal(spec("duration").value, 10);
    assert.equal(spec("duration").values.length, 1);
    assert.equal(spec("ratio").text, "原片比例");
    assert.deepEqual(Array.from(requests[0][5]), ["cup", "face"]);
    assert.match(task.data.remakePrompt, /^编辑视频1/);
    const manual = "仅第 3 到 6 秒用@图片1替换杯子，人物参考@图片2，保留原声";
    task.editRemakePrompt({ detail: { value: manual } });
    await open();
    await task.generateRemake();
    assert.equal(videos.length, 1);
    const input = videos[0];
    assert.equal(input.prompt, manual);
    assert.equal(input.sessionId, agent ? "a" : undefined);
    assert.equal(input.duration, 10);
    assert.equal(input.ratio, "");
    assert.equal(input.mode, "video_edit");
    assert.equal(input.sourceId, "task");
    assert.deepEqual(Array.from(input.assets), ["orig", "cup", "face"]);
  });
}

test("switching back restores normal reference mode, duration and muted input", async () => {
  const { spec, select, videos, task } = await setup();
  await select("method", 1);
  assert.equal(spec("method").text, "参考复刻");
  assert.match(task.data.remakePrompt, /^参考@视频1/);
  await select("duration", 0);
  await task.generateRemake();
  assert.equal(videos[0].duration, 5);
  assert.equal(videos[0].mode, "omni_ref");
  assert.equal(videos[0].sourceId, undefined);
  assert.deepEqual(Array.from(videos[0].assets), ["clip", "cup", "face"]);
  await select("method", 0);
  assert.equal(spec("duration").text, "10秒");
  await select("method", 1);
  assert.equal(spec("duration").text, "5秒");
});

test("an edit without replacements takes a timed instruction", async () => {
  const { task, videos, spec } = await editing();
  task.data.swaps = [];
  task.data.assets = [];
  await task.refreshRemake();
  assert.equal(spec("method").text, "视频编辑");
  task.editRemakePrompt({ detail: { value: "第3秒到第6秒把天空改成蓝色" } });
  await task.generateRemake();
  assert.equal(videos[0].mode, "video_edit");
  assert.deepEqual(Array.from(videos[0].assets), ["orig"]);
});

test("no editing on unsupported cards, disallowed picture counts or unpriced lengths", async () => {
  for (const options of [{ seconds: 10, models: {} }, { seconds: 10, models: { video: 1 } }, { seconds: 9, models: { video: 2 } }]) {
    const { task, spec, videos, select } = await setup(false, options);
    assert.equal(spec("method").text, "参考复刻");
    await select("method", 0);
    assert.equal(spec("method").text, "视频编辑");
    assert.ok(task.data.draftError);
    await task.generateRemake();
    assert.equal(videos.length, 0);
    await select("method", 1);
    await task.generateRemake();
    assert.equal(videos[0].mode, "omni_ref");
  }
});

test("losing capability on revalidation never submits a different generation", async () => {
  const { task, h, models, videos } = await editing();
  h.service("../utils/config-cache").loadConfig = async () => ({ models });
  await task.generateRemake();
  assert.equal(videos.length, 0);
  assert.ok(task.data.draftError);
});

test("the confirmed edit matches the priced request, with no chat or fallback post", async () => {
  const { h, task, models, dialogs, spec } = await editing(false, {
    seconds: 10, models: { video: 2 }, resolutions: { video: ["720p"] },
  });
  models[0].resolutions = ["1080p", "720p"];
  await task.refreshRemake();
  assert.deepEqual(Array.from(spec("resolution").values), ["720p"]);
  const calls = [];
  h.api.submitInput = h.service("jobs").submitInput;
  h.service("request").request = async (url, method, input) => {
    calls.push({ url, method, input });
    if (url === "/jobs/quote") return { units: 3600, sufficient: true, availableUnits: 6000, billingEnabled: true, perSecond: true };
    throw Error("编辑线路已关闭");
  };
  const pending = task.generateRemake();
  await tick();
  assert.equal(dialogs.length, 1);
  assert.equal(dialogs[0].options.amount, "36");
  assert.match(dialogs[0].options.notes.join(""), /视频编辑/);
  dialogs[0].resolve(true);
  await pending;
  assert.deepEqual(calls.map(c => c.url), ["/jobs/quote", "/jobs"]);
  assert.equal(calls[0].input.mode, "video_edit");
  assert.equal(calls[0].input.resolution, "720p");
  assert.deepEqual(JSON.parse(JSON.stringify(calls[1].input)),
    JSON.parse(JSON.stringify({ ...calls[0].input, expectedCostUnits: 3600 })));
  assert.equal(task.data.busy, false);
});

test("returning to a manual edit cannot silently downgrade and overwrite it", async () => {
  const { task, h, models, open, videos } = await editing();
  const text = "仅第3秒替换@图片1，保留@图片2";
  task.editRemakePrompt({ detail: { value: text } });
  h.service("../utils/config-cache").loadConfig = async () => ({ models });
  await open();
  await task.generateRemake();
  assert.equal(videos.length, 0);
  assert.equal(task.data.remakePrompt, text);
  assert.ok(task.data.draftError);
});

test("edit capability cannot widen a newly restricted local resolution list", async () => {
  const { models, task, videos } = await editing(false, {
    seconds: 10, models: { video: 2 }, resolutions: { video: ["720p"] },
  });
  models[0].resolutions = ["1080p"];
  await task.generateRemake();
  assert.equal(videos.length, 0);
});

test("a failed edit brief leaves the reference selector accessible", async () => {
  const { h, task, spec, select } = await editing();
  const read = h.service("hot-import").remakeBrief;
  h.service("hot-import").remakeBrief = async (...args) => {
    if (args[6]) throw Error("编辑提示词超过模型字数限制");
    return read(...args);
  };
  await task.refreshRemake(true);
  assert.ok(task.data.draftError);
  assert.ok(spec("method"));
  await select("method", 1);
  assert.equal(task.data.draftError, "");
  assert.match(task.data.remakePrompt, /^参考/);
});

test("changing the selected method after a stale confirmation cannot affect a different original", async () => {
  const { task, select, dialogs } = await editing();
  task.editRemakePrompt({ detail: { value: "只改最后一秒" } });
  const pending = select("method", 1);
  await tick();
  task.setData({ job: { ...task.data.job, resultAssetId: "new-source" } });
  dialogs[0].resolve(true);
  await pending;
  assert.equal(task.data.remakePrompt, "只改最后一秒");
  assert.equal(task.prefs?.method, "video_edit");
});

test("a manual edit with full-width references reaches Managed in numbered form", async () => {
  const { task, videos } = await editing();
  task.editRemakePrompt({ detail: { value: "编辑＠视频１，＠图２替换人物，@图片 1替换杯子" } });
  await task.generateRemake();
  assert.equal(videos[0].prompt, "编辑@视频1，@图片2替换人物，@图片1替换杯子");
});

test("two interrupted edits in different tasks keep separate retry keys", async () => {
  const { h, dialogs } = await setup();
  const keys = [];
  h.service("request").request = async (url, method, input, key) => {
    if (url === "/jobs/quote") return { units: 600, sufficient: true, availableUnits: 6000, billingEnabled: true };
    keys.push(key);
    throw Error("网络中断");
  };
  for (const id of ["one", "two", "one", "two"]) {
    const input = { kind: "video", feature: "remake", mode: "video_edit", sourceId: id, prompt: "换成蓝天", assets: [id] };
    const pending = h.service("jobs").submitInput(input, "remake");
    await tick();
    dialogs.at(-1).resolve(true);
    await assert.rejects(pending, /网络中断/);
  }
  assert.equal(dialogs.length, 4);
  assert.notEqual(keys[0], keys[1]);
  assert.equal(keys[0], keys[2]);
  assert.equal(keys[1], keys[3]);
});

test("adding too many replacements to an active edit requires an explicit switch", async () => {
  const { task, videos, select, spec } = await editing();
  task.data.swaps.push({ name: "背景", kind: "other", pick: "sky" });
  task.data.assets.push({ id: "sky", isImage: true, data: { type: "image/jpeg", size: 20 } });
  await task.refreshRemake();
  await task.generateRemake();
  assert.equal(videos.length, 0);
  assert.ok(task.data.draftError);
  assert.equal(spec("method").text, "视频编辑");
  await select("method", 1);
  await task.generateRemake();
  assert.equal(videos[0].mode, "omni_ref");
});

test("a temporary capability outage can be retried without losing the hand-edited prompt", async () => {
  const { task, h, videos } = await editing();
  const text = "最后一秒将杯子换成@图片1";
  task.editRemakePrompt({ detail: { value: text } });
  task.editorReadAt = 1;
  const fetch = h.service("hot-import").editOptions;
  h.service("hot-import").editOptions = async () => { throw Error("网络错误"); };
  await task.loadRemakeModels();
  assert.ok(task.data.draftError);
  h.service("hot-import").editOptions = fetch;
  await task.retryRemakeDraft();
  assert.equal(task.data.draftError, "");
  await task.generateRemake();
  assert.equal(videos[0].prompt, text);
  assert.equal(videos[0].mode, "video_edit");
});

test("dedicated edit card takes the source without appearing in normal creation", async () => {
  const { task, models, h, select, open, videos } = await setup(false, { seconds: 10, models: { dedicated: 2 } });
  const card = { ...models[0], id: "dedicated", modes: ["video_edit"], ratios: ["adaptive"] };
  models.push(card);
  const { modelChoices } = h.service("creation/models");
  assert.equal(modelChoices(models, "video").some(m => m.id === card.id), false);
  assert.equal(modelChoices(models, "video", "remake").some(m => m.id === card.id), false);
  await task.loadRemakeModels();
  await select("method", 0);
  assert.equal(task.data.remakeModel, card.id);
  await open();
  await task.generateRemake();
  assert.equal(videos[0].model, card.id);
  assert.equal(videos[0].mode, "video_edit");
  assert.deepEqual(Array.from(videos[0].assets), ["orig", "cup", "face"]);
  assert.deepEqual(card.modes, ["video_edit"]);
});
