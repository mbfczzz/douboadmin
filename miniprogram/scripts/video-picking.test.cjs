const { test } = require("node:test");
const assert = require("node:assert/strict");
const { drawn } = require("./drawn.cjs");
const { open, plain, settle, tap, video } = require("./mix-fixture.cjs");

// Another video for 字幕, 去字幕 and 声音: from the phone, and while something is at work on the one before.
function phone(h, duration) {
  const sent = [];
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 0 });
  h.wx.chooseMedia = async () => ({ tempFiles: [{ tempFilePath: "wxfile://tmp_1.mp4", size: 9, duration }] });
  h.wx.uploadFile = (o) => (sent.push(o), { onProgressUpdate: (told) => (o.told = told) });
  return sent;
}

test("a video from the phone shows how far it has come; one too long is told before it is sent", async () => {
  for (const [page, options] of [["subtitles", {}], ["remove-subtitles", {}], ["sound", { action: "cast" }]]) {
    const { h, p, asked } = await open(page + ".ts", { ...options, asset: "v" });
    const on = drawn(`pages/mix/${page}.wxml`, p), label = () => p.data.picking || p.data.processing || "";
    const says = (what) => (page === "subtitles" ? on.find("mix-frame").attr.swap === what : on.words().includes(what));
    const long = phone(h, 400);
    await p.pick(tap({}));
    assert.deepEqual([long.length, label()], [0, ""], page);
    assert.match(asked.at(-1), /6 分钟以内/);
    const sent = phone(h, 360.4); // as this phone has it: 6 minutes
    const picked = p.pick(tap({}));
    await settle();
    assert.equal(label(), "正在添加…");
    sent[0].told({ progress: 45 });
    assert.ok(says("正在添加 45%"), page);
    sent[0].success({ statusCode: 201, data: JSON.stringify({ ...video(8), id: "w" }) });
    await picked;
    assert.deepEqual([p.data.source.id, label(), sent[0].timeout], ["w", "", 1200000]);
  }
});

test("声音: words being read do not hold up a voice, another way or another video", async () => {
  const { h, p } = await open("sound.ts", { action: "translate", asset: "v" });
  const on = drawn("pages/mix/sound.wxml", p), held = [], now = () => [p.data.processing, p.data.planning];
  h.wx.request = (o) => held.push(o);
  on.tap("逐句翻译");
  void on.tap("识别原声");
  await settle();
  assert.deepEqual([...now(), on.find("识别原声").attr.class], ["正在识别…", true, "biz-link off"]);
  on.set("音色女声 ›", "1");
  on.tap("逐句翻译"); // as it is
  assert.deepEqual([p.data.voice, ...now()], [1, "正在识别…", true]);
  on.tap("AI 整段翻译");
  assert.deepEqual([p.data.made, ...now()], [true, "", false]);
  on.tap("逐句翻译");
  void on.tap("识别原声");
  await settle();
  h.service("../pages/mix/source").pickVideo = async () => ({ ...video(8), id: "w" });
  await on.tap("更换");
  held.at(-1).success({ statusCode: 200, data: { status: "done", lines: [{ text: "上一条的话", start: 0, end: 1 }] } });
  await settle();
  assert.deepEqual([p.data.source.id, p.data.script, ...now()], ["w", "", "", false]);
});

test("字幕: a video that cannot be taken does not stop the one being listened to", async () => {
  const { h, p } = await open("subtitles.ts", { asset: "v" });
  const on = drawn("pages/mix/subtitles.wxml", p);
  let answer;
  h.wx.request = (o) => { answer = () => o.success({ statusCode: 200, data: { status: "done", lines: [{ text: "你终于来了", start: 1, end: 3 }] } }); };
  const heard = on.tap("识别原声，自动配字幕");
  await settle();
  h.service("../pages/mix/source").pickVideo = async () => ({ ...video(900), id: "long" });
  await p.pick();
  assert.deepEqual([p.data.listening, p.data.source.id], [true, "v"]);
  answer();
  await heard;
  assert.deepEqual([plain(p.data.lines), p.data.listening], [[{ text: "你终于来了", start: 1, end: 3 }], false]);
});

