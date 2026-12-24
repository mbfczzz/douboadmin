const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const json = (v) => JSON.parse(JSON.stringify(v));
const all = [
  { id: "general", category: "通用", output: "视频或图片", name: "自由创作", icon: "chat", examples: ["想法"] },
  { id: "remake", category: "复刻同款", output: "视频", name: "一键复刻", icon: "refresh", link: true, usage: "粘贴抖音分享链接", placeholder: "粘贴抖音链接…", followUps: ["只换脸"], examples: ["复刻这个"] },
  { id: "teardown", category: "拆解分析", output: "文字", name: "拆解反推", icon: "scan", link: true },
  { id: "douyin", category: "拆解分析", output: "文字", name: "账号拆解", icon: "chart-bar" },
  { id: "optimize", category: "文案提示词", output: "文字", name: "提示词优化", icon: "edit", usage: "粘贴提示词", followUps: ["更细一点"] },
  { id: "review", category: "文案提示词", output: "文字", name: "提示词诊断", icon: "check-circle" },
  { id: "copy", category: "文案提示词", output: "文字", name: "发布文案", icon: "chat-message" },
  { id: "thrifty", category: "辅助加工", name: "省积分" },
  { id: "hook", category: "辅助加工", name: "开头钩子" },
  { id: "variants", category: "辅助加工", name: "多版裂变" },
  { id: "remix", category: "复刻同款", name: "二创改编" },
];
const session = (data) => ({ id: "s1", version: 1, data: { title: "项目", skill: "general", assets: [], ...data }, assets: [] });

test("skill photographs stay bound by ID when categories are filtered or reordered", () => {
  const { readFileSync } = require("node:fs");
  const { skillFrames } = harness().page("agent").data;
  const cells = Object.values(skillFrames);
  assert.equal(new Set(cells).size, 25);
  assert.equal(skillFrames.remake, "left:-210%;top:-210%");
  assert.equal(skillFrames.variants, "left:-418%;top:-418%");
  assert.ok(readFileSync("pages/agent/skill-frames.jpg").length < 82 * 1024);
});

