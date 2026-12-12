const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const skills = ["product", "portrait", "remake", "remove-subtitles"].map((id) => ({ id, name: id }));
const row = (pins) => ({ id: "p", version: 1, data: { skill: "general", skills: pins, assets: [] }, assets: [] });
function fixture(pins) {
  const h = harness({ legacyBuiltins: true }), p = h.page("agent");
  const { skillState } = h.service("../pages/agent/skills");
  p.setData({ skills, session: pins ? row(pins) : null, ...skillState(skills, pins) });
  const input = (value, cursor) => p.input({ detail: { value, cursor } });
  const pick = (id) => p.selectSkill({ currentTarget: { dataset: { id, pin: true } } });
  return { h, p, input, pick };
}

test("slash opens the same single-choice grid before a project exists, and only a pick creates it", async () => {
  const { h, p, input, pick } = fixture();
  const created = [];
  h.service("agent").createSession = async (id) => {
    created.push(id);
    return row([id]);
  };
  p.load = async () => {};
  p.poll = () => {};
  input("/", 1);
  assert.equal(p.data.skillsOpen, true);
  assert.equal(p.data.prompt, "");
  await p.closeSkills();
  assert.equal(p.data.session, null);
  assert.deepEqual(created, []);
  p.setData({ prompt: "拍一组春日写真 " });
  input("拍一组春日写真 ／");
  await pick("portrait");
  assert.deepEqual(created, ["portrait"]);
  assert.equal(p.data.skillsOpen, false);
  assert.equal(p.data.prompt, "拍一组春日写真 ");
  assert.equal(p.data.pinnedSkills[0].id, "portrait");
  assert.equal(h.sent.length, 0);
});

test("the native editor removes only the slash and keeps both sides, emoji and inline images", async () => {
  const { h, p, pick } = fixture(["product"]);
  const editor = h.component("components/prompt-editor");
  const { toDelta, fromDelta } = h.service("../utils/prompt-delta");
  const image = { id: "pic", label: "图片1", mentioned: true, isImage: true, data: { url: "https://fixture.test/i" } };
  const prompt = "🎬 @图片1\n拍一组写真";
  p.setData({ prompt, materials: [image], attached: [image], typing: true });
  let visible, closed = false;
  editor.ctx = { setContents: ({ delta }) => { visible = delta.ops; }, blur: () => { closed = true; } };
  editor.setData({ value: prompt, assets: [image], max: 2000 });
  editor.render();
  editor.triggerEvent = (event, detail) => p[event]({ detail });
  p.selectComponent = (name) => name === "#composer" ? editor : null;
  editor.input({ detail: { delta: { ops: toDelta(prompt.replace("\n", "\n/"), [image]) } } });
  assert.ok(closed && p.data.skillsOpen && !p.data.typing);
  assert.equal(fromDelta(visible, [image]), prompt);
  assert.equal(editor.shown, prompt);
  assert.equal(p.data.attached[0].id, image.id);
  const writes = [];
  h.service("agent").updateSession = async (id, version, patch) => {
    writes.push(Array.from(patch.skills));
    return { ...row(patch.skills), version: version + 1 };
  };
  await pick("portrait");
  assert.deepEqual(writes, [["portrait"]]);
  assert.equal(p.data.prompt, prompt);
  assert.equal(p.data.skillsOpen, false);
});

test("ordinary slash characters, pasted text and unavailable actions remain literal", () => {
  const { p, input } = fixture([]);
  for (const [before, after] of [
    ["https:", "https:/"], ["https:/", "https://"], ["剪辑/项目", "剪辑/项目/"],
    ["9", "9/"], ["2026", "2026／"], ["男", "男/"], ["C:", "C:/"],
    ["", "https://example.org/a"], ["", "/usr/local"], ["", "做海报 /"],
    ["A /B", "A /BC"], ["原稿", "/"], ["", "/portrait"],
  ]) {
    p.setData({ prompt: before });
    input(after, after.length);
    assert.equal(p.data.skillsOpen, false, after);
    assert.equal(p.data.prompt, after);
  }
  p.setData({ prompt: "", busy: true });
  input("/");
  assert.equal(p.data.skillsOpen, false);
  assert.equal(p.data.prompt, "/");
});

test("the @ picker and slash picker stay separate, and tools keep the selected skill", async () => {
  const { p, h, input, pick } = fixture(["portrait"]);
  p.setData({ materials: [{ id: "v", label: "视频1" }] });
  input("＠", 1);
  assert.equal(p.data.mentionOpen, true);
  input("／＠", 1);
  assert.equal(p.data.mentionOpen, false);
  assert.equal(p.data.skillsOpen, true);
  await pick("remove-subtitles");
  assert.equal(h.nav[0].url, "/pages/mix/remove-subtitles");
  assert.equal(p.data.skillsOpen, false);
  assert.equal(p.data.pinnedSkills[0].id, "portrait");
  assert.equal(p.data.prompt, "＠");
});
