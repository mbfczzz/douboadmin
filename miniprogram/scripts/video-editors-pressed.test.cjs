const { test } = require("node:test");
const assert = require("node:assert/strict");
const { drawn } = require("./drawn.cjs");
const { open, plain, settle, video } = require("./mix-fixture.cjs");

// The pages of 字幕, 去字幕, 声音 and 截帧 as their templates draw them: every button pressed there does its own work, on the row it stands in.
const lines = (p) => plain(p.data.lines.map((l) => [l.text, l.start ?? l.voice, l.end].filter((v) => v !== undefined)));

test("字幕: 开始 and 结束 move their own edge of the chosen line, whichever line that is", async () => {
  const { p } = await open("subtitles.ts", { asset: "v" });
  const on = drawn("pages/mix/subtitles.wxml", p);
  on.tap("粘贴台词");
  assert.throws(() => on.tap("排到时间轴"), /disabled/);
  on.type("textarea", "一一\n二二\n三三");
  await on.tap("排到时间轴");
  assert.deepEqual(lines(p), [["一一", 0, 4.17], ["二二", 4.17, 8.33], ["三三", 8.33, 12.5]]);
  on.tap("结束提前 0.1 秒");
  on.tap("跳到第 2 句");
  on.tap("开始推后 0.1 秒");
  on.tap("结束提前 0.1 秒");
  assert.deepEqual(lines(p), [["一一", 0, 4.07], ["二二", 4.27, 8.23], ["三三", 8.33, 12.5]]);
  // The picture goes with the edge moved: where the line comes on, then the last of it; a line tapped shows its own.
  assert.equal(p.data.at, 8.1);
  on.tap("开始推后 0.1 秒");
  assert.deepEqual([p.data.at, p.data.preview], [4.37, "二二"]);
  on.tap("跳到第 3 句");
  assert.deepEqual([p.data.at, p.data.preview, /设为当前画面/.test(require("node:fs").readFileSync("pages/mix/subtitles.wxml", "utf8"))], [8.33, "三三", false]);
  on.type("input", "改过的", 1);
  assert.deepEqual(lines(p), [["一一", 0, 4.07], ["改过的", 4.37, 8.23], ["三三", 8.33, 12.5]]);
  on.tap("删除第 1 句");
  assert.deepEqual([lines(p), p.data.active], [[["改过的", 4.37, 8.23], ["三三", 8.33, 12.5]], 1]);
});

test("字幕: words heard, a line of one's own, the looks, and what is sent", async () => {
  const { p, sent } = await open("subtitles.ts", { asset: "v" });
  const on = drawn("pages/mix/subtitles.wxml", p);
  assert.throws(() => on.tap("合成字幕"), /disabled/);
  await on.tap("识别原声，自动配字幕");
  p.scrub({ detail: { at: 8 } });
  on.tap("在 8.0 秒加字幕");
  assert.equal(p.data.focus, 2);
  on.type("input", "自己加的", 2);
  for (const what of ["字黄色大字", "大", "上方"]) on.tap(what);
  await on.tap("合成字幕");
  const { mix } = sent[0];
  assert.deepEqual([mix.captionStyle, mix.post.subtitles.size, mix.post.subtitles.position], ["bold", "large", "top"]);
  assert.deepEqual(mix.post.subtitles.lines.map((l) => [l.text, l.at, l.to]), [["你终于来了", 1, 3], ["我等了你很久", 4, 6], ["自己加的", 8, 10.5]]);
});

test("多角色配音: a line's words and voice are its own, and so is what removes it", async () => {
  const { p, sent } = await open("sound.ts", { action: "cast", asset: "v" });
  const on = drawn("pages/mix/sound.wxml", p);
  on.tap("＋ 添加一句");
  on.type("input", "甲", 0);
  on.type("input", "乙", 1);
  on.type("input", "丙", 2);
  on.set("女声 ›", "1", 0); // the picker round a voice's name: the first and third lines have this one
  on.set("女声 ›", "1", 0);
  assert.deepEqual(lines(p), [["甲", 1], ["乙", 1], ["丙", 1]]);
  on.set("男声 ›", "0", 2);
  on.tap("删除台词", 1);
  assert.deepEqual(lines(p), [["甲", 1], ["丙", 0]]);
  assert.throws(() => on.tap("删除台词"), /nothing to tap/);
  await on.tap("合成视频");
  assert.deepEqual([sent[0].prompt, sent[0].mix.sound.voices], ["甲\n丙", ["男声", "女声"]]);
});

