const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const { prepare, tick } = require("./remake-fixture.cjs");
const { project, file } = require("./agent-ux-fixture.cjs");

const catalog = id => ({ models: [{ id, name: id, kind: "video", durations: [15] }], categories: [] });
function switchUser(h, userId, token) {
  h.storage.set("douboSession", { userId, token, expiresAt: Date.now() + 100000 });
}

test("a slow pre-upgrade config cannot replace the new mode settings after a forced refresh", async () => {
  const h = harness();
  switchUser(h, "A", "session-A");
  const cache = h.service("../utils/config-cache");
  let finish;
  h.api.request = () => new Promise(resolve => { finish = resolve; });
  const previous = cache.loadConfig();
  h.api.request = async () => catalog("new");
  await cache.loadConfig(true);
  finish(catalog("old"));
  await previous;
  assert.equal(cache.peekConfig().models[0].id, "new");
  assert.equal(h.storage.get("config-cache").value.models[0].id, "new");
  assert.equal(h.service("model-names").knownModels()[0].id, "new");
});

test("same account login with a new session cannot be held back by an earlier empty catalog", async () => {
  const h = harness();
  const cache = h.service("../utils/config-cache");
  switchUser(h, "A", "previous");
  h.api.request = async () => ({ models: [] });
  await cache.loadConfig();
  switchUser(h, "A", "active");
  h.api.request = async () => catalog("enabled");
  const latest = await cache.loadConfig();
  assert.equal(latest.models[0]?.id, "enabled");
});

test("the first page after registration gets newly available models on the same token", async () => {
  const h = harness();
  switchUser(h, "fresh", "new-session");
  const cache = h.service("../utils/config-cache");
  h.api.request = async () => ({ activationRequired: true, models: [] });
  await cache.loadConfig();
  const page = h.page("activate");
  h.wx.reLaunch = o => h.nav.push(o);
  h.api.request = async () => catalog("available-after-approval");
  page.enter();
  assert.equal(h.nav[0].url, "/pages/templates/index");
  const config = await cache.loadConfig();
  assert.equal(config.models[0]?.id, "available-after-approval");
});

test("a valid cold cache works but corrupt legacy data is ignored and never stores a login token", async () => {
  const h = harness();
  switchUser(h, "A", "sensitive-token");
  h.storage.set("config-cache", { owner: "A", value: { models: {} } });
  const cache = h.service("../utils/config-cache");
  assert.equal(cache.peekConfig(), undefined);
  h.api.request = async () => catalog("model-A");
  await cache.loadConfig();
  const stored = h.storage.get("config-cache");
  assert.ok(!JSON.stringify(stored).includes("sensitive-token"));
  const next = harness();
  next.storage.set("config-cache", stored);
  switchUser(next, "A", "sensitive-token");
  const restored = next.service("../utils/config-cache");
  assert.equal(restored.peekConfig().models[0].id, "model-A");
  switchUser(next, "B", "another-session");
  assert.equal(restored.peekConfig(), undefined);
  assert.equal(next.service("model-names").knownModels().length, 0);
});

test("refreshing to an empty catalog removes the stale model name and stored record", async () => {
  const h = harness();
  const cache = h.service("../utils/config-cache");
  switchUser(h, "A", "session-A");
  h.api.request = async () => catalog("old");
  await cache.loadConfig();
  h.api.request = async () => ({ models: [] });
  await cache.loadConfig(true);
  assert.equal(h.service("model-names").knownModels().length, 0);
  assert.equal(h.storage.has("config-cache"), false);
});

test("a stale task hidden on account change cannot show the previous user's prompt or references after a 404", async () => {
  const { h, task } = await prepare();
  task.setData({ assets: [file("mine")], swaps: [{ name: "主角", pick: "mine" }] });
  task.onHide();
  switchUser(h, "new-user", "session-B");
  h.api.request = async () => { throw Error("任务不存在"); };
  await task.load();
  assert.equal(task.data.job, null);
  assert.equal(task.data.assets.length, 0);
  assert.equal(task.data.remakePrompt, "");
  assert.equal(task.data.swaps.length, 0);
  assert.equal(task.copyRemakePrompt(), undefined);
});

test("task refresh failures stay recoverable for the same account", async () => {
  const { h, task } = await prepare();
  const draft = task.data.remakePrompt;
  h.api.request = async () => { throw Error("网络中断"); };
  await task.load();
  assert.equal(task.data.job.id, "task");
  assert.equal(task.data.remakePrompt, draft);
  assert.match(task.data.loadError, /网络中断/);
});

test("a stale material request does not repopulate the page after sign-out", async () => {
  const { h, task } = await prepare();
  task.data.job.input.assets = ["previous-picture"];
  let finish;
  h.api.request = () => new Promise(resolve => { finish = resolve; });
  const loading = task.loadAssets();
  await tick();
  h.api.clearSession();
  task.requireLogin();
  finish(file("previous-picture"));
  await loading;
  assert.equal(task.data.job, null);
  assert.equal(task.data.assets.length, 0);
});

test("a project refresh renews expired material links and keeps attachment identity", async () => {
  let now = 1000000;
  const h = harness({ Date: class extends Date { static now() { return now; } } });
  switchUser(h, "A", "active");
  const p = h.page("agent");
  p.refreshChatPrice = () => {};
  const api = h.service("agent");
  let value = "one";
  api.sessionDetail = async () => {
    const pic = file("pic");
    pic.data.url = "https://example.test/photo?Signature=" + value;
    pic.data.thumbnailUrl = "https://example.test/thumb?Signature=" + value;
    return project("saved", [pic]);
  };
  await p.showSession("saved");
  p.setData({ attached: [p.data.materials[0]], prompt: "参考@图片1" });
  value = "two";
  await p.showSession("saved");
  assert.match(p.data.thumbs["图片1"], /one$/);
  now += 20 * 60 * 1000;
  value = "three";
  await p.showSession("saved");
  assert.match(p.data.thumbs["图片1"], /three$/);
  assert.match(p.data.attached[0].data.url, /three$/);
  assert.equal(p.data.prompt, "参考@图片1");
  p.onUnload();
});
