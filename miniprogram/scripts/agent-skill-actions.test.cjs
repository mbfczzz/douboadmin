const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const { wxmlToJs } = require("miniprogram-compiler");
const { harness } = require("./harness.cjs");

const skills = ["general", "remake", "remix", "teardown", "portrait", "product", "poster", "store", "hook"].map((id) => ({
  id, name: id, link: ["remake", "teardown"].includes(id), output: id === "hook" ? "辅助" : "视频",
  starter: id === "product" ? "帮我介绍" : "",
}));
const row = (skills) => ({ id: "p", version: 1, data: { skills, skill: "general", assets: [] }, assets: [] });
const video = { id: "v", isVideo: true, data: {} }, image = { id: "i", isImage: true, data: {} };
const link = "https://v.douyin.com/example/";
const event = (dataset) => ({ currentTarget: { dataset } });

// Render with the page's real include scope and the compiler's WXS runtime.
const parts = "pages/agent/parts/";
const code = wxmlToJs(process.cwd(), {
  wxmlList: ["pages/agent/index.wxml", "utils/prompt-text.wxml", ...fs.readdirSync(parts).filter((n) => n.endsWith(".wxml")).map((n) => parts + n)],
  wxsList: ["utils/mentions.wxs", "pages/agent/skill-suggestions.wxs", "pages/agent/composer.wxs"],
});
const ctx = vm.createContext({ window: { __webview_engine_version__: 0.02 } });
const render = vm.runInContext("(function(){" + code + "})()", ctx)("pages/agent/index.wxml");
const nodes = (n) => [n, ...Array.from(n.children || []).flatMap(nodes)];
function buttons(data, handler = "useSkillAction") {
  const tree = render(vm.runInContext("(" + JSON.stringify(data) + ")", ctx));
  return nodes(tree).filter((n) => n.attr?.bindtap === handler)
    .map(({ attr }) => ({ id: attr["data-id"], value: attr["data-value"], kind: attr["data-kind"] }));
}

test("small screens cap visible lines and the compiled counter agrees with the Unicode input limit", () => {
  const h = harness(), p = h.page("agent");
  for (const height of [568, 844]) {
    h.wx.getWindowInfo = () => ({ windowWidth: 390, windowHeight: height, statusBarHeight: 44 });
    p.onResize();
    p.setData({ ready: true, projectsReady: true, limit: 6, prompt: "你好😸😊🎞字", current: { name: "豆包" } });
    const tree = nodes(render(vm.runInContext("(" + JSON.stringify(p.data) + ")", ctx)));
    const counter = tree.find((n) => n.attr?.class === "bar-note full");
    assert.equal(counter?.children.join(""), "6/6");
    assert.equal(tree.find((n) => n.attr?.id === "composer")?.attr.grow, height === 568 ? 3 : 5);
  }
});

test("home opens four available skills with recent projects first, without auxiliary or duplicate entries", async () => {
  const h = harness(), p = h.page("agent");
  const { quickStarts, skillState } = h.service("../pages/agent/skills");
  const ids = (rows) => Array.from(quickStarts(skills, rows), (s) => s.id);
  assert.deepEqual(ids([]), ["remake", "teardown", "product", "portrait"]);
  const projects = [row(["hook", "missing", "poster"]), row(["poster", "store"])];
  p.setData({ skills, ...skillState(skills), projects, ready: true, projectsReady: true });
  await p.showSession("");
  assert.deepEqual(buttons(p.data, "newProject").map((o) => o.id), ["poster", "store", "remake", "teardown"]);
  assert.deepEqual(buttons(p.data, "addMaterial").map((o) => o.kind), ["image", "video"]);
});

test("the composer suggests relevant actions only, respecting the catalog, pin limit, voice and draft", () => {
  const h = harness(), p = h.page("agent");
  const { skillState } = h.service("../pages/agent/skills");
  const show = (attached, patch = {}) => buttons({ ...p.data, ...skillState(skills), attached, ...patch }).map((o) => o.id);
  assert.deepEqual(show([video]), ["remake", "teardown", "remix"]);
  assert.deepEqual(show([image]), ["portrait", "poster", "product"]);
  assert.deepEqual(show([image, video]), ["remake", "teardown", "remix"]);
  assert.deepEqual(show([image, image, video]), ["remake", "teardown", "remix"]);
  assert.deepEqual(show([{ isAudio: true, data: {} }]), []);
  assert.deepEqual(show([video], { voiceBusy: true }), []);
  assert.deepEqual(show([video], { prompt: "我已经写好了" }), []);
  assert.deepEqual(show([video], skillState(skills, ["store", "teardown", "hook"])), ["teardown"]);
  assert.deepEqual(show([], { prompt: link }), ["remake", "teardown"]);
  assert.deepEqual(show([], { prompt: "https://www.douyin.com/user/example" }), []);
  assert.deepEqual(show([], { prompt: link, ...skillState(skills.map((s) => ({ ...s, link: false }))) }), []);
  assert.deepEqual(show([image], { prompt: "帮我介绍", ...skillState(skills, ["product"]) })[0], "product");
});