test("声音: one's own audio goes in under its name; one too large, or none chosen, leaves what was there", async () => {
  const { h, p, sent, asked } = await open("sound.ts", { action: "music", own: "1", asset: "v" });
  const on = drawn("pages/mix/sound.wxml", p), files = [];
  let chosen = { path: "wxfile://rain.mp3", name: "雨声.mp3", size: 9 };
  h.wx.chooseMessageFile = async () => { if (!chosen) throw { errMsg: "chooseMessageFile:fail cancel" }; return { tempFiles: [chosen] }; };
  h.wx.uploadFile = (o) => (files.push(o), {});
  const adding = on.tap("上传音频", 1); // the link, beside the way of that name
  await settle();
  assert.deepEqual([p.data.processing, p.data.planning, on.words().includes("取消"), files[0].timeout], ["正在添加…", false, false, 90000]);
  assert.throws(() => on.tap("合成视频"), /disabled/);
  files[0].success({ statusCode: 201, data: JSON.stringify({ id: "m", version: 1, data: { type: "audio/mpeg", name: "雨声.mp3", url: "/m/m.mp3" } }) });
  await adding;
  assert.deepEqual([p.data.music, p.data.musicName, p.data.processing, on.words().includes("更换音频")], ["asset:m", "雨声.mp3", "", true]);
  chosen = { path: "wxfile://big.wav", name: "big.wav", size: 51 * 1024 * 1024 };
  await on.tap("更换音频");
  assert.match(asked.at(-1), /50 MB/);
  chosen = null;
  await on.tap("更换音频");
  assert.deepEqual([p.data.music, p.data.processing, files.length], ["asset:m", "", 1]);
  await on.tap("合成视频");
  assert.deepEqual([sent[0].mix.music, sent[0].mix.soundModel, sent[0].mix.sound], ["asset:m", undefined, { action: "music", start: 0 }]);
});

test("声音: what is still missing is said in the user's words, and nothing is sent", async () => {
  for (const [action, write, why] of [
    ["redub", () => {}, "请先填写台词"],
    ["translate", (p) => p.setData({ made: false, script: "你好" }), "请先翻译，或直接输入译文"],
    ["redub", (p) => p.setData({ script: "你好", voice: 5 }), "请先选择音色"],
    ["cast", (p) => p.setData({ lines: [{ text: "甲", voice: 0 }, { text: " ", voice: 1 }] }), "请填写每句对白并选择音色"],
    ["effects", (p) => p.by(true, false), "请描述想要的音效"],
    ["music", (p) => p.by(false, false), "请先上传要使用的音频"],
    ["music", (p) => p.setData({ start: 99 }), "声音起点必须在视频内"],
    ["redub", (p) => p.setData({ script: "长".repeat(1001) }), "台词太长，请精简后再试"],
  ]) {
    const { p, sent, asked } = await open("sound.ts", { action, asset: "v" }, { server: { soundSkills: ["redub", "translate", "cast", "effects", "music"].map((id) => ({ id: "sound-" + id, name: id })) } });
    write(p);
    await p.generate();
    assert.deepEqual([asked.at(-1), sent.length, p.data.busy], [why, 0, false], action + why);
  }
});

test("去字幕: what a job did is set up again as it was, and a way that needs the picture waits for it", async () => {
  const job = (removeSubtitles) => ({ kind: "mix", assets: ["v"], prompt: "视频去字幕", mix: { style: "remove-subtitles", removeSubtitles } });
  const track = await open("remove-subtitles.ts", { job: "old" }, { saved: job({ trackOnly: true }) });
  assert.deepEqual([track.p.data.mode, track.p.data.hasTrack, plain(track.p.data.modes.map((m) => m.id))], ["patch", false, ["auto", "patch"]], "the track is gone from this video now");
  const box = await open("remove-subtitles.ts", { job: "old" }, { saved: job({ x: 10, y: 70, width: 60, height: 9, start: 2, end: 8 }) });
  assert.deepEqual([box.p.data.mode, plain(box.p.data.box), box.p.data.partial, box.p.data.start, box.p.data.end, box.p.data.at], ["patch", { x: 10, y: 70, width: 60, height: 9 }, true, 20, 80, 30]);
  const old = await open("remove-subtitles.ts", { asset: "v" }, { server: { post: undefined } }); // a server that cannot find subtitles by itself
  assert.deepEqual([old.p.data.mode, plain(old.p.data.modes.map((m) => m.id))], ["patch", ["patch"]]);

  const { h, p, sent } = await open("remove-subtitles.ts", { asset: "v" });
  h.wx.request = () => {}; // the picture is not read yet
  p.setSource({ ...video(), id: "w" });
  p.select(tap({ mode: "patch" }));
  p.compare();
  p.change({ currentTarget: { dataset: { field: "width" } }, detail: { value: 50 } });
  p.toggleTime({ detail: { value: true } });
  await p.generate();
  assert.deepEqual([sent.length, p.data.box.width, p.data.partial, p.data.fetching], [0, 82, false, true]);
  p.setData({ busy: true });
  p.select(tap({ mode: "auto" }));
  await p.pick();
  assert.deepEqual([p.data.mode, p.data.picking], ["patch", ""]);
});

