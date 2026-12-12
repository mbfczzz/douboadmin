const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");

const plain = (v) => JSON.parse(JSON.stringify(v));
const pic = (id) => ({ id, isImage: true, data: { type: "image/png", url: "/m/" + id + ".png" } });

// A page whose project saves answer only when released (a slow network).
function slowProject(h, page, opts = {}) {
  const puts = [], waiting = [];
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    if (o.method === "PUT") {
      puts.push(plain(o.data));
      const answer = () => o.success({ statusCode: 200, data: { id: "s1", version: puts.length + 1, data: { title: "店", skill: "store", assets: o.data.assets } } });
      return opts.slow ? waiting.push(answer) : answer();
    }
    o.success({ statusCode: 200, data: path === "/config" ? { models: [] } : { items: [], total: 0 } });
  };
  const labelled = h.service("../pages/agent/materials").materialLabels([pic("old"), pic("new")]);
  page.setData({ session: { id: "s1", version: 1, data: { title: "店", skill: "store", assets: ["old", "new"] }, assets: [] }, materials: labelled });
  page.history = [{ id: "q1", status: "succeeded", input: { kind: "chat", prompt: "分析这张", assets: ["old"] } }];
  return { puts, release: () => waiting.splice(0).forEach((f) => f()), labelled };
}

test("编辑 keeps the old question's attachments when the draft's own are dropped meanwhile", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const { puts, release, labelled } = slowProject(h, page, { slow: true });
  page.setData({ attached: [{ ...labelled[1], fresh: true }] }); // uploaded for the draft, not sent
  page.editMessage({ currentTarget: { dataset: { id: "q1u" } } });
  await new Promise(setImmediate);
  release(); // the draft's file leaves the project after the edit showed
  await new Promise(setImmediate);
  assert.deepEqual(puts[0].assets, ["old"]);
  assert.deepEqual(plain(page.data.attached.map((a) => a.id)), ["old"], "the edit's attachment was overwritten");
  assert.equal(page.data.editing, "q1");
  // 取消: the composer stays empty when the save returns.
  page.cancelEdit();
  await new Promise(setImmediate);
  release();
  await new Promise(setImmediate);
  assert.deepEqual(plain(page.data.attached), []);
  page.onUnload();
});

test("retrying a stale add does not resurrect removed files or duplicate a concurrent upload", async () => {
  const h = harness();
  await h.api.signIn();
  const sent = [];
  h.wx.request = (o) => {
    const ok = (data, statusCode = 200) => o.success({ statusCode, data });
    if (o.method !== "PUT") return ok({ id: "s", version: 8, data: { assets: ["kept", "shared", "remote"] } });
    sent.push(plain(o.data));
    if (sent.length === 1) return ok({ error: "版本冲突" }, 409);
    return ok({ id: "s", version: 9, data: { assets: o.data.assets } });
  };
  await h.service("agent").updateSession("s", 7, { assets: ["gone", "kept", "shared", "local"] }, ["gone", "kept"]);
  assert.deepEqual(sent[1], { version: 8, assets: ["kept", "shared", "remote", "local"] });
});

test("quick × on several attachments saves one change after another, none coming back", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const { puts, release } = slowProject(h, page, { slow: true });
  const labelled = h.service("../pages/agent/materials").materialLabels([pic("a"), pic("b"), pic("c"), pic("d")]);
  page.setData({ materials: labelled, attached: labelled.slice(1).map((m) => ({ ...m, fresh: true })) });
  const taps = ["b", "c"].map((id) => page.detach({ currentTarget: { dataset: { id } } }));
  for (let i = 0; i < 4; i++) {
    await new Promise(setImmediate);
    release();
  }
  await Promise.all(taps);
  assert.deepEqual(puts.map((p) => p.assets), [["a", "c", "d"], ["a", "d"]]);
  assert.deepEqual(plain(page.data.attached.map((m) => [m.id, m.label])), [["d", "图片2"]]);
  page.onUnload();
});

test("a version conflict applies the change to the project's list, not the page's whole copy", async () => {
  const h = harness();
  await h.api.signIn();
  const { updateSession } = h.service("agent");
  const sent = [];
  h.wx.request = (o) => {
    if (o.method === "PUT") {
      sent.push(plain(o.data.assets));
      if (sent.length === 1) return o.success({ statusCode: 409, data: { error: "版本冲突" } });
      return o.success({ statusCode: 200, data: { id: "s1", version: 9, data: { assets: o.data.assets } } });
    }
    // Another device added "x" meanwhile.
    o.success({ statusCode: 200, data: { id: "s1", version: 8, data: { assets: ["a", "b", "x"] }, assets: [] } });
  };
  await updateSession("s1", 1, { assets: ["a", "c"] }, ["a", "b"]); // removed b, added c
  assert.deepEqual(sent[1], ["a", "x", "c"]);
});