test("remake guides ask for the missing reference, with either a pasted link or a video", () => {
  const h = harness(), p = h.page("agent");
  const state = h.service("../pages/agent/skills").skillState(skills, ["remake"]);
  const uploads = (attached, prompt = "") => buttons({
    ...p.data, ...state, ready: true, session: row(["remake"]), attached, prompt,
  }, "addMaterial").map((b) => b.kind);
  assert.deepEqual(uploads([]), ["video", "image", "video"]);
  assert.deepEqual(uploads([image]), ["video", "image", "video"]);
  assert.deepEqual(uploads([video]), ["image", "video"]);
  assert.deepEqual(uploads([], link), uploads([video]));
  assert.deepEqual(uploads([image], link), ["image", "video"]);
});

test("a link shortcut creates one project and keeps the instruction, without importing or sending", async () => {
  const h = harness(), p = h.page("agent");
  await h.api.signIn();
  const calls = [];
  h.wx.request = (o) => {
    calls.push(o.method + " " + o.url.split("/api")[1]);
    o.success({ statusCode: 201, data: row([o.data.skill]) });
  };
  p.load = async () => {};
  p.poll = () => {};
  p.setData({ skills, ...h.service("../pages/agent/skills").skillState(skills), prompt: link + " 只拆前两秒" });
  const tap = event(buttons(p.data)[1]);
  await Promise.all([p.useSkillAction(tap), p.useSkillAction(tap)]);
  assert.deepEqual(calls, ["POST /agent/sessions"]);
  assert.equal(p.data.linkSkill, true);
  assert.equal(p.data.prompt, link + "\n只拆前两秒\n" + tap.currentTarget.dataset.value);
  assert.deepEqual(buttons(p.data), []);
});

test("the subject picker waits for a successful pin, keeps attachments and respects typing during a save", async () => {
  const h = harness(), p = h.page("agent");
  await h.api.signIn();
  const { skillState } = h.service("../pages/agent/skills");
  p.setData({ skills, ...skillState(skills), session: row([]), attached: [image, video] });
  const [face] = buttons(p.data);
  assert.equal(face.id, "remake");
  assert.equal(face.value, "", "no guessed character");
  h.api.error = () => {};
  h.wx.request = (o) => o.success({ statusCode: 400, data: { error: "保存失败" } });
  await p.useSkillAction(event(face));
  assert.equal(p.data.prompt, "");
  assert.equal(p.data.pinnedSkills.length, 0);
  h.wx.request = (o) => o.success({ statusCode: 200, data: { ...row(o.data.skills), version: 2 } });
  const saving = p.useSkillAction(event(face));
  p.setData({ prompt: "换成我的商品" });
  await saving;
  assert.equal(p.data.prompt, "换成我的商品");
  p.setData({ prompt: "" });
  await p.useSkillAction(event(face));
  assert.equal(p.data.remakeOpen, true);
  assert.equal(p.data.prompt, "");
  assert.equal(p.data.pinnedOn.remake, true);
  assert.equal(p.data.attached.length, 2);
});

test("returning from the album cannot discard the first upload with an older project list", async () => {
  const h = harness(), p = h.page("agent");
  await h.api.signIn();
  let finish;
  const waiting = new Promise((resolve) => { finish = resolve; });
  const service = h.service("../services/agent");
  service.sessions = () => waiting;
  service.skills = async () => skills;
  service.createSession = async () => row([]);
  service.updateSession = async (id, version, patch) => ({ ...row([]), version: 2, data: { ...row([]).data, ...patch } });
  p.load = async () => {};
  p.setData({ skills, ...h.service("../pages/agent/skills").skillState(skills) });
  const showing = p.loadSession();
  await h.service("../pages/agent/materials").join(p, [video], []);
  finish([]);
  await showing;
  assert.equal(p.data.session?.id, "p");
  assert.equal(p.data.attached[0]?.id, video.id);
  assert.equal(buttons(p.data)[0]?.id, "remake");
});