test("字幕: the video already there is not taken again, and neither page loses its place to a second tap", async () => {
  const { h, p } = await open("subtitles.ts", { asset: "v" });
  p.show([{ text: "第一句", start: 1, end: 4 }], 1);
  let asked = 0;
  h.service("../pages/mix/source").pickVideo = async (page, say) => (asked++, say("正在添加…"), await settle(), video());
  await Promise.all([p.pick(), p.pick()]);
  assert.deepEqual([asked, plain(p.data.lines.map((l) => l.text)), p.data.picking], [1, ["第一句"], ""]);
  p.setData({ busy: true });
  await p.pick(); await p.listen();
  assert.deepEqual([asked, p.data.listening], [1, false]);
});

test("a page closed or left mid-way takes no video, opens nothing, and a busy one changes nothing", async () => {
  const closed = await open("sound.ts", { action: "cast", asset: "v" });
  const sent = phone(closed.h, 8);
  closed.h.wx.chooseMedia = async () => (closed.p.onUnload(), { tempFiles: [{ tempFilePath: "wxfile://tmp_1.mp4", size: 9, duration: 8 }] });
  await closed.p.pick(tap({}));
  assert.deepEqual([sent.length, closed.p.data.source.id], [0, "v"]);

  for (const [leave, opened] of [[(p) => p.onUnload(), 0], [() => {}, 1]]) {
    const { h, p, sent, back } = await open("subtitles.ts", { asset: "v" });
    p.show([{ text: "第一句", start: 1, end: 4 }], 1);
    const answer = h.wx.request;
    h.wx.request = (o) => { if (o.url.endsWith("/jobs")) leave(p); answer(o); };
    await p.generate();
    assert.deepEqual([sent.length, back.length + h.nav.length], [1, opened]);
  }
  // Made while the phone was locked: nothing opens over where the user is, the button is not live for a second job, and it opens once this page is back.
  const hidden = await open("subtitles.ts", { asset: "v" });
  hidden.p.show([{ text: "第一句", start: 1, end: 4 }], 1);
  const answer = hidden.h.wx.request;
  hidden.h.wx.request = (o) => { if (o.url.endsWith("/jobs") && o.method === "POST") hidden.p.onHide(); answer(o); };
  const made = hidden.p.generate();
  await settle();
  await hidden.p.generate(); // tapped again, were it shown
  assert.deepEqual([hidden.sent.length, hidden.back.length + hidden.h.nav.length, hidden.p.data.busy], [1, 0, true]);
  hidden.p.onShow();
  await made;
  assert.deepEqual([hidden.sent.length, hidden.back.length + hidden.h.nav.length], [1, 1]);

  const { p } = await open("sound.ts", { action: "cast", asset: "v" });
  const on = drawn("pages/mix/sound.wxml", p);
  p.setData({ busy: true });
  p.change({ currentTarget: { dataset: { field: "line", index: 0 } }, detail: { value: "甲" } });
  p.line(tap({})); p.stem(tap({ stem: "backing" })); p.source(tap({ made: true }));
  assert.deepEqual([plain(p.data.lines.map((l) => l.text)), p.data.stem, p.data.made], [["", ""], "vocal", false]);
  assert.throws(() => on.tap("合成视频"), /disabled/);
});
