const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const tap = (id) => ({ currentTarget: { dataset: { id } } });
const next = () => new Promise((resolve) => setImmediate(resolve));
const skills = ["remake", "remix", "douyin", "teardown", "poster", "copy"].map((id) => ({
  id, name: id, link: ["remake", "teardown"].includes(id),
}));
function setup(pins) {
  const h = harness(), p = h.page("agent"), sent = [];
  const session = { id: "p", version: 1, data: { skill: "general", skills: pins, assets: [] } };
  p.setData({ skills, session, ...h.service("../pages/agent/skills").skillState(skills, pins), model: "chat" });
  h.service("chat-model").chatModel = async () => ({ id: "chat", referenceTypes: ["image"] });
  h.api.submitInput = async (input) => {
    sent.push(input);
    return { id: "j", input, status: "queued" };
  };
  p.load = async () => {};
  return { h, p, sent };
}

test("old account-analysis pins clear before a chat without importing the account as a video", async () => {
  for (const prompt of ["分析这个账号 https://v.douyin.com/abc/", "https://www.douyin.com/user/abc"]) {
    const { h, p, sent } = setup(["douyin"]);
    const reads = [], saves = [];
    h.service("agent").updateSession = async (id, version, data) => {
      saves.push(Array.from(data.skills));
      return { id, version: version + 1, data };
    };
    h.api.request = async (path) => { reads.push(path); throw Error("unexpected import"); };
    p.setData({ prompt });
    await p.send();
    assert.deepEqual(saves, [[]]);
    assert.equal(p.data.pinnedSkills.length, 0);
    assert.deepEqual(reads, []);
    assert.equal(sent[0].prompt, prompt);
  }
});

test("a retired legacy skill cannot be silently sent when clearing it fails", async () => {
  const { h, p, sent } = setup([]);
  p.setData({ "session.data.skill": "copy", "session.data.skills": null, prompt: "原来的草稿" });
  h.api.error = () => {};
  let attempts = 0;
  h.service("agent").updateSession = async (id, version, data) => {
    assert.deepEqual(Array.from(data.skills), []);
    if (++attempts === 1) throw Error("网络故障");
    return { id, version: version + 1, data };
  };
  await p.send();
  assert.equal(sent.length, 0);
  assert.equal(p.data.prompt, "原来的草稿");
  await p.send();
  assert.equal(sent.length, 1);
  assert.equal(attempts, 2);
});

test("older servers must acknowledge a single selection before sending a legacy project", async () => {
  const { h, p, sent } = setup(["remake", "copy", "unavailable"]);
  const saves = [];
  h.api.error = () => {};
  h.service("agent").updateSession = async (id, version, { skills }) => {
    saves.push(Array.from(skills));
    if (saves.length === 1) throw Error("暂时无法保存");
    return { id, version: version + 1, data: { skills } };
  };
  p.setData({ prompt: "写发布文案" });
  await p.send();
  assert.equal(sent.length, 0);
  assert.equal(p.data.prompt, "写发布文案");
  await p.send();
  assert.deepEqual(saves, [["remake"], ["remake"]]);
  assert.equal(sent.length, 1);
});

test("rapid pin changes are persisted in order and sending waits for the last acknowledgement", async () => {
  const { h, p, sent } = setup([]);
  const pending = [];
  h.service("agent").updateSession = (_, version, patch) => new Promise((resolve) => {
    pending.push({ version, pins: Array.from(patch.skills), finish: () => resolve({ version: version + 1 }) });
  });
  p.setData({ prompt: "做电商主图" });
  p.toggleSkill(tap("poster"));
  p.toggleSkill(tap("remix"));
  const request = p.send();
  assert.equal(pending.length, 1);
  pending[0].finish();
  await next();
  assert.equal(sent.length, 0);
  assert.deepEqual(pending[1].pins, ["remix"]);
  assert.equal(pending[1].version, 2);
  pending[1].finish();
  await request;
  assert.equal(sent.length, 1);
  assert.equal(p.data.session.version, 3);
});

test("a failed batch rolls back to acknowledged pins and keeps the draft unsent", async () => {
  const { h, p, sent } = setup(["remix"]);
  h.service("agent").updateSession = async () => { throw Error("网络故障"); };
  h.api.error = () => {};
  p.setData({ prompt: "这句话不要丢失" });
  p.toggleSkill(tap("teardown"));
  p.toggleSkill(tap("poster"));
  await p.send();
  assert.deepEqual(Array.from(p.data.session.data.skills), ["remix"]);
  assert.equal(sent.length, 0);
  assert.equal(p.data.prompt, "这句话不要丢失");
});

test("a project switch during model lookup never delivers the old draft to the new project", async () => {
  const { h, p, sent } = setup(["remix"]);
  let resolve;
  h.service("chat-model").chatModel = () => new Promise((done) => { resolve = done; });
  p.setData({ prompt: "给上个作品写文案" });
  const sending = p.send();
  p.setData({ session: { ...p.data.session, id: "new" }, prompt: "新项目草稿" });
  resolve({ id: "chat" });
  await sending;
  assert.equal(sent.length, 0);
  assert.equal(p.data.prompt, "新项目草稿");
});

test("a late chat response cannot append to another project or clear its attachments", async () => {
  const { h, p } = setup(["remix"]);
  let finish;
  h.api.submitInput = (input) => new Promise((done) => {
    finish = () => done({ id: "job", input, status: "queued" });
  });
  p.setData({ prompt: "文案" });
  const sending = p.send();
  await next();
  p.setData({ session: { ...p.data.session, id: "other" }, prompt: "文案", attached: [{ id: "new" }] });
  finish();
  await sending;
  assert.equal(p.data.messages.length, 0);
  assert.equal(p.data.attached[0].id, "new");
  assert.equal(p.data.prompt, "文案");
});