test("each published skill and post-production tool has its own local studio illustration", () => {
  const { readFileSync, statSync } = require("node:fs");
  const { skillIcons } = harness().page("agent").data;
  const source = (file) => readFileSync("../server/internal/" + file, "utf8");
  const idList = (s) => Array.from(s.matchAll(/\{?ID: "([a-z-]+)"/g), (m) => m[1]);
  const ids = new Set([
    ...idList(source("core/agent_skill_list.go")),
    /const FilmSkill = "([a-z]+)"/.exec(source("core/agent_film.go"))[1],
    ...idList(source("api/mix_subtitles.go")),
    ...Array.from(source("api/mix_sound.go").matchAll(/add\("([a-z]+)"/g), (m) => "sound-" + m[1]),
  ]);
  assert.deepEqual(Object.keys(skillIcons).sort(), Array.from(ids).sort());
  assert.equal(new Set(Object.values(skillIcons).map((i) => i.crop)).size, ids.size);
  assert.equal(skillIcons.remake.crop, "left:-300%;top:-200%");
  assert.equal(skillIcons["remove-subtitles"].crop, "left:-200%;top:-300%");
  assert.equal(skillIcons["sound-separate"].crop, "left:-200%;top:-400%");
  assert.ok(statSync("pages/agent/skill-studio.jpg").size < 60 * 1024);
});

test("pinned skills and what the page shows for them", () => {
  const { skillState, pinnedOf } = harness().service("../pages/agent/skills");
  assert.deepEqual(json([pinnedOf(session({ skill: "store" })), pinnedOf(session({})), pinnedOf(session({ skill: "store", skills: [] })), pinnedOf(null)]), [["store"], [], [], []]);
  const s = skillState(all, ["remake", "optimize", "nope"]);
  assert.deepEqual(json(s.skillGroups.map((g) => [g.name, g.items.map((s) => s.id)])), [
    ["视频创作", ["general"]], ["复刻与拆解", ["remake", "teardown", "remix"]],
  ]);
  assert.deepEqual(json([s.pinnedSkills.map((k) => k.id), s.pinnedOn, s.linkSkill, s.followUps, s.examples, s.skillPlaceholder]), [["remake"], { remake: true }, true, ["只换脸"], ["复刻这个"], "粘贴抖音链接…"]);
  assert.deepEqual(json(skillState(all, []).examples), ["想法"], "none pinned: 自由创作's");
});

test("new projects, quick starts and slash picker exclude retired IDs and entire copywriting categories", async () => {
  const h = harness(), page = h.page("agent");
  const catalog = [...all, { id: "extra", category: "辅助加工" }, { id: "another", category: "文案提示词" }];
  h.service("request").request = async () => catalog;
  await page.loadSession();
  const keep = ["general", "remake", "teardown", "remix"];
  assert.deepEqual(json(page.data.skills.map(s => s.id)), keep);
  const { skillState, quickStarts } = h.service("../pages/agent/skills");
  const old = all.filter(s => !keep.includes(s.id)).map(s => ({ id: s.id, name: s.name }));
  assert.deepEqual(json(quickStarts([...old, ...catalog]).map(s => s.id)), ["general"]);
  for (const { id } of old) {
    const state = skillState([...old, ...catalog], [id]);
    assert.equal(state.pinnedSkills.length, 0);
    assert.equal(state.skillPlaceholder, "");
    assert.deepEqual(json(state.examples), ["想法"]);
  }
  page.input({ detail: { value: "/", cursor: 1 } });
  assert.equal(page.data.skillsOpen, true);
  assert.deepEqual(json(page.data.skillGroups.flatMap(g => g.items.map(s => s.id))), keep);
});

test("one tap selects a skill in the sheet or starts a project outside it", () => {
  const page = harness().page("agent");
  page.setData({ skills: all, session: session({}) });
  page.openSkills();
  const actions = [];
  page.newProject = (e) => actions.push("new " + e.currentTarget.dataset.id);
  page.toggleSkill = async (e) => actions.push("pin " + e.currentTarget.dataset.id);
  const choose = (pin) => page.selectSkill({ currentTarget: { dataset: { id: "teardown", pin } } });
  choose(true);
  assert.equal(page.data.skillsOpen, false);
  choose(true); // late tap as the popup closes
  choose(false);
  assert.deepEqual(actions, ["pin teardown", "new teardown"]);
});

test("all available skills appear once in open groups, across selections and tool types", () => {
  const { wxmlToJs } = require("miniprogram-compiler");
  const vm = require("node:vm");
  const h = harness(), page = h.page("agent");
  const { skillState } = h.service("../pages/agent/skills");
  const catalog = [...all,
    { id: "store", category: "带货转化", name: "探店视频" },
    { id: "image", category: "图片设计", name: "图片创作" },
    { id: "subtitles", category: "视频后期", name: "视频配字幕" },
    { id: "remove-subtitles", category: "视频后期", name: "视频去字幕" },
    { id: "sound-music", category: "视频后期", name: "背景音乐" },
  ];
  const skills = ["remake", "image", "copy"];
  const code = wxmlToJs(process.cwd(), {
    wxmlList: ["skills", "skill-list", "skill-icon"].map((name) => "pages/agent/parts/" + name + ".wxml"), wxsList: [],
  });
  const gwx = vm.runInNewContext("(function(){" + code + "})()", { window: { __webview_engine_version__: 0.02 } });
  const render = gwx("pages/agent/parts/skills.wxml");
  const nodes = (node) => [node, ...Array.from(node.children || []).flatMap(nodes)];
  page.setData({ skills: catalog, session: session({ skills }), ...skillState(catalog, skills) });
  page.openSkills();
  const tree = nodes(render(page.data));
  const headers = tree.filter((n) => n.attr?.class === "category-title");
  assert.deepEqual(headers.map((n) => n.children[0]), [
    "视频创作", "带货与广告", "图片设计", "复刻与拆解", "视频后期",
  ]);
  const options = tree.filter((n) => n.attr?.bindtap === "selectSkill").map((n) => n.attr);
  assert.equal(tree.filter((n) => n.attr?.class === "option-check").length, 1);
  for (const node of tree.filter((n) => n.attr?.bindtap === "selectSkill")) {
    const art = page.data.skillIcons[node.attr["data-id"]];
    const icon = nodes(node).find((n) => n.attr?.class === "skill-sprite");
    assert.equal(icon.attr.style, art.crop);
    assert.equal(node.attr.style, "--skill-light:" + art.light);
  }
  const ids = (items) => items.map((a) => a["data-id"]).sort();
  assert.deepEqual(ids(options), ["general", "remake", "teardown", "remix", "store", "image", "subtitles", "remove-subtitles", "sound-music"].sort());
  assert.ok(options.every((a) => a["data-pin"] === true));
  assert.deepEqual(ids(options.filter((a) => a.class.endsWith(" on"))), ["image"]);
  assert.deepEqual(ids(options.filter((a) => a.ariaRole === "radio" && a.ariaChecked)), ["image"]);
  assert.deepEqual(ids(options.filter((a) => a.ariaRole === "button")), ["remake", "remove-subtitles", "sound-music", "subtitles"]);
  assert.deepEqual(tree.filter((n) => n.attr?.bindtap && n.attr.bindtap !== "selectSkill").map((n) => n.attr.bindtap), ["closeSkills"]);
  assert.deepEqual(json(page.data.session.data.skills), skills);
  page.setData(skillState([{ id: "future", name: "新技能", icon: "edit" }]));
  const fallback = nodes(render(page.data)).find((n) => n.attr?.bindtap === "selectSkill");
  assert.ok(nodes(fallback).some((n) => n.tag === "wx-t-icon" && n.attr.name === "edit"));
  page.closeSkills();
  assert.equal(nodes(render(page.data)).filter((n) => n.attr?.bindtap === "selectSkill").length, 0);
});

test("empty categories are omitted and new or legacy skills stay reachable", () => {
  const { skillState } = harness().service("../pages/agent/skills");
  const catalog = [{ id: "old", name: "自由创作" }, { id: "new", name: "新技能", category: "新分类" }];
  const groups = skillState(catalog).skillGroups;
  assert.deepEqual(json(groups.map((g) => [g.name, g.items[0].id])), [["通用", "old"], ["新分类", "new"]]);
});

test("rapid selections replace one another, tapping again clears and failed changes roll back", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const puts = [];
  let fail = false;
  h.wx.request = (o) => {
    if (o.method === "PUT") {
      puts.push(o.data.skills);
      if (fail) return o.success({ statusCode: 400, data: { error: "技能不可用" } });
      const reply = { statusCode: 200, data: { id: "s1", version: 1 + puts.length, data: { title: "项目", skill: "general", skills: o.data.skills, assets: [] } } };
      return setTimeout(() => o.success(reply), 5);
    }
    o.success({ statusCode: 200, data: { items: [], total: 0 } });
  };
  const { skillState } = h.service("../pages/agent/skills");
  page.setData({ skills: all, session: session({}), ...skillState(all, []) });
  const tap = (id) => page.toggleSkill({ currentTarget: { dataset: { id } } });
  tap("remake");
  tap("teardown");
  const saving = tap("remix");
  assert.deepEqual(json(page.data.pinnedSkills.map((k) => k.id)), ["remix"], "shown at once");
  await saving;
  assert.deepEqual(json(puts), [["remake"], ["teardown"], ["remix"]]);
  await tap("remix");
  assert.deepEqual(json(page.data.session.data.skills), []);
  await tap("remake");
  fail = true;
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  await tap("teardown");
  assert.deepEqual(json(page.data.pinnedSkills.map((k) => k.id)), ["remake"], "put back");
  assert.equal(errors.length, 1);
});

// A reply's 「已使用」 line becomes tags; being written, it is held back.
test("a reply's used skills show as tags", () => {
  const { takeUsed } = harness().service("../utils/chat");
  assert.deepEqual(json(takeUsed("已使用：提示词优化、发布文案\n好的，这是方案")), { used: ["提示词优化", "发布文案"], text: "好的，这是方案" });
  assert.deepEqual(json(takeUsed("好的")), { used: [], text: "好的" });
  assert.deepEqual(json(takeUsed("已使用：提示词", true)), { used: [], text: "" });
  assert.deepEqual(json(takeUsed("已", true)), { used: [], text: "" });
});

// 一键复刻 pinned: a pasted Douyin link is imported (no watermark) and joins
// the project and the message; the user's own words are what is sent.
test("the 一键复刻 skill reads a pasted Douyin link into the project", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const asked = [];
  let polls = 0;
  h.api.request = async (path, method) => {
    asked.push(method ? method + " " + path : path);
    if (path === "/hot/link") return { id: "7301", duration: 12 };
    if (path === "/hot/videos/7301/import") return { id: "j1", status: "running" };
    if (path === "/jobs/j1") return ++polls < 2 ? { id: "j1", status: "running" } : { id: "j1", status: "succeeded", resultAssetId: "v9" };
    if (path === "/assets/v9") return { id: "v9", data: { type: "video/mp4", url: "https://cdn.test/v9.mp4", thumbnailUrl: "https://cdn.test/c9.jpg", duration: 12 } };
    return {};
  };
  const saved = [];
  h.wx.request = (o) => {
    if (o.method === "PUT") {
      saved.push(o.data.assets);
      return o.success({ statusCode: 200, data: { id: "s1", version: 2, data: { title: "项目", skill: "general", skills: ["remake"], assets: o.data.assets } } });
    }
    o.success({ statusCode: 200, data: { items: [], total: 0 } });
  };
  h.wx.showToast = () => {};
  page.setData({ session: session({ skills: ["remake"] }), materials: [], attached: [], prompt: "https://v.douyin.com/iABCdef/ 把女主换成我" });
  const { readLink, douyinLink } = h.service("../pages/agent/link");
  assert.equal(douyinLink("8.43 复制打开抖音 https://v.douyin.com/iABCdef/ 好看"), "https://v.douyin.com/iABCdef/");
  assert.equal(douyinLink("没有链接"), "");
  const rest = await readLink(page, "https://v.douyin.com/iABCdef/ 把女主换成我");
  assert.equal(rest, "把女主换成我");
  assert.deepEqual(json(saved), [["v9"]]);
  assert.deepEqual(json(page.data.attached.map((a) => a.label)), ["视频1"]);
  assert.ok(asked.includes("POST /hot/link") && asked.includes("POST /hot/videos/7301/import"));
  h.api.request = async () => ({ id: "x", imagePost: true });
  await assert.rejects(readLink(page, "https://v.douyin.com/xyz/"), /图文作品/);
});

