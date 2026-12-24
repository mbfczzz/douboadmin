const { test } = require("node:test");
const assert = require("node:assert/strict");
const { drawn } = require("./drawn.cjs");
const { open, plain, settle, tap, video } = require("./mix-fixture.cjs");

// 字幕 and 声音: nothing written is lost unasked, nothing heard is dropped, and a second tap of a finger does nothing more.
const asks = (h, answer) => { const seen = []; h.wx.showActionSheet = (o) => (seen.push(o.itemList.join("/")), o.success({ tapIndex: answer() })); return seen; };

test("a video too large for AI to be shown is priced, and asked about, as what will really be made", async () => {
  const large = { ...video(90), data: { ...video(90).data, size: 250 * 1024 * 1024 } };
  const effects = await open("sound.ts", { action: "effects", asset: "v" }, { source: large });
  assert.deepEqual([effects.p.data.full, effects.p.data.cost], [true, "4.70"], "93 s of sound from words at 0.05, not 90 s watched at 0.24");
  await effects.p.generate();
  assert.deepEqual([effects.sent.length, effects.asked.at(-1)], [0, "请描述想要的音效"]);
  effects.p.setData({ description: "雨声和关门声" });
  await effects.p.generate();
  assert.deepEqual([effects.sent[0].prompt, effects.sent[0].mix.sound.full], ["雨声和关门声", true]);
  const words = await open("sound.ts", { action: "translate", asset: "v" }, { source: large });
  assert.deepEqual([words.p.data.short, words.p.data.made, words.p.data.cost], [true, false, ""], "AI 整段翻译 is not offered for it");
});

test("a second tap after the job is made makes no second job", async () => {
  for (const from of ["pages/agent/index", "pages/tasks/index"]) {
    const { h, p, sent, back } = await open("subtitles.ts", { asset: "v", session: "p" }, { from });
    p.show([{ text: "第一句", start: 1, end: 4 }], 1);
    await p.generate();
    await p.generate();
    assert.deepEqual([sent.length, back.length + h.nav.length, p.data.busy], [1, 1, from === "pages/agent/index"], from);
  }
});

test("pasted lines put on the timeline are not sent by the same finger; seen, they are", async () => {
  const { p, sent } = await open("subtitles.ts", { asset: "v" });
  const on = drawn("pages/mix/subtitles.wxml", p);
  on.tap("粘贴台词");
  on.type("textarea", "第一句\n第二句");
  await on.tap("排到时间轴");
  await on.tap("合成字幕"); // where 排到时间轴 was a moment ago
  assert.deepEqual([sent.length, p.data.lines.length], [0, 2]);
  p.placed -= 600;
  await on.tap("合成字幕");
  assert.equal(sent.length, 1);
});

test("a long line comes back a part at a time, with its own first and last moment, and no word of what was heard is dropped", async () => {
  const h = (await open("subtitles.ts", { asset: "v" })).h;
  const { parts } = h.service("../pages/mix/subtitle-lines"), { shownLines, savedLines } = h.service("../pages/mix/subtitle-data");
  const long = "今天天气真好，我们一起去公园散步，然后再去吃早饭好吗";
  const cut = plain(parts({ text: long, start: 0.006, end: 2.996 }));
  assert.deepEqual([cut.map((l) => l.text).join(""), cut[0].start, cut.at(-1).end, cut.every((l, i) => !i || l.start === cut[i - 1].end)], [long, 0.006, 2.996, true]);
  // Twenty-one characters said in 3.5 s: the last one alone would show for a sixth of a second.
  const said = plain(shownLines([{ text: "我们明天早上一起去公园散步然后去吃早饭好吗", start: 1, end: 4.5 }, { text: "嗯", start: 5, end: 5.1 }, { text: "好。", start: 6, end: 7 }]));
  assert.deepEqual(said.map((l) => [l.text, l.start, l.end]), [["我们明天早上一起去公园散步然后去吃早饭好吗", 1, 4.5], ["好", 6, 7]]);
  // Words in Latin letters that were parted at a space come together with it again.
  const english = plain(parts({ text: "Welcome to our little store, come on in now", start: 0, end: 1.2 }));
  assert.deepEqual([english.map((l) => l.text).join(" | ").includes("comeon"), english.map((l) => l.text).join(" ").replace(/ +/g, " ")], [false, "Welcome to our little store, come on in now"]);
  // A number, or a long word, cut in two had no space in it: none is put there when its end goes back (server TestPartsOfALineAreRejoinedAsTheyWere).
  const shown = (text, end) => plain(parts({ text, start: 0, end })).map((l) => l.text).join("|");
  assert.deepEqual([shown("双十一到手价只要一千多也就是说只要1299元", 1.5), shown("Pneumonoultramicroscopicsilicovolcanoconiosis", 1.5), shown("Welcome to our little store, come on in", 1.5), shown("双十一到手价只要一千多也就是说只要1299元", 8)],
    ["双十一到手价只要一千多也就是说只要1299元", "Pneumonoultramicrosc|opicsilicovolcanoconiosis", "Welcome to our|little store, come on in", "双十一到手价只要一千多也就是说只要129|9元"]);
  // A job of the older kind, whose paragraph was one line of 121 characters.
  const paragraph = "这是一段很长的台词，".repeat(12) + "完";
  const old = { kind: "mix", assets: ["v"], prompt: paragraph, mix: { style: "subtitles", captions: true, captionStyle: "classic", subtitles: { position: "bottom", size: "normal", times: [[1, 11]] } } };
  const back = plain(savedLines(old, 12.5));
  assert.deepEqual([back.length, back.every((l) => l.end - l.start >= 0.3), back[0].start, back.at(-1).end, back.map((l) => l.text).join("")], [6, true, 1, 11, paragraph]);
  assert.equal(back.at(-1).text, "这是一段很长的台词，这是一段很长的台词，完", "its last word alone would flash by: it stays with the part before");
  const again = await open("subtitles.ts", { job: "old" }, { saved: old });
  await again.p.generate();
  assert.deepEqual([again.sent.length, again.sent[0].mix.post.subtitles.lines.every((l) => Array.from(l.text).length <= 100 && l.to - l.at >= 0.1)], [1, true]);
});

