const { test } = require("node:test");
const assert = require("node:assert/strict");
const { open, plain, tap, video } = require("./mix-fixture.cjs");

const post = (subtitles, more) => ({ kind: "mix", assets: ["v"], prompt: "加字幕", sessionId: "p", mix: { style: "post", captionStyle: "bold", post: { clips: [{ asset: 0 }], subtitles }, ...more } });

test("what a page makes joins the project its video is in, and the conversation shows it", async () => {
  const { h, p, sent, back } = await open("subtitles.ts", { asset: "v", session: "p" });
  p.show([{ text: "第一句", start: 1, end: 4 }], 1);
  await p.generate();
  assert.deepEqual([sent.map((i) => i.sessionId), back.length, h.nav.length], [["p"], 1, 0]);
  const list = await open("subtitles.ts", { asset: "v", session: "p" }, { from: "pages/task-detail/index" });
  list.p.show([{ text: "第一句", start: 1, end: 4 }], 1);
  await list.p.generate();
  assert.deepEqual([list.back.length, list.h.nav.map((n) => n.url)], [0, ["/pages/task-detail/index?id=made"]]);
});

test("a project deleted meanwhile does not hold the video back", async () => {
  const { h, p, sent, back } = await open("subtitles.ts", { asset: "v", session: "gone" }, { refuse: (i) => i.sessionId });
  p.show([{ text: "第一句", start: 1, end: 4 }], 1);
  await p.generate();
  assert.deepEqual([sent.map((i) => i.sessionId || ""), back.length, h.nav.length], [["gone", ""], 0, 1]);
});

test("改字幕 after one tap opens with what was heard; lines set before come back as they were", async () => {
  const one = await open("subtitles.ts", { job: "old", session: "p" }, { saved: post({ size: "large" }) });
  assert.deepEqual([plain(one.p.data.lines.map((l) => l.text)), one.p.data.listening, one.p.data.size, one.p.data.style], [["你终于来了", "我等了你很久"], false, "large", "bold"]);
  await one.p.generate();
  assert.deepEqual(one.sent[0].mix.post.subtitles.lines.map((l) => [l.text, l.at, l.to]), [["你终于来了", 1, 3], ["我等了你很久", 4, 6]]);

  const lines = [{ text: "自己写的", at: 2, to: 5 }];
  const own = await open("subtitles.ts", { job: "old" }, { saved: post({ position: "top", lines }) });
  assert.deepEqual([plain(own.p.data.lines), own.p.data.position, own.p.sourceOptions.session], [[{ text: "自己写的", start: 2, end: 5 }], "top", "p"]);
  assert.equal(own.asked.includes("/mix/transcript"), false);
});

test("one tap that left some subtitles in is done over by hand, on the same video", async () => {
  const saved = post(undefined, { post: { clips: [{ asset: 0 }], erase: true } });
  const { p, sent } = await open("remove-subtitles.ts", { job: "old" }, { saved });
  assert.deepEqual([p.data.mode, p.data.source.id], ["patch", "v"]);
  p.select(tap({ mode: "auto" }));
  await p.generate();
  assert.deepEqual([sent[0].mix.post.erase, sent[0].sessionId], [true, "p"]);
});

test("用自己的音乐 opens for an upload, though AI could write some", async () => {
  const own = await open("sound.ts", { action: "music", own: "1", asset: "v" });
  assert.deepEqual([own.p.data.title, own.p.data.canMake, own.p.data.made, own.p.data.cost], ["背景音乐", true, false, ""]);
  const made = await open("sound.ts", { action: "music", asset: "v" });
  assert.deepEqual([made.p.data.made, made.p.data.cost !== ""], [true, true]);
});

