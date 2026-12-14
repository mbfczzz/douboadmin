const test = require("node:test");
const assert = require("node:assert/strict");
const { prepare, tick } = require("./remake-fixture.cjs");

test("legacy paid script caches and interrupted requests cannot replace a server draft or trigger a retry", async () => {
  const initial = await prepare();
  const key = "view-cache:" + initial.task.draftPlan.key + "chat";
  const saved = { owner: "me", at: Date.now(), value: "old-script" };
  const storage = [[key, saved], [key + ":pending", saved], ["pending-remake-script", { key: "old" }]];
  const { task, requests, open, dialogs } = await prepare({ fresh: false, storage, hidden: true });
  task.visible = true;
  await open();
  assert.equal(task.data.remakePrompt, "参考@视频1。0–10秒：餐厅，人物转身，中景。");
  assert.deepEqual(requests.map(r => r.url), ["/remake/prompt"]);
  assert.equal(dialogs.length, 0);
});

test("an older brief keeps dialogue unchanged and manual edits are submitted verbatim", async () => {
  const { h, task, videos } = await prepare();
  const speech = "台词“编辑@视频1”";
  h.service("hot-import").remakeBrief = async () => ({
    prompt: "【画面文字限制】不要字幕。\n编辑 ＠视频１。\n0–10秒：女孩转身，" + speech,
  });
  await task.refreshRemake(true);
  assert.equal(task.data.remakePrompt, "【画面文字限制】不要字幕。\n参考@视频1。\n0–10秒：女孩转身，" + speech);
  await task.generateRemake();
  assert.equal(videos[0].prompt, task.data.remakePrompt);
  const value = "编辑@视频1。手写修改";
  task.editRemakePrompt({ detail: { value } });
  await task.generateRemake();
  assert.equal(videos[1].prompt, value);
});

test("an upload finishing for a different original cannot bind its image", async () => {
  const { task, h, requests } = await prepare();
  let complete;
  h.api.chooseReferenceFile = async () => ({ path: "photo" });
  h.api.upload = () => new Promise(resolve => { complete = resolve; });
  const picking = task.addGenericPicture();
  await tick();
  task.setData({ job: { ...task.data.job, resultAssetId: "different" } });
  complete({ id: "stale", data: { type: "image/jpeg", url: "photo" } });
  await picking;
  assert.equal(task.data.assets.length, 0);
  assert.equal(task.data.swapUploading, -1);
  assert.equal(requests.length, 1);
});

test("a video price change never discards manual edits or triggers another rewrite", async () => {
  const { h, task, requests } = await prepare();
  const { RequestError } = h.service("errors");
  h.api.submitInput = async () => { throw new RequestError(409, "积分价格已变化"); };
  task.editRemakePrompt({ detail: { value: "参考@视频1，手动调整" } });
  await task.generateRemake();
  await tick();
  assert.equal(task.data.remakePrompt, "参考@视频1，手动调整");
  assert.ok(requests.every(r => r.url === "/remake/prompt"));
});
