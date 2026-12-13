const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

function fixture() {
  const h = harness({ legacyBuiltins: true });
  const agent = h.page("agent");
  const materials = h.service("../pages/agent/materials").materialLabels(
    ["old", "chosen"].map((id) => ({ id, isImage: true, data: { type: "image/png", url: "/m/" + id } })),
  );
  const plan = { kind: "video", ratio: "9:16", resolution: "720p", duration: 15, prompt: "用@图片2", shots: [] };
  agent.setData({ session: { id: "project" }, materials, messages: [{ plan }] });
  h.wx.navigateTo = () => {};
  agent.use({ currentTarget: { dataset: { index: 0 } } });
  const editor = h.page("create");
  editor.restoreAssets = (ids) => editor.setData({ assets: materials.filter((m) => ids.includes(m.id)) });
  editor.loadModels = async () => {};
  const input = () => h.service("../pages/create/input").creationInput(editor.data, { modes: ["omni_ref"] });
  return { h, editor, input };
}

test("Agent fine-tuning carries the confirmed text, parameters and real file ID to the original project", () => {
  const { h, editor, input } = fixture();
  assert.equal(h.storage.get("edit-draft").sessionId, "project");
  editor.onShow();
  assert.equal(editor.data.prompt, "用@图片1");
  editor.input({ detail: { value: "保留@图片1 的服装" } });
  editor.setData({ duration: 10, ratio: "16:9", resolution: "1080p" });
  const edited = input();
  assert.equal(edited.sessionId, "project");
  assert.deepEqual(Array.from(edited.assets), ["chosen"]);
  assert.equal(edited.prompt, "保留@图片1 的服装");
  assert.deepEqual([edited.duration, edited.ratio, edited.resolution], [10, "16:9", "1080p"]);
  editor.input({ detail: { value: "" } });
  assert.equal(input().sessionId, undefined);
  editor.onUnload();
});

test("old standalone drafts and switching medium cannot inherit an Agent session", () => {
  const { h, editor, input } = fixture();
  editor.onShow();
  editor.mode({ currentTarget: { dataset: { kind: "image" } } });
  assert.equal(input().sessionId, undefined);
  h.storage.set("edit-draft", { kind: "video", prompt: "旧版文字", assets: [], ratio: "9:16" });
  editor.onShow();
  assert.equal(input().sessionId, undefined);
  assert.equal(input().prompt, "旧版文字");
  editor.onUnload();
});