test("a video AI cannot take whole is done the plain way, and one long enough by AI again", async () => {
  const { p } = await open("sound.ts", { action: "translate", asset: "v" }, { source: video(3) });
  const now = () => [p.data.short, p.data.made, plain(p.data.languages)];
  assert.deepEqual(now(), [true, false, ["英语", "日语"]]);
  p.useFile({ ...video(8), id: "w" });
  assert.deepEqual(now(), [false, true, ["日语", "英语"]]);
  p.source(tap({ made: "", full: "" })); // chosen by hand: kept for the next video
  p.useFile({ ...video(9), id: "x" });
  assert.deepEqual(now(), [false, false, ["英语", "日语"]]);
});

test("opened on what the tool cannot take, it says why and another video can be chosen", async () => {
  const long = await open("subtitles.ts", { asset: "v" }, { source: video(900) });
  assert.deepEqual([long.p.data.source, long.p.data.loading, long.p.data.loadError], [null, false, ""]);
  assert.match(long.asked.at(-1), /6 分钟以内/);
  const picture = await open("sound.ts", { action: "music", asset: "v" }, { source: { id: "v", version: 1, data: { type: "image/png", size: 9, url: "/m/p.png" } } });
  assert.deepEqual([picture.p.data.source, picture.asked.at(-1)], [null, "请选择有时长的视频"]);
  const old = await open("remove-subtitles.ts", { asset: "v" }, { source: video(75), server: { toolSeconds: undefined, post: undefined } }); // a server that takes a minute at most
  assert.deepEqual([old.p.data.source, old.asked.at(-1)], [null, "暂时支持 60 秒以内的视频，请先剪短"]);
});

test("a tool not open, or a job that was another tool's, opens nothing to work on", async () => {
  const sound = { kind: "mix", assets: ["v"], prompt: "音乐", mix: { style: "sound", sound: { action: "music" }, music: "asset:m" } };
  for (const [file, options, more, why] of [
    ["subtitles.ts", { asset: "v" }, { server: { subtitles: false } }, "一键配字幕暂未开放"],
    ["remove-subtitles.ts", { asset: "v" }, { server: { removeSubtitles: false } }, "视频去字幕暂未开放"],
    ["remove-subtitles.ts", { asset: "v" }, { server: { enabled: false } }, "视频去字幕暂未开放"],
    ["sound.ts", { action: "music", asset: "v" }, { server: { soundSkills: [] } }, "该声音工具暂未开放"],
    ["sound.ts", { action: "dance", asset: "v" }, {}, "该声音工具暂未开放"],
    ["subtitles.ts", { job: "old" }, { saved: sound }, "请重新选择原视频"],
    ["remove-subtitles.ts", { job: "old" }, { saved: sound }, "请重新选择原视频"],
  ]) {
    const { p, sent } = await open(file, options, more);
    assert.deepEqual([p.data.loadError, p.data.source, p.data.loading], [why, null, false], file + why);
    await p.generate();
    assert.equal(sent.length, 0);
  }
});

test("a video that cannot be taken leaves the one before, and what was written for it", async () => {
  for (const [file, options, write, kept] of [
    ["sound.ts", { action: "cast" }, (p) => p.setData({ lines: [{ text: "甲", voice: 1 }, { text: "乙", voice: 0 }], start: 2 }), (p) => [p.data.lines.map((l) => l.text), p.data.start]],
    ["subtitles.ts", {}, (p) => p.show([{ text: "第一句", start: 1, end: 4 }], 1), (p) => [p.data.lines.map((l) => l.text), p.data.at]],
    ["remove-subtitles.ts", {}, (p) => p.setData({ box: { x: 1, y: 2, width: 30, height: 5 } }), (p) => [p.data.box, p.data.image]],
  ]) {
    const { h, p, asked } = await open(file, { ...options, asset: "v" });
    write(p);
    const before = plain(kept(p));
    h.service("../pages/mix/source").pickVideo = async () => ({ ...video(900), id: "long" });
    await p.pick(tap({}));
    assert.match(asked.at(-1), /6 分钟以内/);
    assert.deepEqual([p.data.source.id, plain(kept(p))], ["v", before], file);
  }
});
