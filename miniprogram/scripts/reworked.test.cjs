const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const plain = (v) => JSON.parse(JSON.stringify(v));
const clips = [{ asset: 0 }];
const job = (mix, prompt = "", more = {}) => ({
  id: "j 1", status: "succeeded", resultAssetId: "made", createdAt: "2026-12-24T00:00:00Z", ...more,
  input: { kind: mix ? "mix" : "video", prompt, assets: ["v"], resolution: "", ratio: "", duration: 0, ...(mix && { mix }), ...more.input },
});
const words = { times: [[0, 2]] };
// Every way a finished video is worked over: in one tap, by the Agent, on a tool's page.
const jobs = {
  tap: job({ style: "post", post: { clips, subtitles: {} } }, "加字幕"),
  erased: job({ style: "post", post: { clips, erase: true } }, "去字幕"),
  both: job({ style: "post", post: { clips, erase: true, subtitles: {} } }, "去字幕，加字幕"),
  silent: job({ style: "post", post: { clips, subtitles: {} } }, "加字幕", { stage: "没听到清楚的说话声，没有加字幕" }),
  lines: job({ style: "subtitles", captions: true, subtitles: words }, "你好"),
  box: job({ style: "", removeSubtitles: { x: 9, y: 78, width: 82, height: 11 } }, "移除画面字幕"),
  dub: job({ style: "sound", sound: { action: "translate", language: "英语", voices: ["女声"] } }, "Hello"),
  backing: job({ style: "sound", sound: { action: "separate", stem: "backing" } }, "提取伴奏"),
  music: job({ style: "sound", sound: { action: "music" }, music: "asset:m" }, "音乐"),
  redub: job({ style: "sound", sound: { action: "redub", voices: ["女声"] } }, "新台词"),
  cast: job({ style: "sound", sound: { action: "cast", voices: ["女声", "男声"] } }, "甲\n乙"),
  effects: job({ style: "sound", sound: { action: "effects", start: 2 }, music: "asset:m" }, "开门声"),
  vocal: job({ style: "sound", sound: { action: "separate", stem: "vocal" } }, "提取人声"),
  cut: job({ style: "fast" }, "节奏快一点"),
  video: job(undefined, "她推开门"),
};

test("what was done to a video, whether it has subtitles now, and the page that does it over", () => {
  const { reworked } = harness().service("../utils/reworked");
  const of = Object.fromEntries(Object.entries(jobs).map(([k, j]) => [k, Object.values(plain(reworked(j)))]));
  assert.deepEqual(of, {
    tap: ["加字幕", true, "/pages/mix/subtitles?job=j%201"],
    erased: ["去字幕", false, "/pages/mix/remove-subtitles?job=j%201"],
    both: ["去字幕，加字幕", true, ""],
    silent: ["加字幕", false, "/pages/mix/subtitles?job=j%201"],
    lines: ["加字幕", true, "/pages/mix/subtitles?job=j%201"],
    box: ["去字幕", false, "/pages/mix/remove-subtitles?job=j%201"],
    dub: ["翻译成英语", false, "/pages/mix/sound?job=j%201"],
    backing: ["去掉人声", false, "/pages/mix/sound?job=j%201"],
    music: ["配乐", false, "/pages/mix/sound?job=j%201"],
    redub: ["重新配音", false, "/pages/mix/sound?job=j%201"],
    cast: ["多角色配音", false, "/pages/mix/sound?job=j%201"],
    effects: ["配音效", false, "/pages/mix/sound?job=j%201"],
    vocal: ["只留人声", false, "/pages/mix/sound?job=j%201"],
    cut: ["", false, ""],
    video: ["", false, ""],
  });
  // An older 后期 job that kept no words of what it did still has a name.
  assert.deepEqual(Object.values(plain(reworked(job({ style: "post", post: { clips, speed: 2 } })))), ["后期处理", false, ""]);
});

