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
  wxsList: ["utils/mentions.wxs", "pages/agent/skill-suggestions.wxs", "pages/agent/composer.wxs", "pages/agent/gen-card.wxs"],
});
const ctx = vm.createContext({ window: { __webview_engine_version__: 0.02 } });
const render = vm.runInContext("(function(){" + code + "})()", ctx)("pages/agent/index.wxml");
const nodes = (n) => [n, ...Array.from(n.children || []).flatMap(nodes)];
function buttons(data, handler = "useSkillAction") {
  const tree = render(vm.runInContext("(" + JSON.stringify(data) + ")", ctx));
  return nodes(tree).filter((n) => n.attr?.bindtap === handler)
    .map(({ attr }) => ({ id: attr["data-id"], value: attr["data-value"], kind: attr["data-kind"] }));
}

test("the composer follows the last selected skill through history, attachments, unpinning and a failed save", async () => {
  const h = harness(), p = h.page("agent");
  const { skillState } = h.service("../pages/agent/skills");
  const catalog = [...skills, { id: "knowledge", name: "知识解说", placeholder: "说说要讲的知识点…" }];
  const composer = () => {
    const tree = render(vm.runInContext("(" + JSON.stringify(p.data) + ")", ctx));
    return nodes(tree).find((n) => n.attr?.id === "composer").attr;
  };
  p.setData({ ready: true, projectsReady: true, skills: catalog, session: row([]), ...skillState(catalog),
    messages: [{ id: "a", role: "assistant", text: "之前的回复", lines: [] }] });
  const api = h.service("agent");
  api.updateSession = async (id, version, patch) => ({ ...row(patch.skills), version: version + 1 });
  const toggle = (id) => p.toggleSkill(event({ id }));
  assert.equal(composer().placeholder, "继续说说要怎么改…");
  await toggle("knowledge");
  assert.equal(composer().placeholder, "讲哪个知识点，给谁听？");
  p.setData({ attached: [image] });
  assert.equal(composer().placeholder, "讲哪个知识点，给谁听？");
  await toggle("remake");
  assert.match(composer().placeholder, /视频|链接/);
  p.setData({ attached: [image, video] });
  assert.match(composer().placeholder, /替换主体/);
  await toggle("remake");
  assert.equal(composer().placeholder, "说说想怎么用这些素材");
  await toggle("knowledge");
  assert.equal(composer().placeholder, "讲哪个知识点，给谁听？");
  p.setData({ prompt: "给孩子讲彩虹怎么形成" });
  api.updateSession = async () => { throw Error("网络中断"); };
  h.api.error = () => {};
  await toggle("product");
  assert.equal(composer().value, "给孩子讲彩虹怎么形成");
  assert.equal(composer().placeholder, "讲哪个知识点，给谁听？");
});

test("choosing a skill closes the grid, replaces the old opener and preserves written drafts", async () => {
  const h = harness(), p = h.page("agent");
  const { skillState } = h.service("../pages/agent/skills");
  const saves = [];
  h.service("agent").updateSession = async (id, version, patch) => {
    saves.push(Array.from(patch.skills));
    return { ...row(patch.skills), version: version + 1 };
  };
  p.setData({ skills, session: row(["product"]), ...skillState(skills, ["product"]), prompt: "帮我介绍" });
  const pick = async (id) => {
    p.openSkills();
    const done = p.selectSkill(event({ id, pin: true }));
    assert.equal(p.data.skillsOpen, false);
    await done;
    return Array.from(p.data.pinnedSkills, (s) => s.id);
  };
  assert.deepEqual(await pick("portrait"), ["portrait"]);
  assert.equal(p.data.prompt, "");
  p.setData({ prompt: "我自己写的草稿" });
  assert.deepEqual(await pick("store"), ["store"]);
  assert.deepEqual(await pick("store"), []);
  assert.equal(p.data.prompt, "我自己写的草稿");
  assert.deepEqual(saves, [["portrait"], ["store"], []]);
});

test("input guidance adapts to the material type, link capability and confirmed subject mapping", () => {
  const h = harness(), p = h.page("agent");
  const { skillState } = h.service("../pages/agent/skills");
  const catalog = [
    { id: "product", name: "商品带货视频", placeholder: "说说商品和卖点…" },
    { id: "remake", name: "一键复刻", link: false },
    { id: "review", name: "提示词诊断", placeholder: "粘贴要检查的提示词…" },
  ];
  const hint = (pins, attached) => {
    p.setData({ ready: true, session: row(pins), ...skillState(catalog, pins), attached });
    const tree = render(vm.runInContext("(" + JSON.stringify(p.data) + ")", ctx));
    return nodes(tree).find((n) => n.attr?.id === "composer").attr.placeholder;
  };
  assert.equal(hint(["product"], [video]), "先加商品图，再说卖点");
  assert.equal(hint(["product"], [image]), "说说商品和卖点…");
  assert.equal(hint(["product", "review"], [image]), "说说商品和卖点…");
  assert.equal(hint(["review"], [image]), "说说想怎么用这些素材");
  assert.equal(hint(["remake"], []), "请先添加视频");
  assert.match(hint(["remake"], [image, video]), /一键复刻/);
  assert.equal(hint([], [image]), "说说想怎么用这些素材");
});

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

