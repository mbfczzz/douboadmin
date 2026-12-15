const test = require("node:test");
const assert = require("node:assert/strict");
const { prepare, tick, chooseSpec } = require("./remake-fixture.cjs");

for (const agent of [false, true]) {
  test((agent ? "Agent" : "standalone") + " remake uses only the server prompt even with a paid chat model", async () => {
    const { task, dialogs, requests, videos, open } = await prepare({ agent });
    const expected = "参考@视频1。0–10秒：餐厅，人物转身，中景。" + (agent ? "\n用户补充要求（优先）：保留台词" : "");
    assert.equal(task.data.remakePrompt, expected);
    assert.equal(task.optimizeRemake, undefined);
    assert.equal(task.data.scriptModel, undefined);
    await open();
    assert.equal(requests.length, 1);
    assert.equal(videos.length + dialogs.length, 0);
    await task.generateRemake();
    assert.equal(videos.length, 1);
    assert.equal(videos[0].kind, "video");
    assert.equal(videos[0].prompt, expected);
    assert.equal(videos[0].sessionId, agent ? "a" : undefined);
    assert.ok(requests.every(r => r.url === "/remake/prompt"));
  });
}

test("changing duration and adding or removing a picture only requests new briefs", async () => {
  const { h, task, requests, videos } = await prepare();
  await chooseSpec(task, "duration", 0);
  await tick();
  assert.match(task.data.remakePrompt, /0–5秒/);
  h.api.chooseReferenceFile = async () => ({ path: "photo" });
  h.api.upload = async () => ({ id: "photo", data: { type: "image/jpeg", url: "image" } });
  await task.addGenericPicture();
  await tick();
  assert.match(task.data.remakePrompt, /@图片1/);
  await task.generateRemake();
  assert.deepEqual(Array.from(videos[0].assets), ["clip", "photo"]);
  assert.equal(videos[0].prompt, task.data.remakePrompt);
  await task.removeGenericPicture({ currentTarget: { dataset: { id: "photo" } } });
  await tick();
  assert.doesNotMatch(task.data.remakePrompt, /@图片/);
  assert.ok(requests.every(r => r.url === "/remake/prompt"));
});

async function videoFlow() {
  const { h, task, dialogs, requests } = await prepare();
  const original = h.service("request").request;
  assert.deepEqual(requests.map(r => r.url), ["/remake/prompt"]);
  const posts = [], costs = [1200, 1300, 1400];
  h.api.submitInput = h.service("jobs").submitInput;
  h.service("request").request = async (url, method, input, key) => {
    if (url === "/remake/prompt") return original(url, method, input);
    assert.equal(input.kind, "video");
    if (url === "/jobs/quote")
      return { units: costs.shift(), sufficient: true, availableUnits: 9000, billingEnabled: true };
    assert.equal(url, "/jobs");
    posts.push({ input, key });
    if (posts.length === 1) throw new Error("网络中断");
    return { id: "generated", status: "queued", input };
  };
  return { task, dialogs, posts, requests, h };
}

test("only the video needs confirmation and a network retry uses the same key with a new quote", async () => {
  const { task, dialogs, posts, requests } = await videoFlow();
  for (const [i, price] of ["12", "13", "14"].entries()) {
    const submitting = task.generateRemake();
    await tick();
    const dialog = dialogs[i];
    assert.equal(dialog?.options.title, "确认生成视频");
    assert.equal(dialog.options.amount, price);
    assert.equal(dialog.options.groups[0].rows[0].value, "视频");
    assert.equal(posts.length, Math.max(0, i - 1));
    dialog.resolve(i > 0);
    await submitting;
    assert.equal(task.data.busy, false);
    assert.match(task.data.remakePrompt, /餐厅，人物转身/);
  }
  assert.ok(requests.every(r => r.url === "/remake/prompt"));
  assert.equal(posts.length, 2);
  assert.equal(posts[0].key, posts[1].key);
  assert.equal(posts[1].input.expectedCostUnits, 1400);
  assert.equal(posts[1].input.prompt, task.data.remakePrompt);
});

test("hidden pages cannot submit video from a late confirmation", async () => {
  const { task, dialogs, posts } = await videoFlow();
  const pending = task.generateRemake();
  await tick();
  task.onHide();
  dialogs[0].resolve(true);
  await pending;
  assert.equal(posts.length, 0);
});

test("returning to the same task does not revive a pending payment confirmation", async () => {
  const { task, dialogs, posts } = await videoFlow();
  const pending = task.generateRemake();
  await tick();
  task.onHide();
  task.visible = true;
  dialogs[0].resolve(true);
  await pending;
  assert.equal(posts.length, 0);
  assert.equal(task.data.busy, false);
});