test("a task is headed by what was done, and calls its words by their name", () => {
  const { jobView } = harness().api;
  const seen = (j) => { const v = jobView(j); return [v.kindText, v.shortTitle, v.promptLabel]; };
  assert.deepEqual(seen(jobs.tap), ["后期", "加字幕", "处理内容"]);
  assert.deepEqual(seen(jobs.lines), ["一键配字幕", "你好", "字幕文案"]);
  assert.deepEqual(seen(jobs.box), ["视频去字幕", "去字幕", "处理内容"]);
  assert.deepEqual(seen(jobs.dub).slice(1), ["Hello", "台词"]);
  assert.deepEqual(seen(jobs.backing).slice(1), ["去掉人声", "处理内容"]);
  assert.deepEqual(seen(jobs.video).slice(1), ["她推开门", "提示词"]);
  const said = (j) => ["queued", "running", "succeeded", "failed"].map((status) => { const v = jobView({ ...j, status }); return v.kindText + v.stateText; });
  assert.deepEqual(said(jobs.tap), ["后期排队中", "后期处理中", "后期已完成", "后期处理失败"]);
  assert.deepEqual(said(jobs.box).slice(1), ["视频去字幕处理中", "视频去字幕已完成", "视频去字幕处理失败"]);
  assert.deepEqual(said(jobs.video), ["视频排队中", "视频生成中", "视频已完成", "视频生成失败"]);
});

test("a task page does it over on the page it was done on, and goes on where that began", () => {
  const h = harness(), p = h.page("task-detail"), went = [];
  h.wx.switchTab = h.wx.navigateTo = (o) => went.push(o.url);
  const tapped = (j, name) => {
    h.service("../utils/navigation").resetNavigation(p);
    p.setData({ job: h.api.jobView(j) });
    p[name]();
    return went.pop();
  };
  const inChat = (j) => ({ ...j, input: { ...j.input, sessionId: "p" } });
  assert.equal(tapped(jobs.tap, "edit"), "/pages/mix/subtitles?job=j%201");
  assert.equal(tapped(jobs.box, "edit"), "/pages/mix/remove-subtitles?job=j%201");
  assert.equal(h.storage.has("mix-draft"), false);
  assert.equal(tapped(jobs.cut, "edit"), "/pages/mix/index");
  assert.equal(tapped(jobs.video, "edit"), "/pages/create/index");
  assert.equal(tapped(inChat(jobs.tap), "continueCreate"), "/pages/agent/index");
  assert.equal(h.wx.getStorageSync("agent-session").id, "p", "the Agent tab opens on the project it was made in");
  assert.equal(tapped(jobs.both, "continueCreate"), "/pages/agent/index");
  assert.equal(tapped(jobs.box, "continueCreate"), "/pages/mix/remove-subtitles");
  assert.equal(tapped(jobs.music, "continueCreate"), "/pages/mix/sound?action=music");
  assert.equal(tapped(jobs.cut, "continueCreate"), "/pages/mix/index");
  assert.equal(tapped(jobs.video, "continueCreate"), "/pages/create/index?kind=video");
  assert.equal(tapped(job(undefined, "一张海报", { input: { kind: "image" } }), "continueCreate"), "/pages/create/index?kind=image");
});

test("subtitles already put on or taken off are put right from the original, never a second time over", () => {
  const h = harness(), { titleTools } = h.service("video-tools"), { reworked } = h.service("../utils/reworked");
  const config = { subtitles: true, removeSubtitles: true, model: { id: "ai-mix" }, post: { hear: true, erase: true } };
  const rows = (j) => plain(titleTools(config, "made", reworked(j)).map((t) => [t.title, t.page || "", !!t.input]));
  const free = ["加字幕", "", true], off = ["去字幕", "", true], own = ["自己调字幕", "/pages/mix/subtitles", false];
  assert.deepEqual(rows(jobs.video), [free, off, own]);
  assert.deepEqual(rows(jobs.tap), [off, ["改字幕", "/pages/mix/subtitles?job=j%201", false]]);
  assert.deepEqual(rows(jobs.both), [off, own]);
  assert.deepEqual(rows(jobs.erased), [free, ["重新去字幕", "/pages/mix/remove-subtitles?job=j%201", false], own]);
  // Nobody was heard: its page, where a line is written by hand.
  assert.deepEqual(rows(jobs.silent), [off, ["自己调字幕", "/pages/mix/subtitles?job=j%201", false]]);
});

test("what an editor's page made is a card of its project too, with its own page again", () => {
  const { chatMessages } = harness().service("../utils/chat");
  const inChat = (j, id) => ({ ...j, id, input: { ...j.input, sessionId: "p" } });
  const cards = plain(chatMessages([inChat(jobs.cut, "c"), jobs.lines, inChat(jobs.dub, "b"), inChat(jobs.lines, "a")])).map((m) => m.gen);
  assert.deepEqual(cards.map((g) => [g.steps, g.kind, g.titled, g.redo, g.of]), [
    ["加字幕", "video", true, "/pages/mix/subtitles?job=a", "v"],
    ["翻译成英语", "video", false, "/pages/mix/sound?job=b", "v"],
  ]);
});
