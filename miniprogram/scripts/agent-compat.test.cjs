const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const tap = (id) => ({ currentTarget: { dataset: { id } } });
const row = (id, skills = []) => ({
  id, version: 1, data: { title: "测试", skill: "general", skills, assets: [] }, assets: [],
});
const catalog = ["remake", "product", "copy", "poster"].map((id) => ({ id, name: id, output: "视频", examples: [id] }));

test("a 20,000-character plan keeps emoji, literal punctuation and the final reference", () => {
  const { splitReply } = harness({ legacyBuiltins: true }).service("../utils/agent-plan");
  const prompt = '保留文字"[A,]"和{B,}。'.padEnd(19990, "景") + "😀".repeat(6) + "@图片2";
  assert.equal(Array.from(prompt).length, 20000);
  const body = JSON.stringify({ kind: "video", prompt });
  for (const raw of [body, body.slice(0, -1) + ",}"]) {
    const plan = splitReply("```plan\n" + raw + "\n```").plan;
    assert.ok(plan && plan.prompt === prompt, "plan content was changed");
  }
});

test("older JS engines open the picker, parse a plan and renumber references without flatMap or matchAll", () => {
  const h = harness({ legacyBuiltins: true }), p = h.page("agent");
  const { quickStarts, skillState } = h.service("../pages/agent/skills");
  assert.equal(p.data.skillGroups.length, 0);
  assert.equal(skillState(catalog, ["poster"]).examples[0], "poster");
  assert.equal(quickStarts(catalog, [row("p", ["copy"]), row("q", ["poster"])])[0].id, "poster");
  const result = '已使用：生活 Vlog、开头钩子\n好。\n```plan\n{"kind":"video","prompt":"镜头1：@图片2","shots":[{"time":"0-5秒","scene":"窗边"}]}\n```';
  const [, answer] = h.service("../utils/chat").chatMessages([{ id: "j", input: { kind: "chat", prompt: "拍 Vlog" }, status: "succeeded", result }]);
  assert.deepEqual(Array.from(answer.used), ["生活 Vlog", "开头钩子"]);
  const { planPrompt, sentMaterials } = h.service("../pages/agent/plan");
  const files = ["p1", "p2"].map((id) => ({ id, data: { type: "image/png" } }));
  assert.equal(sentMaterials(planPrompt(answer.plan), files).prompt, "镜头1：@图片1");
  assert.equal(h.service("../utils/prompt-length").promptSeconds("做一条12秒的广告片"), 12);
});

test("an unavailable skill does not take up an invisible slot, and an old server cannot falsely confirm a new pin", async () => {
  const h = harness(), p = h.page("agent"), api = h.service("agent");
  const { skillState } = h.service("../pages/agent/skills");
  const pinned = ["douyin", "product", "copy"];
  p.setData({ skills: catalog, session: row("p", pinned), ...skillState(catalog, pinned) });
  assert.equal(p.data.actions.video[0].id, "remake");
  assert.deepEqual(p.data.session.data.skills, pinned);
  api.updateSession = async (id, version, patch) => ({ ...row(id, patch.skills), version: version + 1 });
  await p.toggleSkill(tap("remake"));
  assert.deepEqual(Array.from(p.data.session.data.skills), ["remake"]);
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  api.updateSession = async () => ({ id: "p", data: { skill: "product" } });
  await p.toggleSkill(tap("poster"));
  assert.deepEqual(Array.from(p.data.pinnedSkills, (s) => s.id), ["remake"]);
  assert.match(errors[0], /未保存/);
});

test("late project reads, failed creation, and sign-out do not leak drafts across projects", async () => {
  const h = harness(), p = h.page("agent"), api = h.service("agent");
  const pending = {};
  api.sessionDetail = (id) => new Promise((done) => (pending[id] = done));
  p.setData({ session: row("old"), prompt: "上一项目的描述", skills: catalog });
  const a = p.showSession("first"), b = p.showSession("second");
  pending.second(row("second"));
  await b;
  pending.first(row("first"));
  await a;
  assert.equal(p.data.session.id, "second");
  assert.equal(p.data.prompt, "");
  const file = { id: "x", fresh: true, isImage: true, data: { type: "image/jpeg" } };
  p.setData({ attached: [file], materials: [file], prompt: "保留我" });
  api.createSession = async () => { throw Error("网络中断"); };
  let saves = 0;
  api.updateSession = async () => { saves++; return row("second"); };
  h.api.error = () => {};
  await p.newProject(tap("poster"));
  assert.equal(saves, 0);
  assert.equal(p.data.attached.length, 1);
  assert.equal(p.data.prompt, "保留我");
  api.skills = async () => { throw Error("断网"); };
  await assert.rejects(p.loadSession(), /断网/);
  assert.equal(p.data.session, null);
  assert.equal(p.data.attached.length + p.data.materials.length + p.data.prompt.length, 0);
});

test("late voice text cannot truncate an over-limit draft, mentions count emoji as one character", () => {
  const h = harness(), p = h.page("agent");
  p.setData({ limit: 3, prompt: "不要删除这段" });
  p.voiceText({ detail: { text: "新语音" } });
  assert.equal(p.data.prompt, "不要删除这段");
  p.setData({ prompt: "🎨", limit: 6, attached: [{ id: "p", label: "图片1" }] });
  p.input({ detail: { value: "🎨@", cursor: 3 } });
  p.pickMention({ currentTarget: { dataset: { id: "p" } } });
  assert.equal(p.data.prompt, "🎨@图片1 ");
});