test("音效, 音乐, 翻译 and 分离: each way, each hint asked of AI, and what is sent for it", async () => {
  const effects = await open("sound.ts", { action: "effects", asset: "v" }), on = drawn("pages/mix/sound.wxml", effects.p);
  await on.tap("让 AI 看画面写描述");
  assert.deepEqual([effects.plans[0].action, effects.p.data.description], ["scene", "写好的"]);
  on.tap("AI 单个音效");
  assert.throws(() => on.tap("让 AI 看画面写描述"), /nothing to tap/);
  on.type("input", "关门声");
  await on.tap("根据画面推荐时间和音量");
  assert.deepEqual([effects.plans[1].action, effects.p.data.start, effects.p.data.volume, effects.p.data.suggestion], ["effects", 2.5, 40, "从开门处开始"]);
  on.set("switch", false);
  on.set("slider", 55);
  await on.tap("合成视频");
  const { mix, prompt } = effects.sent[0];
  assert.deepEqual([prompt, mix.sound, mix.keepOriginalAudio, mix.musicVolume, mix.soundModel], ["关门声", { action: "effects", start: 2.5 }, false, 0.55, "seed"]);

  const music = await open("sound.ts", { action: "music", asset: "v" }), of = drawn("pages/mix/sound.wxml", music.p);
  await of.tap("让 AI 看画面写描述");
  assert.equal(music.plans[0].action, "score");
  of.tap("上传音频");
  assert.equal(music.p.data.made, false);
  await of.tap("合成视频");
  assert.equal(music.sent.length, 0, "no audio yet");
  of.tap("AI 生成");
  await of.tap("合成视频");
  assert.deepEqual([music.sent[0].prompt, music.sent[0].mix.soundModel], ["写好的", "seed"]);

  const words = await open("sound.ts", { action: "translate", asset: "v" }), to = drawn("pages/mix/sound.wxml", words.p);
  to.set("目标语言英语 ›", "0");
  to.tap("逐句翻译");
  assert.equal(to.find("picker", 1).attr.value, 1, "日语 stays 日语, wherever the other list has it");
  to.set("音色女声 ›", "1");
  await to.tap("识别原声");
  assert.equal(words.p.data.script, "你终于来了。\n我等了你很久。");
  await to.tap("翻译成日语");
  assert.deepEqual([words.plans[0].text, words.plans[0].language, words.p.data.translation], ["你终于来了。\n我等了你很久。", "日语", "写好的"]);
  await to.tap("合成视频");
  assert.deepEqual(words.sent[0].mix.sound, { action: "translate", language: "日语", voices: ["男声"] });

  const parts = await open("sound.ts", { action: "separate", asset: "v" }), from = drawn("pages/mix/sound.wxml", parts.p);
  from.tap("伴奏");
  await from.tap("合成视频");
  assert.equal(await from.tap("合成视频"), undefined, "its task is opening: a second tap makes no second job");
  parts.p.onShow(); // back from that task
  from.tap("普通分离");
  from.tap("人声");
  await from.tap("合成视频");
  assert.deepEqual(parts.sent.map((i) => [i.mix.sound.stem, i.mix.soundModel || ""]), [["backing", "sep"], ["vocal", ""]]);
});

test("去字幕: the box, the stretch of time and the preview, each by its own slider", async () => {
  const { p, sent } = await open("remove-subtitles.ts", { asset: "v" });
  const on = drawn("pages/mix/remove-subtitles.wxml", p);
  await settle();
  on.tap("自己框选");
  on.set("slider", 60, 1);
  on.set("slider", 20, 2);
  assert.deepEqual(plain(p.data.box), { x: 20, y: 74, width: 60, height: 20 });
  await on.tap("预览修补效果");
  assert.equal(p.data.image, "repaired");
  on.tap("查看原图");
  assert.equal(p.data.image, "original");
  on.set("switch", true);
  on.set("slider", 20, 3);
  await settle();
  on.set("slider", 80, 4);
  await settle();
  assert.deepEqual([p.data.start, p.data.end, p.data.at], [20, 80, 20]);
  await on.tap("去字幕");
  assert.deepEqual(sent[0].mix.removeSubtitles, { x: 20, y: 74, width: 60, height: 20, start: 2, end: 8 });
});

test("截帧: a step each way, the beginning and the end", async () => {
  const { p } = await open("still.ts", { asset: "v" });
  const on = drawn("pages/mix/still.wxml", p), at = [p.data.at];
  for (const what of ["往前 0.1 秒", "开头", "往前 0.1 秒", "往后 0.1 秒", "结尾", "往后 0.1 秒"]) {
    on.tap(what);
    at.push(p.data.at);
  }
  assert.deepEqual(at, [12.4, 12.3, 0, 0, 0.1, 12.4, 12.4]);
});

test("去字幕: a way is chosen, or left, without waiting for the picture", async () => {
  const { h, p } = await open("remove-subtitles.ts", { asset: "v" });
  const on = drawn("pages/mix/remove-subtitles.wxml", p);
  let answer;
  h.wx.request = (o) => { answer = (image) => o.success({ statusCode: 200, data: { width: 1080, height: 1920, hasTrack: true, image } }); };
  const reply = async (image) => { await settle(); answer(image); await settle(); };
  p.setSource({ ...video(), id: "w" });
  on.tap("自己框选");
  await reply("original");
  assert.deepEqual([p.data.mode, p.data.image], ["patch", "original"], "not turned to the subtitle track found meanwhile");
  void on.tap("预览修补效果");
  assert.equal(p.data.fetching, true);
  on.tap("自动去除");
  assert.equal(p.data.fetching, false);
  await reply("repaired");
  assert.deepEqual([p.data.mode, p.data.image, p.data.comparing], ["auto", "original", false]);
  p.setSource({ ...video(), id: "x" });
  await reply("another");
  assert.equal(p.data.mode, "track", "left alone it starts with what is surest");
});

test("字幕: while a video is listened to only what works then is offered, and another video can be taken", async () => {
  const { h, p } = await open("subtitles.ts", { asset: "v" });
  const on = drawn("pages/mix/subtitles.wxml", p), links = () => on.words().filter((w) => ["识别原声", "粘贴台词", "取消"].includes(w));
  p.show([{ text: "第一句", start: 1, end: 4 }], 1);
  assert.deepEqual([...new Set(links())], ["识别原声", "粘贴台词"]);
  p.setData({ lines: [], shown: 0 });
  h.wx.request = () => {}; // still listening
  void on.tap("识别原声，自动配字幕");
  await settle();
  assert.deepEqual([p.data.listening, [...new Set(links())], on.find(".add-here").attr.class], [true, ["取消"], "add-here off"]);
  h.service("../pages/mix/source").pickVideo = async () => ({ ...video(8), id: "w" });
  await p.pick();
  assert.deepEqual([p.data.source.id, p.data.listening, p.data.seconds], ["w", false, 8]);
});
