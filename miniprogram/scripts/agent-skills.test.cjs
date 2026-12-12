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

// Skills of one kind, browsed by category; what a project pins (or, from
// before pinning, the skill it began with) and what it then shows.
test("pinned skills and what the page shows for them", () => {
  const { skillState, pinnedOf } = harness().service("../pages/agent/skills");
  assert.deepEqual(json([pinnedOf(session({ skill: "store" })), pinnedOf(session({})), pinnedOf(session({ skill: "store", skills: [] })), pinnedOf(null)]), [["store"], [], [], []]);
  const s = skillState(all, ["remake", "optimize", "nope"]);
  // Each category says what its skills give.
  assert.deepEqual(json(s.skillGroups.map((g) => [g.name, g.items.length, g.out])), [["通用", 1, "视频或图片"], ["复刻同款", 1, "生成视频"], ["拆解分析", 2, "回复文字"], ["文案提示词", 3, "回复文字"]]);
  assert.deepEqual(json([s.pinnedSkills.map((k) => k.id), s.pinnedOn, s.linkSkill, s.followUps, s.examples, s.skillPlaceholder]), [["remake", "optimize"], { remake: true, optimize: true }, true, ["只换脸", "更细一点"], ["复刻这个"], "粘贴抖音链接…"]);
  assert.deepEqual(json(skillState(all, []).examples), ["想法"], "none pinned: 自由创作's");
});

test("skill dropdown opens the first pinned category, folds and switches without changing the selection", () => {
  const h = harness(), page = h.page("agent");
  const { skillState } = h.service("../pages/agent/skills");
  const skills = ["teardown", "review", "copy"];
  page.setData({ skills: all, session: session({ skills }), ...skillState(all, skills) });
  const group = (index) => page.toggleSkillGroup({ currentTarget: { dataset: { index } } });
  page.openSkills();
  assert.equal(page.data.skillGroup, 2);
  assert.equal(page.data.skillGroups[2].preview, "拆解反推、账号拆解");
  assert.equal(page.data.skillGroups[3].selected, "提示词诊断、发布文案");
  group(3);
  assert.equal(page.data.skillGroup, 3);
  group(3);
  assert.equal(page.data.skillGroup, -1);
  assert.deepEqual(json(page.data.session.data.skills), skills);
  const actions = [];
  page.newProject = (e) => actions.push("new " + e.currentTarget.dataset.id);
  page.toggleSkill = (e) => actions.push("pin " + e.currentTarget.dataset.id);
  const choose = (pin) => page.selectSkill({ currentTarget: { dataset: { id: "review", pin } } });
  choose(true);
  page.closeSkills();
  choose(true); // late tap as the popup closes
  choose(false);
  assert.deepEqual(actions, ["pin review", "new review"]);
  page.setData({ ...skillState(all), session: session({}) });
  page.openSkills();
  assert.equal(page.data.skillGroup, 0);
});

test("filtering skills preserves cross-category pins and only shows matching categories", () => {
  const { wxmlToJs } = require("miniprogram-compiler");
  const vm = require("node:vm");
  const h = harness(), page = h.page("agent");
  const { skillState } = h.service("../pages/agent/skills");
  const skills = ["remake", "teardown", "copy"];
  const code = wxmlToJs(process.cwd(), {
    wxmlList: ["pages/agent/parts/skills.wxml", "pages/agent/parts/skill-list.wxml", "pages/agent/parts/skill-photo.wxml"], wxsList: [],
  });
  const gwx = vm.runInNewContext("(function(){" + code + "})()", { window: { __webview_engine_version__: 0.02 } });
  const render = gwx("pages/agent/parts/skills.wxml");
  const nodes = (node) => [node, ...Array.from(node.children || []).flatMap(nodes)];
  const filter = (value) => {
    page.filterSkills({ currentTarget: { dataset: { filter: value } } });
    const tree = nodes(render(page.data));
    assert.equal(tree.filter((n) => n.attr?.class === "pin-hit").length, 3);
    for (const node of tree.filter((n) => n.attr?.bindtap === "selectSkill")) {
      const frame = nodes(node).find((n) => n.attr?.class === "skill-frame");
      assert.equal(frame.attr.style, page.data.skillFrames[node.attr["data-id"]]);
    }
    return tree.filter((n) => n.attr?.class === "category-title").map((n) => n.children[0]);
  };
  page.setData({ skills: all, session: session({ skills }), ...skillState(all, skills) });
  page.openSkills();
  assert.deepEqual(json(page.data.skillFilters), ["全部", "视频", "图片", "文字"]);
  assert.deepEqual(filter("文字"), ["拆解分析", "文案提示词"]);
  assert.equal(page.data.skillGroup, 2);
  assert.deepEqual(filter("视频"), ["通用", "复刻同款"]);
  assert.deepEqual(filter("图片"), ["通用"]);
  assert.deepEqual(filter("全部"), ["通用", "复刻同款", "拆解分析", "文案提示词"]);
  assert.deepEqual(json(page.data.session.data.skills), skills);
  assert.deepEqual(json(skillState([{ id: "old" }]).skillFilters), []);
});

// Pinning: shown at once, saved as the whole list, at most three, put back
// (only its own change) if the save fails; quick taps keep every choice.
test("a project pins up to three skills", async () => {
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
  tap("remake"), tap("optimize"), tap("copy");
  assert.deepEqual(json(page.data.pinnedSkills.map((k) => k.id)), ["remake", "optimize", "copy"], "shown at once");
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  tap("douyin");
  assert.deepEqual(toasts, ["最多固定 3 个技能，先去掉一个"]);
  await new Promise((r) => setTimeout(r, 50));
  assert.deepEqual(json(puts[puts.length - 1]), ["remake", "optimize", "copy"]);
  tap("optimize"); // unpinned
  await new Promise((r) => setTimeout(r, 50));
  assert.deepEqual(json(page.data.session.data.skills), ["remake", "copy"]);
  fail = true;
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  tap("douyin");
  await new Promise((r) => setTimeout(r, 50));
  assert.deepEqual(json(page.data.pinnedSkills.map((k) => k.id)), ["remake", "copy"], "put back");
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