test("the original four home cards keep their order after a project, with all skills in the picker", async () => {
  const h = harness(), p = h.page("agent");
  const { skillState } = h.service("../pages/agent/skills");
  const catalog = [...skills, { id: "image", name: "图片创作" }, skills[0]];
  const projects = [row(["hook", "missing", "poster"]), row(["poster", "store"])];
  p.setData({ skills: catalog, ...skillState(catalog), projects, session: projects[0], ready: true, projectsReady: true });
  assert.deepEqual(buttons(p.data, "newProject"), []);
  assert.deepEqual(buttons(p.data, "addMaterial").map((o) => o.kind), ["image", "video"]);
  p.load = async () => {};
  await p.startOver();
  assert.deepEqual(buttons(p.data, "newProject").map((o) => o.id), ["product", "store", "image", "general"]);
  assert.deepEqual(buttons(p.data, "addMaterial"), []);
  assert.deepEqual(buttons(p.data, "selectSkill"), []);
  p.input({ detail: { value: "/", cursor: 1 } });
  assert.ok(buttons(p.data, "selectSkill").some((o) => o.id === "remake"));
});

test("first visit renders the original welcome, card captions, photos and single-line prompt", async () => {
  const h = harness(), p = h.page("agent");
  const catalog = [...skills, { id: "image", name: "图片创作" }];
  h.service("request").request = async (path) => path === "/agent/skills" ? catalog : [];
  const art = { product: "p.jpg", store: "s.jpg", image: "i.jpg", general: "g.jpg" };
  p.setData({ ready: true, art, priceHint: "每轮最多约 0.35 积分" });
  await p.loadSession();
  const tree = nodes(render(vm.runInContext("(" + JSON.stringify(p.data) + ")", ctx)));
  const byClass = (name) => tree.filter((n) => n.attr?.class === name);
  assert.equal(byClass("headline")[0].children.join(""), "选一个开始创作");
  assert.deepEqual(byClass("starter-hint").map((n) => n.children.join("")), [
    "上传商品图，生成带剧情的种草视频", "门头、环境、菜品照片编排成探店短片",
    "海报、主图、场景图，可带参考图", "说说想法，一起策划视频或图片",
  ]);
  assert.deepEqual(byClass("starter-photo").map((n) => n.attr.src), Object.values(art));
  assert.equal(byClass("bar-note")[0].children.join(""), p.data.priceHint);
  const composer = tree.find((n) => n.attr?.id === "composer").attr;
  assert.equal(composer.placeholder, "说说你的创作想法…");
  assert.equal(composer.hint, "");
  p.openProjects();
  assert.ok(buttons(p.data, "selectSkill").some((o) => o.id === "portrait"));
  p.closeProjects();
  p.load = async () => {};
  p.poll = () => {};
  h.service("agent").createSession = async (skill) => ({
    id: "new-" + skill, version: 1, data: { skill, title: skill, assets: [] },
  });
  for (const { id } of buttons(p.data, "newProject")) {
    await p.newProject(event({ id }));
    assert.equal(p.data.session.data.skill, id);
    assert.deepEqual(buttons(p.data, "newProject"), []);
    assert.deepEqual(Array.from(p.data.pinnedSkills, (s) => s.id), id === "general" ? [] : [id]);
    await p.startOver();
    assert.equal(buttons(p.data, "newProject").length, 4);
  }
  p.onUnload();
});

test("reopening Agent respects the selected project, falls back to the latest, and remembers New", async () => {
  const h = harness(), p = h.page("agent"), api = h.service("agent");
  await h.api.signIn();
  const { remember } = h.service("../pages/agent/remember");
  const list = ["latest", "selected"].map((id) => ({ ...row(["store"]), id }));
  api.skills = async () => [...skills, { id: "image", name: "图片创作" }];
  api.sessions = async () => list;
  api.sessionDetail = async (id) => list.find((s) => s.id === id);
  p.setData({ ready: true });
  for (const [saved, wanted] of [["selected", "selected"], ["deleted", "latest"], ["new", null]]) {
    remember(saved);
    await p.loadSession();
    assert.equal(p.data.session?.id || null, wanted);
    assert.equal(buttons(p.data, "newProject").length, wanted ? 0 : 4);
  }
  p.onUnload();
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
  assert.deepEqual(show([video], skillState(skills, ["store", "hook", "teardown"])), ["teardown", "remake", "remix"]);
  assert.deepEqual(show([], { prompt: link }), ["remake", "teardown"]);
  assert.deepEqual(show([], { prompt: "https://www.douyin.com/user/example" }), []);
  assert.deepEqual(show([], { prompt: link, ...skillState(skills.map((s) => ({ ...s, link: false }))) }), []);
  assert.deepEqual(show([image], { prompt: "帮我介绍", ...skillState(skills, ["product"]) })[0], "product");
  // 字幕 or sound asked of a video: its one-tap tools, where they are open.
  const tools = [...skills, { id: "subtitles", name: "AI 字幕" }];
  for (const prompt of ["帮我配个音", "加上字幕", "换个背景音乐"]) {
    assert.deepEqual(show([video], { prompt, ...skillState(tools) }), ["post"], prompt);
    assert.deepEqual(show([video], { prompt, ...skillState(skills) }), [], "not open here");
    assert.deepEqual(show([image], { prompt, ...skillState(tools) }), []);
  }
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

test("the remake shortcut opens the shared tool without changing the selected chat skill", async () => {
  const h = harness(), p = h.page("agent");
  const { skillState } = h.service("../pages/agent/skills");
  p.setData({ skills, ...skillState(skills, ["product"]), session: row(["product"]), attached: [image, video] });
  const [face] = buttons(p.data);
  assert.equal(face.id, "remake");
  await p.useSkillAction(event(face));
  assert.match(h.nav[0].url, /^\/pages\/remake\/index\?entry=/);
  assert.equal(p.data.pinnedOn.product, true);
  assert.equal(p.data.attached.length, 2);
  assert.equal(h.sent.length, 0);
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