// A Douyin share text: only the user's own words are sent.
test("a pasted share text keeps only the user's words", () => {
  const { ownWords, douyinLink } = harness().service("../pages/agent/link");
  const share = "4.12 abc:/ 【夏日穿搭】#穿搭 #日常 https://v.douyin.com/iAbC/ 复制此链接，打开Dou音搜索，直接观看视频！";
  assert.equal(ownWords(share), "复刻这个视频");
  assert.equal(ownWords(share, "拆解这个视频，并反推提示词"), "拆解这个视频，并反推提示词");
  assert.equal(ownWords(share + " 把女主换成我"), "把女主换成我");
  assert.equal(ownWords("https://v.douyin.com/iAbC/ 商品换成我的口红"), "商品换成我的口红");
  assert.equal(douyinLink("看看 www.iesdouyin.com/share/video/7301/ 这个"), "www.iesdouyin.com/share/video/7301/");
  assert.equal(douyinLink("douyin.com/video/7301"), "douyin.com/video/7301");
});

// Left for another project while the link is read: nothing is sent there.
test("a link read for a project left meanwhile sends nothing", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  h.wx.showToast = () => {};
  h.api.request = async (path) => {
    if (path === "/hot/link") return { id: "7301" };
    if (path.endsWith("/import")) {
      page.setData({ session: { id: "s2", version: 1, data: { title: "另一个", skill: "general", assets: [] }, assets: [] } });
      return { id: "j1", status: "succeeded", resultAssetId: "v9" };
    }
    return { id: "v9", data: { type: "video/mp4", url: "https://cdn.test/v9.mp4" } };
  };
  page.setData({ session: session({ skills: ["remake"] }), materials: [], attached: [] });
  const { readLink } = h.service("../pages/agent/link");
  assert.equal(await readLink(page, "https://v.douyin.com/iAbC/ 换成我"), "");
  assert.equal(page.data.attached.length, 0);
});

// A video in an Agent project (one read from a link too) saves to the album.
test("an Agent video material saves to the album", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const saved = [];
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 1 });
  h.api.request = async (path) => ({ id: "v9", data: { type: "video/mp4", url: "https://cdn.test/fresh.mp4" }, path });
  h.wx.downloadFile = (o) => o.success({ statusCode: 200, tempFilePath: "tmp.mp4", url: o.url });
  h.wx.saveVideoToPhotosAlbum = async (o) => saved.push(o.filePath);
  h.wx.showToast = () => {};
  page.setData({ materials: [{ id: "v9", label: "视频1", isVideo: true, data: { type: "video/mp4", url: "https://cdn.test/old.mp4" } }] });
  page.previewMaterial({ currentTarget: { dataset: { id: "v9" } } });
  for (let i = 0; i < 6; i++) await new Promise((r) => setTimeout(r, 0));
  assert.deepEqual(saved, ["tmp.mp4"]);
});
