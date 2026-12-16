const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const plain = (value) => JSON.parse(JSON.stringify(value));
const tap = (dataset = {}) => ({ currentTarget: { dataset } });
const tick = () => new Promise(setImmediate);
const photo = (id) => ({ id, isImage: true, data: { type: "image/jpeg", url: "https://fixture.test/" + id } });
const clip = (id, duration = 10) => ({ id, isVideo: true, data: { type: "video/mp4", url: "https://fixture.test/" + id, duration } });
const video = clip("a".repeat(32));
const link = "https://v.douyin.com/abc/";
const subjects = [
  { name: "女生", kind: "person", look: "短发", when: "0-10秒" },
  { name: "大衣", kind: "product", look: "深灰", when: "2-10秒" },
];
const breakdown = { subjects, shots: [{ start: 0, end: 10, scene: "窗边", action: "【女生】转身展示【大衣】", camera: "中景" }] };
function setup(files = [], pins = []) {
  const h = harness(), agent = h.page("agent"), imports = [], drafts = [], scripts = [], submitted = [], clips = [];
  const materials = h.service("../pages/agent/materials").materialData([clip("old"), photo("old-photo"), ...files]);
  const session = { id: "proj", version: 1, data: { skill: "general", skills: pins, assets: materials.materials.map((m) => m.id) } };
  const skills = [{ id: "remake", name: "一键复刻", link: true }, { id: "optimize", name: "优化" }];
  agent.setData({ ...materials, session, skills, attached: materials.materials.slice(2),
    ...h.service("../pages/agent/skills").skillState(skills, pins) });
  const models = [
    { id: "v", key: "arkvideo:test", name: "视频", kind: "video", referenceTypes: ["image", "video"], modes: ["omni_ref"],
      durations: [5, 10], resolutions: ["720p"], ratios: ["9:16", "16:9"], settings: {} },
    { id: "c", name: "编剧", kind: "chat" },
  ];
  h.service("../utils/config-cache").loadConfig = async () => ({ models });
  h.service("reference-clip").longestReference = async () => 15;
  h.service("reference-clip").referenceClip = async (id, model) => { clips.push([id, model.id]); return "muted"; };
  const routes = [];
  h.wx.redirectTo = (o) => routes.push(o.url);
  h.api.request = async (path, method, body) => {
    assert.equal(path, "/hot/link");
    assert.equal(body.text, link);
    return { id: "7301", title: "穿搭", duration: 10, publishedAt: "2026-01-01", text: "试穿" };
  };
  h.service("request").request = async (path, method, body) => {
    imports.push({ path, method, body });
    return { id: "task" };
  };
  h.service("hot-breakdown").fetchBreakdown = async () => breakdown;
  h.service("hot-import").remakeBrief = async (...args) => {
    drafts.push(plain(args));
    return { prompt: args[3] ? "参考@视频1。0–10秒：@图片1 的女生转身" : "参考@视频1 复刻", width: 1200, height: 800 };
  };
  h.service("ai-script").writeScript = async (...args) => {
    scripts.push(args);
    throw Error("unexpected remake rewrite");
  };
  h.api.submitInput = async (input, channel) => {
    assert.equal(channel, "remake");
    submitted.push(plain(input));
    return { id: "gen", input, status: "queued" };
  };
  async function originalPage(fromAgent) {
    const page = h.page("remake");
    page.loadPicks = async () => {};
    const token = fromAgent && h.nav[0].url.split("?entry=")[1];
    page.onLoad(token ? { entry: token } : {});
    page.onShow();
    await tick();
    return page;
  }
  async function details() {
    assert.deepEqual(routes, ["/pages/task-detail/index?id=task"]);
    const page = h.page("task-detail");
    page.onLoad({ id: "task" });
    page.setData({ job: { id: "task", status: "succeeded", resultAssetId: video.id,
      input: { kind: "import", purpose: "remake", sourceId: "u" + video.id, duration: 10, assets: [], prompt: "一键复刻：我上传的视频" } } });
    await Promise.all([page.loadSwaps(), page.loadRemakeModels()]);
    await tick();
    return page;
  }
  return { h, agent, imports, routes, drafts, scripts, clips, submitted, originalPage, details };
}

