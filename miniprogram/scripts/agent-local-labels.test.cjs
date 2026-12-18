const { test } = require("node:test");
const assert = require("node:assert/strict");
const { fixture, project, tap } = require("./agent-ux-fixture.cjs");

test("each turn starts at one for all kinds and sends the bound project files", async () => {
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
  assert.deepEqual(labels(), ["图片1", "图片2", "视频1", "音频1"]);
  p.input({ detail: { value: "@", cursor: 1 } });
  assert.deepEqual(
    Array.from(p.data.mentionItems, (m) => m.label),
    labels(),
  );
  p.pickMention(tap({ id: "i19" }));
  assert.equal(p.data.prompt.trim(), "@图片2");
  p.setData({ prompt: "用＠图２替换@视频1里的人，背景参考图片1，配乐@音频1，视频1秒" });
  await p.send();
  assert.deepEqual(Array.from(sent[0].assets), ["i18", "i19", "v9", "a4"]);
  assert.equal(sent[0].prompt, "用@图片19替换@视频9里的人，背景参考图片18，配乐@音频4，视频1秒");
  await join(p, [row("a4"), row("i19"), row("v9")], []);
  assert.deepEqual(labels(), ["音频1", "图片1", "视频1"]);
  assert.equal(p.data.files.i19.label, "图片19");
  p.onUnload();
});
