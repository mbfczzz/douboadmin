const { test } = require("node:test");
const assert = require("node:assert/strict");
const { fixture, project, file } = require("./agent-ux-fixture.cjs");

async function context() {
  const { h, p } = await fixture();
  const { materialData, draftFor } = h.service("../pages/agent/materials");
  const video = (id) => ({ id, isVideo: true, isImage: false, data: { type: "video/mp4", size: 100 } });
  const rows = [
    file("unused"),
    video("first"),
    file("face"),
    file("bag"),
    video("old"),
    file("new"),
    video("new-video"),
  ];
  const data = materialData(rows);
  const old = { role: "user", files: ["face", "bag", "old"], id: "u1" };
  const current = draftFor([], data.materials, [rows[5], rows[6]]);
  p.setData({ ...data, ...current, session: project("A", rows), messages: [old], model: "chat" });
  const sent = [];
  h.service("chat-model").chatModel = async () => ({ id: "chat", referenceTypes: ["image"] });
  h.api.submitInput = async (input) => {
    sent.push(input);
    return { id: "j", input, status: "succeeded", result: "收到" };
  };
  p.load = async () => {};
  p.poll = p.priceLatest = p.refreshChatPrice = () => {};
  return { p, h, sent, old, resolve: h.service("../pages/agent/context-refs").resolvePrompt };
}

test("current numbers, previous ordinal and earlier video resolve to different project IDs", async () => {
  const { p, sent } = await context();
  p.setData({ prompt: "编辑刚才的视频，主角用@图片4，包用上一轮第二张图，参考上次的@图片2" });
  await p.send();
  assert.equal(sent.length, 1);
  assert.equal(sent[0].prompt, "编辑@视频2，主角用@图片4，包用@图片3，参考@图片2");
  assert.deepEqual(Array.from(sent[0].assets), ["new", "new-video"]);
  p.onUnload();
});

test("same-turn ordinals, history and instructions are not confused", async () => {
  const { p, resolve, old } = await context();
  const run = (prompt) => resolve({ ...p.data, prompt });
  assert.equal(run("用第一张图，配上视频3").prompt, "用@图片4，配上视频3");
  assert.equal(run("用上一轮图片2，配@视频3").prompt, "用@图片2，配@视频3");
  p.setData({
    messages: [
      old,
      { role: "assistant", plan: { kind: "video", prompt: "参考@视频1，背景用@图片3", shots: [] } },
    ],
  });
  assert.equal(run("沿用上一版的视频和上一版的图").prompt, "沿用@视频1和@图片3");
  assert.equal(run("上次的第二张照片").prompt, "@图片3");
  assert.ok(run("上一轮的@图片1").issue);
  assert.equal(run("上一轮的@图片2").prompt, "@图片2");
  assert.equal(run("用第2张图片").issue.includes("第2张图片"), true);
  p.onUnload();
});

test("ambiguous or missing previous attachments keep the draft unsent", async () => {
  const { p, h, sent } = await context();
  const warnings = [];
  h.api.error = (e) => warnings.push(e.message);
  for (const prompt of ["用之前的图片", "剪辑刚才的视频"]) {
    if (prompt.includes("视频")) p.setData({ messages: [{ role: "user", files: ["missing"] }] });
    p.setData({ prompt });
    await p.send();
    assert.equal(p.data.prompt, prompt);
  }
  assert.equal(sent.length, 0);
  assert.equal(warnings.length, 2);
  p.onUnload();
});

test("mixed current and previous assets bind by turn, not by a global first match", async () => {
  const { p, resolve, old } = await context();
  const run = (prompt) => resolve({ ...p.data, prompt });
  assert.equal(run("把刚才的视频里的脸换成这张图").prompt, "把@视频2里的脸换成@图片4");
  assert.equal(run("用上轮的两张图和第一段视频").prompt, "用@图片2和@图片3和@视频3");
  assert.equal(run("她说“用刚才的视频和第二张图片”").prompt, "她说“用刚才的视频和第二张图片”");
  p.setData({ messages: [old, { role: "user", files: ["face"] }] });
  assert.ok(run("上一轮的视频").issue);
  p.onUnload();
});