test("Agent and standalone use identical preparation, replacement mapping, server draft and video payload", async () => {
  async function run(viaAgent) {
    const f = setup([video, photo("face")]);
    if (viaAgent) {
      f.agent.openSkills();
      await f.agent.selectSkill(tap({ pin: true, id: "remake" }));
      assert.equal(f.agent.data.skillsOpen, false);
      assert.equal(f.agent.data.attached.length, 2);
      assert.equal(f.agent.data.pinnedSkills.length, 0);
      assert.match(f.h.nav[0].url, /^\/pages\/remake\/index\?entry=/);
      assert.ok(!f.h.nav[0].url.includes(video.id));
    }
    const page = await f.originalPage(viaAgent);
    if (!viaAgent) {
      f.h.api.chooseReferenceFile = async () => ({ path: "clip.mp4", duration: 10 });
      f.h.api.upload = async () => video;
      await page.uploadVideo();
      await tick();
    }
    assert.equal(f.imports.length, 1);
    assert.equal(f.imports[0].path, "/remake/upload");
    const task = await f.details();
    assert.ok(task.data.swaps.every((r) => !r.pick));
    f.h.service("choice").choose = async () => "face";
    f.h.api.chooseReferenceFile = async () => ({ path: "face.jpg" });
    f.h.api.upload = async () => photo("face");
    await task.uploadSwap(tap({ index: 0 }));
    await tick();
    assert.equal(task.data.remakeLabels.face, "图片1");
    assert.equal(f.scripts.length, 0);
    assert.match(task.data.remakePrompt, /^参考@视频1。0–10秒：@图片1/);
    assert.equal(f.submitted.length + f.clips.length, 0);
    await task.generateRemake();
    assert.equal(f.submitted.length, 1);
    const { sessionId, ...input } = f.submitted[0];
    assert.equal(sessionId, viaAgent ? "proj" : undefined);
    assert.equal(input.feature, "remake");
    assert.equal(input.prompt, task.data.remakePrompt);
    assert.deepEqual(input.assets, ["muted", "face"]);
    // The Agent's import also keeps its project and request on the task
    // (reopened later, the remake still goes back to it); nothing else differs.
    const imports = plain(f.imports).map(({ body, ...rest }) => {
      const { project, note, refs, ...same } = body || {};
      assert.equal(project, viaAgent ? "proj" : undefined);
      if (viaAgent) assert.ok(typeof note === "string" && refs, "with its materials");
      return { ...rest, body: same };
    });
    return plain({ imports, drafts: f.drafts, scripts: f.scripts, clips: f.clips, input });
  }
  assert.deepEqual(await run(true), await run(false));
});

test("an Agent link goes straight to one remake import and keeps the draft and original request separate", async () => {
  const f = setup();
  const prompt = link + " 保留对白";
  f.agent.setData({ prompt });
  await f.agent.useSkillAction(tap({ id: "remake" }));
  const page = await f.originalPage(true);
  page.onShow();
  await tick();
  assert.equal(f.imports.length, 1);
  assert.equal(f.imports[0].path, "/hot/videos/7301/import");
  assert.equal(f.imports[0].body.purpose, "remake");
  assert.equal(f.agent.data.prompt, prompt);
  assert.doesNotMatch(f.h.nav[0].url, /douyin|保留对白/);
  const task = await f.details();
  assert.equal(f.scripts.length, 0);
  assert.match(task.data.remakePrompt, /用户补充要求（优先）：保留对白/);
  assert.equal(task.data.candidateCount, 0);
  assert.equal(f.submitted.length, 0);
});

test("project references are re-numbered after selecting subjects, not guessed from upload order", async () => {
  const f = setup([video, photo("coat"), photo("face")], ["remake"]);
  f.agent.setData({ prompt: "编辑@视频2，女生用@图片3，大衣用@图片2" });
  await f.agent.send();
  await f.originalPage(true);
  const task = await f.details();
  assert.equal(task.data.unboundNote, true);
  await task.generateRemake();
  assert.equal(f.submitted.length + f.scripts.length, 0);
  f.h.service("choice").choose = async () => "coat";
  await task.uploadSwap(tap({ index: 1 }));
  assert.equal(task.data.unboundNote, true);
  f.h.service("choice").choose = async () => "face";
  await task.uploadSwap(tap({ index: 0 }));
  await tick();
  assert.deepEqual(f.drafts.at(-1)[5], ["face", "coat"]);
  assert.equal(f.scripts.length, 0);
  assert.match(task.data.remakePrompt, /编辑@视频1，女生用@图片1，大衣用@图片2/);
  assert.equal(task.data.unboundNote, false);
  await task.clearSwap(tap({ index: 1 }));
  assert.equal(task.data.unboundNote, true);
});

