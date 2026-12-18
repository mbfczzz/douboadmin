const { test } = require("node:test");
const assert = require("node:assert/strict");
const { fixture, project, tap } = require("./agent-ux-fixture.cjs");

test("uploads, mentions and sent messages use the same project numbers", async () => {
  const { p, h, api } = await fixture();
  const { join, materialData } = h.service("../pages/agent/materials");
  const { editorAsset } = h.service("../utils/editor-assets");
  const row = (id) =>
    editorAsset({
      id,
      data: { url: "/" + id, type: { i: "image/jpeg", v: "video/mp4", a: "audio/mpeg" }[id[0]], size: 100 },
    });
  const previous = (prefix, n) => Array.from({ length: n }, (_, i) => row(prefix + (i + 1)));
  const files = [...previous("i", 17), ...previous("v", 8), ...previous("a", 3)];
  p.setData({ ...materialData(files), session: project("A", files), messages: [], model: "chat" });
  api.updateSession = async (id, v, patch) => ({ ...project(id, patch.assets.map(row)), version: v + 1 });
  const sent = [];
  h.service("chat-model").chatModel = async () => ({ id: "chat", referenceTypes: ["image"] });
  h.api.submitInput = async (input) => {
    sent.push(input);
    return { id: "job", input, status: "succeeded", result: "收到" };
  };
  p.refreshChatPrice = p.priceLatest = p.poll = () => {};
  p.load = async () => {};
  const labels = () => Array.from(p.data.attached, (m) => m.label);
  await join(p, [row("i18"), row("i19")], []);
  await join(p, [row("v9"), row("a4")], []);
  assert.deepEqual(labels(), ["图片18", "图片19", "视频9", "音频4"]);
  p.input({ detail: { value: "@", cursor: 1 } });
  assert.deepEqual(
    Array.from(p.data.mentionItems, (m) => m.label),
    labels(),
  );
  p.pickMention(tap({ id: "i19" }));
  assert.equal(p.data.prompt.trim(), "@图片19");
  p.setData({ prompt: "用＠图１９替换@视频9里的人，背景参考图片18，配乐@音频4，视频1秒" });
  await p.send();
  assert.deepEqual(Array.from(sent[0].assets), ["i18", "i19", "v9", "a4"]);
  assert.equal(sent[0].prompt, "用@图片19替换@视频9里的人，背景参考图片18，配乐@音频4，视频1秒");
  await join(p, [row("a4"), row("i19"), row("v9")], []);
  assert.deepEqual(labels(), ["音频4", "图片19", "视频9"]);
  assert.equal(p.data.files.i19.label, "图片19");
  p.onUnload();
});

test("图片5 and 视频4 stay identical in the tray, picker, old draft and sent text", async () => {
  const { p, h } = await fixture();
  const { materialData, draftFor } = h.service("../pages/agent/materials");
  const { sendText } = h.service("../pages/agent/mention");
  const files = Array.from({ length: 9 }, (_, i) => ({
    id: String(i), isImage: i < 5, isVideo: i >= 5, data: { type: i < 5 ? "image/jpeg" : "video/mp4" },
  }));
  const data = materialData(files);
  const attached = [data.materials[4], data.materials[8]];
  const draft = draftFor([], data.materials, attached);
  p.setData({ ...data, ...draft, prompt: "" });
  assert.deepEqual(Array.from(p.data.attached, f => f.label), ["图片5", "视频4"]);
  p.input({detail: {value:"@",cursor:1}});
  assert.deepEqual(Array.from(p.data.mentionItems, f => f.label), ["图片5", "视频4"]);
  const text = "我需要将@视频4中的人物替换为@图片5";
  const old = [{id:"4",label:"图片1"},{id:"8",label:"视频1"}];
  assert.equal(draftFor(old, data.materials, old, "我需要将@视频1中的人物替换为@图片1").prompt, text);
  const mixed = draftFor(old, data.materials, old, "项目图片1作背景，主角用@图片1");
  assert.equal(mixed.prompt, "项目图片1作背景，主角用@图片5");
  assert.equal(sendText({...p.data, prompt:text}), text);
  assert.equal(sendText({...p.data, prompt:"我需要将第一段视频中的人物替换为第一张图"}), text);
  p.onUnload();
});

test("recent uploads follow their IDs when a project number is reused after deletion", async () => {
  const { p, h } = await fixture();
  const { materialData, draftFor } = h.service("../pages/agent/materials");
  const { resolvePrompt } = h.service("../pages/agent/context-refs");
  const files = ["a","b","c","d","e","f"].map(id => ({ id, isImage:true, data:{type:"image/jpeg"} }));
  const before = materialData(files).materials.slice(3);
  const data = materialData(files.filter(f => f.id !== "d"));
  const draft = draftFor(before, data.materials, before.slice(1),
    "主角用刚才上传的@图片5，背景用刚才上传的第三张图，上一轮@图片2不变");
  const sent = resolvePrompt({ ...data, ...draft, messages:[{role:"user",files:["b"]}] });
  assert.equal(sent.issue, "");
  assert.equal(sent.prompt,"主角用@图片4，背景用@图片5，@图片2不变");
  assert.deepEqual(Array.from(draft.attached, f => [f.id,f.label]), [["e","图片4"],["f","图片5"]]);
  p.onUnload();
});