test("字幕: another video is taken only after saying the lines will go; 结束 set at the picture is that moment", async () => {
  const { h, p } = await open("subtitles.ts", { asset: "v" }, { source: video(5.03) });
  const on = drawn("pages/mix/subtitles.wxml", p);
  let answer = 1, picked = 0;
  const seen = asks(h, () => answer);
  h.service("../pages/mix/source").pickVideo = async () => (picked++, { ...video(8), id: "w" });
  await p.pick(); // nothing written yet: no question
  assert.deepEqual([seen, picked, p.data.source.id], [[], 1, "w"]);
  p.show([{ text: "第一句", start: 1, end: 3 }], 1);
  await p.pick();
  assert.deepEqual([seen, picked, plain(p.data.lines.map((l) => l.text))], [["更换视频/保留现在的"], 1, ["第一句"]]);
  answer = 0;
  h.service("../pages/mix/source").pickVideo = async () => (picked++, { ...video(5.03), id: "x" });
  await p.pick();
  assert.deepEqual([picked, p.data.source.id, p.data.lines.length], [2, "x", 0]);
  p.show([{ text: "第一句", start: 1, end: 3 }], 1);
  for (const [at, end] of [[4.9, 4.9], [5, 5.03]]) { // the slider's last stop but one, then its last: the end of the video
    p.scrub({ detail: { at } });
    on.tap("设为当前画面", 1);
    assert.equal(p.data.lines[0].end, end);
  }
});

test("声音: words written are replaced by AI's, or left with their video, only after asking", async () => {
  const { h, p, plans } = await open("sound.ts", { action: "translate", asset: "v" });
  const on = drawn("pages/mix/sound.wxml", p);
  let answer = 1;
  const seen = asks(h, () => answer);
  on.tap("逐句翻译");
  on.type("textarea", "自己写的原文");
  on.type("textarea", "My own words.", 1);
  on.type("textarea", "改过的原文"); // the 译文 proofread by hand stays
  assert.equal(p.data.translation, "My own words.");
  await on.tap("识别原声");
  await on.tap("翻译成英语");
  h.service("../pages/mix/source").pickVideo = async () => ({ ...video(8), id: "w" });
  await on.tap("更换");
  assert.deepEqual([seen, p.data.script, p.data.translation, p.data.source.id, plans.length, p.data.processing],
    [["替换/保留现在的", "替换/保留现在的", "更换视频/保留现在的"], "改过的原文", "My own words.", "v", 0, ""]);
  answer = 0;
  await on.tap("翻译成英语");
  assert.deepEqual([p.data.translation, plans.length], ["写好的", 1]);
  on.set("目标语言英语 ›", "1"); // another language: what was written is not in it
  assert.equal(p.data.translation, "");
  await on.tap("更换");
  assert.deepEqual([p.data.source.id, p.data.script], ["w", ""]);

  const effects = await open("sound.ts", { action: "effects", asset: "v" }), of = drawn("pages/mix/sound.wxml", effects.p);
  const asked = asks(effects.h, () => 1);
  of.type("textarea", "[0-2秒] 推开木门");
  await of.tap("让 AI 看画面写描述");
  assert.deepEqual([asked, effects.p.data.description, effects.plans.length], [["替换/保留现在的"], "[0-2秒] 推开木门", 0]);
});
