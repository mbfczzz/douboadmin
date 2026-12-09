const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// A 按次 video model (perRequest: every length priced the same, as the
// server's catalog says) starts at its longest length; one priced by length
// at its shortest. A length the user set is kept across models.
const video = (id, extra = {}) => ({ id, name: id, kind: "video", modes: ["t2v"], resolutions: ["720p"], ratios: ["9:16"], durations: [10, 5, 15], ...extra });
const models = [video("per-request", { perRequest: true }), video("per-second"), video("per-request-10", { perRequest: true, durations: [5, 10] })];
const pick = (id) => ({ currentTarget: { dataset: { id } } });

test("the shared rule: no length asked for is the longest for 按次, the shortest otherwise", () => {
  const { modelSettings } = harness().service("creation/models");
  const at = (model, duration) => modelSettings(model, { resolution: "", ratio: "9:16", duration }).duration;
  assert.deepEqual([at(models[0], 0), at(models[1], 0)], [15, 5]);
  assert.deepEqual([at(models[0], 10), at(models[1], 10), at(models[0], 12)], [10, 10, 10], "a length asked for (a plan, a remake) stays, or its closest");
});

test("创作 starts a 按次 model at its longest and follows each model until the user sets a length", async () => {
  const h = harness(), page = h.page("create");
  h.api.request = async () => ({ models });
  page.setData({ kind: "video" });
  await page.loadModels();
  assert.deepEqual([page.data.model, page.data.duration, page.data.durationIndex], ["per-request", 15, 2]);
  page.selectModel(pick("per-second"));
  assert.equal(page.data.duration, 5, "back to the shortest where length costs more");
  page.selectModel(pick("per-request-10"));
  assert.equal(page.data.duration, 10);
  await page.loadModels(); // a refresh on return keeps the default as it is
  assert.equal(page.data.duration, 10);
  // Set by the user: kept (or its closest) whatever the model.
  page.selectModel(pick("per-request"));
  page.duration({ detail: { value: 1 } });
  assert.deepEqual([page.data.duration, page.data.durationChosen], [10, true]);
  page.selectModel(pick("per-second"));
  assert.equal(page.data.duration, 10);
  await page.loadModels();
  assert.equal(page.data.duration, 10);
});

test("a draft's length (编辑, 去编辑页精调) is kept on a 按次 model", async () => {
  const h = harness(), page = h.page("create");
  h.api.request = async () => ({ models });
  h.storage.set("edit-draft", { kind: "video", model: "per-request", prompt: "海边", ratio: "9:16", resolution: "720p", duration: 5, assets: [] });
  page.onShow();
  await page.loadModels();
  assert.deepEqual([page.data.model, page.data.duration, page.data.durationChosen], ["per-request", 5, true]);
});

// Lengths past 30 s (HappyWan's 45) are offered, up to 120 s (server
// core.MaxVideoSeconds); an Agent plan of 90 s stays 90.
test("long lengths are offered and a long plan keeps its length", () => {
  const h = harness();
  const { modelSettings } = h.service("creation/models");
  const long = video("long", { durations: [5, 45, 47, 121] });
  const s = modelSettings(long, { resolution: "", ratio: "9:16", duration: 45 });
  assert.deepEqual(JSON.parse(JSON.stringify([s.durations, s.duration])), [[5, 45, 47], 45]);
  const { splitReply } = h.service("../utils/agent-plan");
  const plan = splitReply("```plan\n" + JSON.stringify({ kind: "video", title: "长片", duration: 90, prompt: "一段长视频" }) + "\n```").plan;
  assert.equal(plan.duration, 90);
  const tooLong = splitReply("```plan\n" + JSON.stringify({ kind: "video", title: "超长", duration: 300, prompt: "超长视频" }) + "\n```").plan;
  assert.equal(tooLong.duration, 120, "before the config is read: 120 s at most");
  // Configured in 模型管理: the longest a video model makes is 45 s, so a
  // 90 s plan is 45.
  h.service("model-names").rememberModels([video("happywan", { durations: [4, 30, 45] }), video("short", { durations: [5, 10] }), { id: "chat", kind: "chat", durations: [] }]);
  assert.equal(splitReply("```plan\n" + JSON.stringify({ kind: "video", title: "长片", duration: 90, prompt: "一段长视频" }) + "\n```").plan.duration, 45);
  assert.equal(splitReply("```plan\n" + JSON.stringify({ kind: "video", title: "短片", duration: 20, prompt: "短视频" }) + "\n```").plan.duration, 20);
});

// The Agent page shows its history before the models arrive: once they do,
// a plan's length is capped by them (no stale 90 s card).
test("plans shown before the models arrive are capped once they do", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const config = { models: [video("happywan", { durations: [4, 30, 45] }), { id: "chat", key: "deepseek:flash", name: "DeepSeek", kind: "chat", durations: [] }] };
  const list = [{ id: "s1", version: 1, data: { title: "项目", skill: "store", assets: [], activeAt: "2026-12-09T00:00:00Z" } }];
  const reply = { id: "c1", status: "succeeded", createdAt: "2026-12-09T00:00:00Z", input: { kind: "chat", prompt: "做一个视频", sessionId: "s1", assets: [] }, result: "```plan\n" + JSON.stringify({ kind: "video", title: "长片", duration: 90, prompt: "一段长视频" }) + "\n```" };
  let release;
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1].split("?")[0];
    const ok = (data) => o.success({ statusCode: 200, data });
    if (path === "/config") return (release = () => ok(config));
    if (path === "/agent/sessions") return ok(list);
    if (path === "/agent/skills") return ok([{ id: "store", name: "探店视频" }]);
    if (path === "/agent/sessions/s1") return ok({ ...list[0], assets: [] });
    if (path === "/jobs/quote") return; // the chat price never answers: the plans do not wait for it
    return ok({ items: [reply], total: 1 });
  };
  page.onShow();
  for (let i = 0; i < 40 && !page.data.messages.some((m) => m.plan); i++) await new Promise(setImmediate);
  const before = page.data.messages.find((m) => m.plan);
  assert.ok(before, "the history shows before the models arrive");
  assert.ok(release, "the models were asked for");
  release();
  for (let i = 0; i < 40; i++) await new Promise(setImmediate);
  assert.equal(page.data.messages.find((m) => m.plan).plan.duration, 45, "was " + before.plan.duration);
  page.onUnload();
});