test("several originals wait for a choice, cancelling or leaving a project creates no task", async () => {
  const f = setup([video, clip("other")]);
  f.h.service("choice").choose = async () => null;
  await f.agent.openRemake();
  assert.equal(f.h.nav.length, 0);
  let done;
  f.h.service("choice").choose = () => new Promise((resolve) => { done = resolve; });
  const opening = f.agent.openRemake();
  f.agent.setData({ session: null });
  done("other");
  await opening;
  assert.equal(f.h.nav.length, 0);
  f.h.service("choice").choose = async () => "other";
  await f.agent.openRemake();
  await f.originalPage(true);
  assert.equal(f.imports[0].body.video, "other");
});

test("the quick start and slash grid can open remake without creating a chat project", async () => {
  for (const how of ["quick", "slash"]) {
    const { agent, h } = setup([]);
    agent.setData({ session: null });
    if (how === "quick") await agent.newProject(tap({ id: "remake" }));
    else {
      agent.input({ detail: { value: "/", cursor: 1 } });
      await agent.selectSkill(tap({ id: "remake", pin: true }));
    }
    assert.equal(h.nav[0].url, "/pages/remake/index");
    assert.equal(h.sent.length, 0);
  }
});

test("overlong videos cannot start a remake via Agent, and handoffs are scoped to one account", async () => {
  const f = setup([clip("long", 16)]);
  await f.agent.openRemake();
  const page = await f.originalPage(true);
  assert.equal(page.data.tooLong, true);
  assert.equal(f.imports.length, 0);
  const service = f.h.service("remake-entry");
  const key = service.passRemake({ note: "私有草稿", pictures: [], link: "" });
  f.h.storage.set("douboSession", { userId: "other" });
  assert.equal(service.takeRemake(key), undefined);
});

test("text-only, diagnosis, unrelated skills and revisions stay in chat", () => {
  const f = setup([video], ["remake"]);
  const { wantsRemake } = f.h.service("../pages/agent/remake");
  for (const prompt of ["只反推这个视频", "帮我优化提示词：一键复刻", "为什么脸没换", "如何复刻这条视频"]) {
    f.agent.setData({ prompt });
    assert.equal(wantsRemake(f.agent), false);
  }
  f.agent.setData({ prompt: "复刻这个视频", editing: "prior" });
  assert.equal(wantsRemake(f.agent), false);
  f.agent.setData({ editing: "", pinnedOn: { optimize: true } });
  assert.equal(wantsRemake(f.agent), false);
});

test("old pinned projects also open the tool, and double taps cannot replace a pending handoff", async () => {
  const f = setup([video], ["remake"]);
  f.agent.openSkills();
  await f.agent.selectSkill(tap({ pin: true, id: "remake" }));
  await f.agent.openRemake();
  assert.equal(f.h.nav.length, 1);
  await f.originalPage(true);
  assert.equal(f.imports.length, 1);
  assert.equal(f.imports[0].body.video, video.id);
});

test("bare picture numbers and full-width @ are remapped, material counts are left alone", () => {
  const { h } = setup();
  const { remakeNote } = h.service("remake-entry");
  const entry = { note: "视频2里用图片4，配合＠图片3。图片2张", video: { label: "视频2" },
    pictures: [{ label: "图片3", id: "face" }, { label: "图片4", id: "coat" }] };
  assert.equal(remakeNote(entry, ["face", "coat"]).text, "@视频1里用@图片2，配合@图片1。图片2张");
});

test("pasting a historical video into a new turn cannot start a remake", async () => {
  const { agent, h, imports } = setup([video], ["remake"]);
  agent.setData({ prompt: "编辑@视频1，换成@图片1" });
  await agent.send();
  await agent.openRemake();
  assert.equal(h.nav.length, 0);
  assert.equal(imports.length, 0);
  assert.equal(agent.data.attached[0].id, video.id);
});