test("removing a current image keeps the prior reference and renumbers ordinals", async () => {
  const { p, h } = await context();
  const { draftFor } = h.service("../pages/agent/draft-labels");
  const before = [
    { id: "face", label: "图片1" },
    { id: "bag", label: "图片2" },
  ];
  const after = draftFor(before, p.data.materials, [before[1]], "用上一轮@图片1与第二张图");
  assert.equal(after.prompt, "用上一轮@图片1与@图片3");
  p.onUnload();
});

test("just uploaded prefers the draft; previous turn still resolves the previous video", async () => {
  const { p, resolve } = await context();
  const answer = resolve({ ...p.data, prompt: "用刚才上传的图片替换上一轮的视频里的人" });
  assert.equal(answer.issue, "");
  assert.equal(answer.prompt, "用@图片4替换@视频2里的人");
  p.onUnload();
});

test("changed history during model lookup never sends the newly resolved source", async () => {
  const { p, h, sent } = await context();
  p.setData({ prompt: "用@图片4替换刚才的视频里的人" });
  let finish;
  h.service("chat-model").chatModel = () =>
    new Promise((resolve) => {
      finish = resolve;
    });
  const sending = p.send();
  await new Promise(setImmediate);
  p.setData({ messages: [{ role: "user", files: ["first"] }] });
  finish({ id: "chat", referenceTypes: ["image"] });
  await sending;
  assert.equal(sent.length, 0);
  assert.ok(p.data.prompt);
  p.onUnload();
});

test("上一轮 means the last user message even when the reply reused an older video", async () => {
  const { p, resolve, old } = await context();
  const plan = { kind: "video", prompt: "参考@视频1", shots: [] };
  p.setData({ messages: [old, { role: "user", files: ["face"] }, { role: "assistant", plan }] });
  assert.ok(resolve({ ...p.data, prompt: "上一轮的视频" }).issue);
  assert.equal(resolve({ ...p.data, prompt: "上一版的视频" }).prompt, "@视频1");
  p.onUnload();
});

test("a quoted line and an ordinal are not rewritten as the wrong file on detach", async () => {
  const { p, h } = await context();
  const { draftFor } = h.service("../pages/agent/draft-labels");
  const before = [
    { id: "face", label: "图片1" },
    { id: "bag", label: "图片2" },
  ];
  const text = "她说“第二张图和图片2”，用第二张图";
  const next = draftFor(before, p.data.materials, [before[1]], text);
  assert.equal(next.prompt, "她说“第二张图和图片2”，用@图片3");
  p.onUnload();
});

test("editing mixed historical and attached references preserves distinct IDs on resend", async () => {
  const { p, sent } = await context();
  p.history = [
    {
      id: "j",
      status: "succeeded",
      input: { sessionId: "A", kind: "chat", assets: ["new"], prompt: "背景用@图片1，主角用@图片4" },
    },
  ];
  p.editMessage({ currentTarget: { dataset: { id: "ju" } } });
  await p.send();
  assert.equal(sent[0]?.prompt, "背景用@图片1，主角用@图片4");
  p.onUnload();
});

test("duration after a prior video is not a source number", async () => {
  const { p, resolve } = await context();
  assert.equal(resolve({ ...p.data, prompt: "保留刚才的视频10秒" }).prompt, "保留@视频2 10秒");
  p.onUnload();
});