test("older turns stop loading even when a poll reloaded the page meanwhile", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  let answer;
  h.wx.request = (o) => (answer = () => o.success({ statusCode: 200, data: { items: [], total: 0 } }));
  page.setData({ session: { id: "s1", version: 1, data: { assets: [] }, assets: [] }, hasOlder: true });
  const pending = page.older();
  page.loadVersion++; // a poll of a running generation
  while (!answer) await new Promise(setImmediate);
  answer();
  await pending;
  assert.equal(page.data.loadingOlder, false);
  page.onUnload();
});

test("重新编辑 on a failed reply brings back what its question carried", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  slowProject(h, page);
  page.retry({ currentTarget: { dataset: { id: "q1a", prompt: "分析这张" } } });
  assert.equal(page.data.prompt, "分析这张");
  assert.deepEqual(plain(page.data.attached.map((a) => a.id)), ["old"]);
  assert.equal(page.data.editing, "q1");
  // A draft does not replace the stop key in the text composer.
  assert.match(fs.readFileSync("pages/agent/index.wxml", "utf8"), /wx:if="\{\{!voiceMode&&!voiceBusy&&replying&&!busy\}\}" class="send ready" bindtap="stopReply"/);
  page.onUnload();
});

test("several files at once: one failing keeps the others", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const { puts } = slowProject(h, page);
  const api = h.service("../utils/api");
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 0 }); // 从手机相册选择
  api.chooseReferenceFiles = async () => [{ path: "1" }, { path: "2" }, { path: "3" }];
  api.upload = async (path) => {
    if (path === "2") throw new Error("网络中断");
    return { id: "u" + path, data: { type: "image/png", url: "/u" + path } };
  };
  let shown = "";
  api.error = (e) => (shown = e.message);
  await page.addMaterial({ currentTarget: { dataset: { kind: "image" } } });
  assert.deepEqual(puts[0].assets, ["old", "new", "u1", "u3"]);
  assert.deepEqual(plain(page.data.attached.map((a) => a.id)), ["u1", "u3"]);
  assert.match(shown, /1 个素材上传失败/);
  page.onUnload();
});

test("确认生成 reads 图片2张 as a count, and leaves a long plan to the model", () => {
  const h = harness();
  const { planInput, sentMaterials } = h.service("../pages/agent/plan");
  const pics = [pic("p1"), pic("p2")];
  const counted = plain(sentMaterials("生成图片2张，背景用图片1", pics));
  assert.deepEqual(counted.assets.map((a) => a.id), ["p1"]);
  assert.equal(counted.prompt, "生成图片2张，背景用@图片1");
  const named = plain(sentMaterials("参考@图片2 张开双臂", pics));
  assert.deepEqual(named.assets.map((a) => a.id), ["p2"], "an @ mention before 张 is still a picture");
  assert.equal(named.prompt, "参考@图片1 张开双臂");
  const model = { id: "v", name: "短模型", kind: "video", modes: ["t2v"], referenceTypes: [], durations: [5], ratios: ["9:16"], resolutions: ["720p"], settings: { maxPromptChars: 100 } };
  const plan = { kind: "video", title: "t", duration: 5, ratio: "9:16", prompt: "镜头".repeat(80), shots: [] };
  assert.equal(planInput(plan, [model], [], "s").prompt.length, 160, "its length is the model's to refuse");
  // A long plan's prompt and shots reach the card whole (up to the plan limits).
  const { splitReply } = h.service("../utils/agent-plan");
  const long = { kind: "video", title: "长", prompt: "画".repeat(9000), shots: Array.from({ length: 10 }, (_, i) => ({ time: i + "秒", scene: "景", line: "台词".repeat(100) })) };
  const card = splitReply("```plan\n" + JSON.stringify(long) + "\n```").plan;
  assert.equal(card.prompt.length, 9000);
  assert.equal(card.shots.length, 10);
  assert.equal(card.shots[0].line.length, 200);
});

test("an Agent message is never asked about its points; the composer shows them", async () => {
  const h = harness();
  await h.api.signIn();
  const { confirmBudget } = h.service("business");
  let asked = 0;
  h.wx.showModal = async () => (asked++, { confirm: true });
  h.wx.request = (o) => o.success({ statusCode: 200, data: { units: 90, billingEnabled: true, sufficient: true, availableUnits: 1000 } });
  const input = await confirmBudget({ kind: "chat", model: "per-call", prompt: "你好" }, true);
  assert.equal(input.expectedCostUnits, 90);
  assert.equal(asked, 0);
});

test("新建 or another project first takes the draft's unsent attachments off this one", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const { puts, labelled } = slowProject(h, page);
  page.setData({ attached: [{ ...labelled[1], fresh: true }] });
  await page.startOver();
  assert.deepEqual(puts[0].assets, ["old"]);
  assert.equal(page.data.session, null);
  page.onUnload();
});