test("non-replacement skill requests with an attached video bypass the subject picker", async () => {
  for (const prompt of ["给这条视频写发布文案", "只检查这段提示词：把视频里的女主换成我", "保留视频的动作和节奏，给我三个不同的画面风格供选择。"]) {
    const { p, sent } = setup([prompt.includes("风格") ? "remix" : "remake"]);
    p.setData({ prompt, attached: [{ id: "v", isVideo: true, label: "视频1" }] });
    await p.send();
    assert.equal(p.data.choosing, false, prompt);
    assert.equal(sent[0]?.prompt, prompt);
  }
});

test("changing a link during import never sends or restores the previous link", async () => {
  const { h, p, sent } = setup(["teardown"]);
  p.setData({ prompt: "https://v.douyin.com/abc/" });
  const current = "换个视频 https://v.douyin.com/xyz/";
  const requests = [];
  h.api.request = async (path) => {
    requests.push(path);
    if (path === "/hot/link") return { id: "7301" };
    p.setData({ prompt: current });
    return { id: "j", status: "succeeded", resultAssetId: "v" };
  };
  await p.send();
  assert.deepEqual(requests, ["/hot/link", "/hot/videos/7301/import"]);
  assert.equal(p.data.prompt, current);
  assert.equal(p.data.uploading, false);
  assert.equal(sent.length, 0);
});

test("numbered shots and source edits never reapply the preview thumbnail to the whole scene", () => {
  const { planPrompt, sentMaterials } = harness().service("../pages/agent/plan");
  const shots = [
    { time: "0-3秒", scene: "女子抱猫", asset: "图片3", line: "想去哪里" },
    { time: "3-5秒", scene: "猫抬头", asset: "图片2", line: "" },
  ];
  const prompt = "镜头1：@图片3 的女子抱起 @图片2 的猫，说“想去哪里”。镜头2：猫抬头。";
  assert.equal(planPrompt({ kind: "video", prompt, shots }), prompt);
  const edit = "编辑@视频2。将女子换成@图片3中的人，猫保持原样。";
  const text = planPrompt({ kind: "video", prompt: edit, shots });
  assert.match(text, /镜头1：台词：“想去哪里”/);
  assert.doesNotMatch(text, /0-3秒|@图片2|用@图片3/);
  const files = ["image/jpeg", "video/mp4", "image/jpeg", "image/jpeg", "video/mp4"].map((type, id) => ({ id, data: { type } }));
  const actual = sentMaterials(text, files);
  assert.deepEqual(Array.from(actual.assets, (f) => f.id), [3, 4]);
  assert.match(actual.prompt, /编辑@视频1。将女子换成@图片1/);
  assert.equal(planPrompt({ kind: "image", prompt: "静物", shots }), "静物");
});

test("legacy retries keep text-only references without attaching files or opening the history picker", async () => {
  const { h, p, sent } = setup([]);
  const materials = h.service("../pages/agent/materials").materialLabels([
    { id: "clip", isVideo: true }, { id: "pic", isImage: true }, { id: "other", isImage: true },
  ]);
  // Old clients named project videos and pictures even for text-only models.
  const prompt = "按@视频1和＠图片1 写文案";
  p.history = [{ id: "original", status: "failed", input: { kind: "chat", sessionId: "p", assets: [], prompt } }];
  p.setData({ materials });
  p.retry(tap("originala"));
  assert.equal(p.data.editing, "original");
  assert.equal(p.data.attached.length, 0);
  p.setData({ prompt: prompt + "加上@图片2" });
  await p.send();
  assert.equal(sent.length, 0);
  p.setData({ prompt: prompt + "，精简一点" });
  await p.send();
  assert.equal(sent[0].revises, "original");
  assert.deepEqual(Array.from(sent[0].assets), []);
  assert.equal(sent[0].prompt, prompt + "，精简一点");
  p.setData({ prompt });
  await p.send();
  assert.equal(sent.length, 1, "a new draft cannot reuse old labels");
  p.onUnload();
});

test("a removed attachment cannot silently become an old name-only reference", async () => {
  const { p, sent } = setup([]);
  p.history = [{ id: "origin", input: { kind: "chat", sessionId: "p", assets: ["pic"], prompt: "@图片1" } }];
  p.setData({ editing: "origin", prompt: "@图片1", materials: [{ id: "pic", label: "图片1" }], attached: [] });
  await p.send();
  assert.equal(sent.length, 0);
  p.onUnload();
});

test("older plans normalize full-width markers and never drop a missing reference when opening the editor", () => {
  const { p, h } = setup([]);
  const files = [{ id: "a", data: { type: "image/png" } }, { id: "b", data: { type: "image/png" } }];
  const { sentMaterials } = h.service("../pages/agent/plan");
  const original = sentMaterials("参考＠图片2", files);
  assert.equal(original.prompt, "参考@图片1");
  assert.equal(original.assets[0].id, "b");
  const plan = { kind: "image", prompt: "用＠图片3", shots: [] };
  p.setData({ messages: [{ plan }], materials: files });
  p.use({ currentTarget: { dataset: { index: 0 } } });
  assert.equal(h.wx.getStorageSync("edit-draft"), undefined);
  assert.equal(h.nav.length, 0);
  p.onUnload();
});