test("a different file with the same project number cannot be sent during a refresh", async () => {
  const { p, h, sent } = await context();
  p.setData({ prompt: "沿用上一轮的视频，人物用@图片4" });
  let finish;
  h.service("chat-model").chatModel = () =>
    new Promise((done) => {
      finish = done;
    });
  const pending = p.send();
  await new Promise(setImmediate);
  const materials = p.data.materials.map((m) => (m.id === "old" ? { ...m, id: "changed" } : m));
  p.setData({ materials, messages: [{ role: "user", files: ["changed"] }] });
  finish({ id: "chat", referenceTypes: ["image"] });
  await pending;
  assert.equal(sent.length, 0);
  assert.ok(p.data.prompt);
  p.onUnload();
});

// What was made in the talk is no file of the user's: the words go to the
// Agent as they are, which attaches it (server core/agent_made.go).
test("words for the video or picture just made are left to the Agent", async () => {
  const { p, resolve, old, sent } = await context();
  const card = (kind, gen = {}) => ({ role: "gen", gen: { kind, status: "succeeded", ...gen } });
  const run = (prompt, messages, attached = []) => resolve({ ...p.data, attached, prompt, messages });
  for (const text of ["给刚才的视频配字幕", "把上一条视频里的女主换成短发", "把刚才的两条视频拼起来", "参考之前的视频的运镜"]) {
    assert.deepEqual({ ...run(text, [old, card("video")]) }, { prompt: text, issue: "" });
  }
  assert.equal(run("让刚才的图片动起来", [old, card("image")]).prompt, "让刚才的图片动起来");
  // The user's own file, when it is the later one or is said to be meant.
  assert.equal(run("给刚才的视频配字幕", [card("video"), old]).prompt, "给@视频2配字幕");
  assert.equal(run("给刚才上传的视频配字幕", [old, card("video")]).prompt, "给@视频2配字幕");
  assert.equal(run("给刚才的视频配字幕", [old, card("video", { status: "failed" })]).prompt, "给@视频2配字幕");
  assert.equal(run("上一轮的@图片2做背景", [old, card("image")]).prompt, "@图片2做背景");
  // A part of a drama is no uploaded video, whatever its number.
  const drama = [old, card("video", { part: 1 }), card("video", { part: 2 })];
  assert.deepEqual({ ...run("第一段视频重拍，第二段视频加字幕", drama) }, { prompt: "第一段视频重拍，第二段视频加字幕", issue: "" });
  // One of the pictures drawn at once, not one sent long before.
  const drawn = [old, card("image", { count: 4 })];
  for (const text of ["换第2张", "把第2张做成视频", "用刚才的第三张图", "第4张动起来"]) assert.deepEqual({ ...run(text, drawn) }, { prompt: text, issue: "" });
  assert.equal(run("把刚才的第2条视频加速", [old, card("video"), card("video")]).prompt, "把刚才的第2条视频加速");
  for (const messages of [[old, card("image")], [...drawn, old]]) assert.equal(run("把第2张做成视频", messages).prompt, "把@图片3做成视频"); // their second file
  // Two made at once are both meant, though the user never sent two.
  const pair = [old, card("image", { count: 2 })];
  assert.deepEqual({ ...run("把上一版的两张图片拼在一起", pair) }, { prompt: "把上一版的两张图片拼在一起", issue: "" });
  assert.equal(run("把上一版的两张图片拼在一起", [old]).issue, "请指明要用的两份素材"); // no plan before, and nothing made: which two?
  // A question edited is read as it stood then: what was made after it is not "刚才的".
  const asked = { role: "user", id: "eu", files: [] }, then = [old, asked, card("video")];
  assert.equal(resolve({ ...p.data, attached: [], prompt: "给刚才的视频配字幕", messages: then, editing: "e" }).prompt, "给@视频2配字幕");
  assert.equal(resolve({ ...p.data, attached: [], prompt: "给刚才的视频配字幕", messages: then }).prompt, "给刚才的视频配字幕");
  p.setData({ messages: [old, card("video")], attached: [], prompt: "把刚才的视频背景换成海边" });
  await p.send();
  assert.equal(sent.at(-1)?.prompt, "把刚才的视频背景换成海边");
  p.onUnload();
});
