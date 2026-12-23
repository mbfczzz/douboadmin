const test = require("node:test");
const assert = require("node:assert/strict");
const { prepare, tick, chooseSpec } = require("./remake-fixture.cjs");

test("two reference remakes with the same clip still have independent retry keys", async () => {
  const { h, task, dialogs } = await prepare();
  const keys = [];
  h.api.submitInput = h.service("jobs").submitInput;
  const request = h.service("request").request;
  h.service("request").request = async (url, method, input, key) => {
    if (url === "/remake/prompt") return request(url, method, input, key);
    if (url === "/jobs/quote") return { units: 600, sufficient: true, availableUnits: 6000, billingEnabled: true };
    assert.equal(url, "/jobs");
    keys.push(key);
    throw Error("连接中断");
  };
  for (const id of ["a", "b", "a", "b"]) {
    task.data.job = { ...task.data.job, id };
    await task.refreshRemake();
    const sending = task.generateRemake();
    await tick();
    dialogs.at(-1).resolve(true);
    await sending;
  }
  assert.equal(keys.length, 4);
  assert.notEqual(keys[0], keys[1]);
  assert.equal(keys[0], keys[2]);
  assert.equal(keys[1], keys[3]);
});

test("a replacement model can be confirmed after a stale model is removed without losing the draft", async () => {
  const { models, task, videos } = await prepare();
  const text = "只改结尾，保留原来的台词";
  task.editRemakePrompt({ detail: { value: text } });
  models[0] = { ...models[0], id: "new" };
  await task.loadRemakeModels(true);
  assert.ok(task.data.draftError);
  await task.generateRemake();
  assert.equal(videos.length, 0);
  // There is only one remaining model, so the model picker cannot open.
  assert.equal(task.data.remakeModel, "new");
  await task.retryRemakeDraft();
  assert.equal(task.data.draftError, "");
  assert.equal(task.data.remakePrompt, text);
  await task.generateRemake();
  assert.equal(videos[0].model, "new");
  assert.equal(videos[0].prompt, text);
});

test("Agent full width and short image references bind to the right file in both modes", async () => {
  const { task, h, models, videos } = await prepare({ agent: true });
  const pics = ["face", "bag"].map((id,i) => ({
    id, label: "图片" + (13+i), isImage: true, data: { type: "image/jpeg", size: 20 },
  }));
  task.entry = { project: "a", video: { label: "视频3" }, pictures: pics,
    note: "把＠视频３中的主角换成＠图１３，手提包换成@图片 14", link: "" };
  task.data.assets = [pics[1], pics[0]];
  require("./remake-fixture.cjs").splitModels(models);
  h.service("../utils/config-cache").loadConfig = async () => ({ models, remakeVideoEdit: true });
  h.service("hot-import").editOptions = async () => ({ seconds: 10, models: { video: 2 } });
  h.service("hot-import").remakeBrief = async (...args) => ({ prompt: "原稿", edit: args[6] });
  await task.loadRemakeModels(true);
  await task.generateRemake();
  await chooseSpec(task, "method", 0);
  await task.generateRemake();
  assert.deepEqual(videos.map(v => v.mode), ["omni_ref", "video_edit"]);
  for (const input of videos) {
    assert.match(input.prompt, /把@视频1中的主角换成@图片2，手提包换成@图片1/);
    assert.deepEqual(Array.from(input.assets).slice(1), ["bag", "face"]);
  }
});

test("a late rerun cannot replace the current source's subjects", async () => {
  const { task, h } = await prepare();
  let resolve;
  h.service("hot-breakdown").rerunBreakdown = () => new Promise(r => { resolve = r; });
  const pending = task.retryBreakdown();
  await tick();
  task.data.job = { ...task.data.job, resultAssetId: "different" };
  resolve({ subjects: [{ name: "旧人物", kind: "person" }], shots: [] });
  await pending;
  assert.equal(task.data.swaps.length, 0);
  assert.equal(task.data.rebreaking, false);
});

test("a wrong asset response cannot silently stand in for a saved remake picture", async () => {
  const { task, h } = await prepare();
  task.data.job.input.assets = ["expected"];
  h.api.request = async () => ({ id: "other", data: { type: "image/jpeg", url: "wrong.jpg" } });
  await task.loadAssets();
  assert.ok(task.data.assetError);
  assert.equal(task.data.assets.length, 0);
});

test("an older shared reference retry is migrated only for its exact draft", async () => {
  const { task, h, videos, dialogs } = await prepare();
  await task.generateRemake();
  const key = "before-upgrade";
  h.storage.set("pending-remake", { key, fingerprint: JSON.stringify(videos[0]) });
  h.api.submitInput = h.service("jobs").submitInput;
  const read = h.service("request").request;
  const keys = [];
  h.service("request").request = async (url, method, input, id) => {
    if (url === "/remake/prompt") return read(url, method, input, id);
    if (url === "/jobs/quote") return { units: 500, sufficient: true, availableUnits: 2000, billingEnabled: true };
    keys.push(id);
    throw Error("断网");
  };
  for (const approve of [false, true, true]) {
    const send = task.generateRemake();
    await tick();
    dialogs.at(-1).resolve(approve);
    await send;
    if (!approve) assert.equal(h.storage.get("pending-remake").key, key);
  }
  assert.deepEqual(keys, [key, key]);
  assert.equal(h.storage.has("pending-remake"), false);
});

test("an unselected project image stays unbound regardless of shorthand or full-width digits", async () => {
  const { h } = await prepare();
  const { remakeNote } = h.service("remake-entry");
  const pictures = [{ label: "图片13", id: "face" }];
  for (const ref of ["@图13", "＠图片１３", "＠ 图 １３"]) {
    const out = remakeNote({ pictures, note: "人物参考" + ref }, ["other"]);
    assert.equal(out.missing, "图片13");
  }
});

async function failedRemake(mode) {
  const { task, h, dialogs } = await prepare();
  const posts = [];
  task.setData({ job: { ...task.data.job, status: "failed", retryable: true, input: {
    kind: "video", feature: "remake", mode, assets: ["video"], prompt: "换背景", model: "video",
  } } });
  h.service("request").request = async () => ({ units: 500, sufficient: true, availableUnits: 2000, billingEnabled: true });
  h.api.request = async (url, method, input, key) => {
    posts.push({ url, input, key });
    throw Error("断网");
  };
  return { task, dialogs, posts };
}

for (const mode of ["omni_ref", "video_edit"]) {
  test(mode + " retry cannot spend a confirmation from a previous visit", async () => {
    const { task, dialogs, posts } = await failedRemake(mode);
    const sending = task.retry();
    await tick();
    task.onHide();
    task.visible = true;
    dialogs[0].resolve(true);
    await sending;
    assert.equal(posts.length, 0);
  });

  test(mode + " retry after disconnect confirms again using the original request key", async () => {
    const { task, dialogs, posts } = await failedRemake(mode);
    for (let i = 0; i < 2; i++) {
      const sending = task.retry();
      await tick();
      assert.equal(dialogs.length, i + 1);
      dialogs[i].resolve(true);
      await sending;
    }
    assert.equal(posts.length, 2);
    assert.equal(posts[0].key, posts[1].key);
  });
}
