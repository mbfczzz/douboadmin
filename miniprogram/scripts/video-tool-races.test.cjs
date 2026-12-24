const { test } = require("node:test");
const assert = require("node:assert/strict");
const { drawn } = require("./drawn.cjs");
const { harness } = require("./harness.cjs");
const { open, plain, settle, tap, video } = require("./mix-fixture.cjs");

// 声音, 去字幕 and 截帧: an answer or a file that comes to a page which has moved on changes nothing.
const slide = (field, value) => ({ currentTarget: { dataset: { field } }, detail: { value } });

test("声音: a question answered after the page moved on replaces nothing; none is asked while a file is on its way", async () => {
  const { h, p, asked } = await open("sound.ts", { action: "translate", asset: "v" });
  const on = drawn("pages/mix/sound.wxml", p);
  let held, chosen = 0;
  h.wx.showActionSheet = (o) => (held = o);
  h.service("../pages/mix/source").pickVideo = async () => (chosen++, { ...video(8), id: "x" });
  on.tap("逐句翻译");
  on.type("textarea", "自己写的台词");

  const reading = on.tap("识别原声"); // 替换现在的台词？ is up
  await settle();
  p.useFile({ ...video(8), id: "w" }); // another video is there by the time it is answered
  held.success({ tapIndex: 0 });
  await reading;
  assert.deepEqual([asked.includes("/mix/transcript"), p.data.script, p.data.processing, p.data.source.id], [false, "自己写的台词", "", "w"]);

  const picking = p.pick(tap({ kind: "video" })); // 换视频会清空已写的台词 is up
  await settle();
  p.setData({ busy: true }); // sent meanwhile
  held.success({ tapIndex: 0 });
  await picking;
  assert.deepEqual([chosen, p.data.script, p.data.source.id], [0, "自己写的台词", "w"]);

  held = undefined;
  p.setData({ busy: false, processing: "正在添加…" }); // a file on its way: not the moment for another
  await p.pick(tap({ kind: "video" }));
  p.setData({ processing: "", loading: true });
  await p.pick(tap({ kind: "video" }));
  assert.deepEqual([held, chosen, p.data.script], [undefined, 0, "自己写的台词"]);
});

test("声音: the answer 保留现在的 keeps the words and the video; a sheet closed without one does too", async () => {
  const { h, p } = await open("sound.ts", { action: "translate", asset: "v" });
  const on = drawn("pages/mix/sound.wxml", p);
  let chosen = 0;
  h.service("../pages/mix/source").pickVideo = async () => (chosen++, { ...video(8), id: "x" });
  on.tap("逐句翻译");
  on.type("textarea", "自己写的台词");
  for (const answer of [(o) => o.success({ tapIndex: 1 }), (o) => o.fail({ errMsg: "showActionSheet:fail cancel" })]) {
    h.wx.showActionSheet = answer;
    await p.pick(tap({ kind: "video" }));
    assert.deepEqual([chosen, p.data.script, p.data.source.id, p.data.processing], [0, "自己写的台词", "v", ""]);
  }
});

test("去字幕: back at one's own box, the picture shown is one from the stretch of time it is for", async () => {
  const { p, asked } = await open("remove-subtitles.ts", { asset: "v" });
  p.select(tap({ mode: "patch" }));
  p.toggleTime({ detail: { value: true } });
  p.change(slide("start", 40)); // only from 4.0 s on: the picture at 1.0 s is not of it
  await settle();
  assert.deepEqual([p.data.start, p.data.at, p.data.partial], [40, 40, true]);
  p.select(tap({ mode: "auto" }));
  await p.change(slide("at", 10)); // looked elsewhere meanwhile
  assert.equal(p.data.at, 10);
  const before = asked.filter((path) => path === "/mix/subtitle-frame").length;
  p.select(tap({ mode: "patch" }));
  await settle();
  assert.deepEqual([p.data.at, asked.filter((path) => path === "/mix/subtitle-frame").length - before], [40, 1]);
  p.select(tap({ mode: "auto" }));
  p.select(tap({ mode: "patch" })); // already inside it: not read again
  await settle();
  assert.equal(asked.filter((path) => path === "/mix/subtitle-frame").length - before, 1);
});

test("截帧: closed before the video is read it sets nothing; a picture of no known size starts an upright video", async () => {
  const h = harness(), p = h.page("mix", "still.ts");
  await h.api.signIn();
  let release, seen = 0;
  const file = { id: "v", data: { type: "video/mp4", duration: 10, url: "/m/v.mp4" } };
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    if (path === "/assets/v") return void (release = () => o.success({ statusCode: 200, data: file }));
    if (path === "/mix/config") return o.success({ statusCode: 200, data: { stills: true } });
    if (path === "/assets/v/frame") return o.success({ statusCode: 201, data: { id: "s", data: { type: "image/jpeg", url: "/m/s.jpg" } } });
    o.success({ statusCode: 200, data: {} });
  };
  p.id = "v";
  const set = p.setData.bind(p);
  p.setData = (d, done) => (seen += "source" in d || "loadError" in d ? 1 : 0, set(d, done));
  const loading = p.load();
  await settle();
  p.destroyed = true; // closed while the video was being read
  seen = 0;
  release();
  await loading;
  assert.equal(seen, 0);

  p.destroyed = false;
  const again = p.load();
  await settle();
  release();
  await again;
  p.visible = true;
  await p.use();
  assert.deepEqual(plain([h.wx.getStorageSync("edit-draft").ratio, h.wx.getStorageSync("edit-draft").assets, h.nav.map((n) => n.url)]), ["9:16", ["s"], ["/pages/create/index?kind=video"]]);
});

test("字幕: the keyboard stays with the line being typed in, which sits clear of the bar below; typing sets that line's words only", async () => {
  const { p } = await open("subtitles.ts", { asset: "v" });
  p.show([{ text: "第一句", start: 0, end: 2 }, { text: "第二句", start: 2, end: 4 }, { text: "", start: 4, end: 6 }], 0);
  const on = (type, index, value) => ({ type, currentTarget: { dataset: { index } }, detail: { value } });
  p.selectLine(on("focus", 2));
  assert.deepEqual([p.data.focus, p.data.active, p.data.at], [2, 2, 4]);
  const sets = [], set = p.setData.bind(p);
  p.setData = (d, done) => (sets.push(Object.keys(d)), set(d, done));
  p.editLine(on("input", 2, "第三句\n"));
  p.editLine(on("input", 2, "第三句 ")); // the same words again: nothing is written back
  assert.deepEqual([sets.length, sets[0].includes("lines"), sets[0].includes("lines[2].text"), p.data.lines[2].text, p.data.shown, p.data.preview], [1, false, true, "第三句 ", 3, "第三句 "]);
  p.leaveLine(on("blur", 1)); // another line's: not the one that has it
  assert.equal(p.data.focus, 2);
  p.leaveLine(on("blur", 2));
  assert.equal(p.data.focus, -1);
  p.selectLine(on("tap", 0)); // its time tapped: the picture goes there, no keyboard comes
  assert.deepEqual([p.data.focus, p.data.active], [-1, 0]);
  const fs = require("node:fs");
  assert.match(fs.readFileSync("pages/mix/subtitles.wxml", "utf8"), /bindblur="leaveLine"[^>]*cursor-spacing="130"/);
});
