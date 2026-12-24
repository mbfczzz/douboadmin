const test = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// The stills to choose a moment by: read once the slider rests, kept, and
// never one the slider has already left.
function open(reply) {
  let due = null;
  const h = harness({ setTimeout: (fn) => ((due = fn), 1), clearTimeout: () => (due = null) });
  const c = h.component("pages/mix/frame"), asked = [], told = [];
  h.service("request").request = async (_path, _method, body) => (asked.push(body.at), reply(body.at));
  Object.assign(c.data, { source: null, at: 0, frames: true });
  c.triggerEvent = (name, detail) => told.push([name, detail.at]);
  const rest = async () => { const fn = due; due = null; await fn?.(); };
  c.read(0, 0); // no video yet: nothing is asked
  return { h, c, asked, told, rest, slide: (value) => ({ detail: { value } }) };
}

test("a still is read when the slider rests, and an older reply never replaces it", async () => {
  const waiting = {};
  const { c, asked, told, rest, slide } = open((at) => new Promise((done) => (waiting[at] = () => done({ image: "still-" + at }))));
  c.load("v");
  c.changing(slide(12)); c.changing(slide(20));
  assert.deepEqual([asked.length, c.data.now], [0, "2.0"]);
  c.change(slide(20));
  const first = rest();
  c.change(slide(31));
  const second = rest();
  waiting[3.1](); await second;
  waiting[2](); await first;
  assert.deepEqual([asked, c.data.image, c.data.loading], [[2, 3.1], "still-3.1", false]);
  assert.deepEqual(told.at(-1), ["at", 3.1]);
  c.change(slide(31));
  await rest();
  assert.equal(asked.length, 2, "kept");
});

test("a video opens at the moment given, and the slider never passes its last frame", async () => {
  const { c, asked, rest } = open((at) => ({ image: "still-" + at }));
  Object.assign(c.data, { source: { id: "v", data: { duration: 11.1 } }, at: 3.2 });
  c.open();
  assert.deepEqual([c.data.value, c.data.now, c.data.last, c.data.seconds], [32, "3.2", 110, 11.1]);
  await rest();
  c.open(); // attached and observed: once
  await rest();
  assert.deepEqual(asked, [3.2]);
});

test("a still that cannot be read leaves the last one and the time usable; without the server's stills none is asked", async () => {
  let fails = false;
  const { c, asked, rest, slide } = open((at) => { if (fails) throw new Error("busy"); return { image: "still-" + at }; });
  c.load("v");
  c.change(slide(10)); await rest();
  fails = true;
  c.change(slide(40)); await rest();
  assert.deepEqual([c.data.image, c.data.missed, c.data.now], ["still-1", true, "4.0"]);
  c.data.frames = false;
  c.change(slide(50)); await rest();
  assert.equal(asked.length, 2);
});

// The same cases as server mixrender TestEveryLineOfACaptionFits: the preview
// breaks a line where the video will.
test("a subtitle breaks as it will be burned in, and every line of it fits", () => {
  const { broken } = harness().service("../pages/mix/frame/shape");
  const cases = [
    [10.6, "我等了你很久，外面一直在下雨，路上滑。", "我等了你很久，外面/一直在下雨，路上滑。"],
    [15.8, "我等了你很久，外面一直在下雨，路上滑。", "我等了你很久，/外面一直在下雨，路上滑。"],
    [15.8, "你走吧……我不会再回头了，真的不会了。", "你走吧……我不会再回头了，/真的不会了。"],
    [10.6, "她说：“这件毛领大衣真的特别好看！”然后就买了两件", "她说：“这件毛领大/衣真的特别好看！”/然后就买了两件"],
    [15.8, "那一年——我还记得很清楚——我们第一次来到海边看日出，风很大，浪也很高。", "那一年——我还记得很清楚——/我们第一次来到海边看日出，/风很大，浪也很高。"],
    [10.6, "I have been waiting for you here since yesterday evening", "I have been waiting/for you here since/yesterday evening"],
    [10.6, "新款大衣只要¥1299.99包邮到家", "新款大衣只要/¥1299.99包邮到家"],
  ];
  const size = (line) => Array.from(line).reduce((n, c) => n + (c < "\u2014" && c !== "·" ? 0.55 : 1), 0);
  const bare = (text) => text.replace(/[ \n]/g, "");
  for (const [fit, text, want] of cases) {
    assert.equal(broken(text, fit).replace(/\n/g, "/"), want);
    for (let n = 5; n < 30; n += 0.7) {
      const lines = broken(text, n).split("\n");
      assert.ok(lines.every((line) => line && size(line) <= n), JSON.stringify([n, lines]));
      assert.equal(bare(lines.join("")), bare(text));
    }
  }
  assert.equal(broken("看" + "a".repeat(30), 10.6), ["看", "a".repeat(19), "a".repeat(11)].join("\n"), "a word wider than the picture");
  assert.equal(broken("短句", 10), "短句");
  // An emoji put together of several, one with a skin tone, a letter with an accent: one sign, never ended inside (server joined).
  const family = "👨\u200d👩\u200d👧", wave = "👋🏽";
  for (const text of ["今天我们一家人" + family + "去公园玩了一整天", "跟大家打个招呼" + wave + wave + wave + "欢迎来到我的直播间", "他说café很好喝re\u0301sume\u0301也写好了"]) {
    for (let fit = 1; fit <= 14; fit += 0.5) { // narrower than the sign itself, too
      for (const line of broken(text, fit).split("\n")) {
        const all = Array.from(line), first = all[0].codePointAt(0), last = all[all.length - 1];
        assert.ok(last !== "\u200d" && first !== 0x200d && first !== 0xfe0f && !(first >= 0x1f3fb && first <= 0x1f3ff) && first !== 0x301, JSON.stringify([text, fit, line]));
      }
    }
  }
  assert.equal(broken("一家人" + family, 6), "一家人" + family, "the three of them take the room of three");
  // A sign wider than the line is not taken apart: alone it stays whole, in a sentence it has a line of its own (as the server's).
  const four = family + "\u200d👦";
  for (const [text, want] of [
    [four, four], ["好" + four + "好", ["好", four, "好"].join("\n")], [family + family, family + "\n" + family],
    ["一家人" + family, ["一家", "人", family].join("\n")], ["re\u0301sume\u0301", ["re\u0301s", "ume\u0301"].join("\n")],
  ]) assert.equal(broken(text, 2), want, text);
});

test("the picture keeps its shape on any phone, and its subtitle the size it has in the video", () => {
  const h = harness(), { shapeOf, wrap } = h.service("../pages/mix/frame/shape");
  for (const [windowWidth, windowHeight] of [[320, 568], [375, 812], [430, 932]]) {
    h.wx.getWindowInfo = () => ({ windowWidth, windowHeight, screenHeight: windowHeight, safeArea: { bottom: windowHeight - 34 } });
    for (const ratio of [9 / 16, 1, 16 / 9]) for (const tall of [false, true]) {
      const { screen, width, height, font } = shapeOf(ratio, tall);
      assert.ok(width <= windowWidth - 32 && height <= screen, JSON.stringify([windowWidth, ratio, tall]));
      assert.ok(Math.abs(width / height - ratio) < 0.02 * ratio);
      assert.ok(Math.abs(font / Math.min(width, height) - (ratio < 1 ? 41 : 37) / 720) < 0.002, "as 720P comes out");
    }
  }
  const text = "我等了你很久，外面一直在下雨，路上滑。", tall = shapeOf(9 / 16);
  assert.equal(wrap(text, tall, "classic normal bottom").split("\n").length, 2);
  assert.equal(wrap(text, tall, "box small middle"), text);
  assert.equal(wrap(text, tall, "bold large top"), "我等了你很久，外面\n一直在下雨，路上滑。");
  assert.equal(wrap(text, shapeOf(0), "classic"), text, "no size known yet");
});

test("the shape the picture itself has is taken over what the file said, once", () => {
  const { c } = open(() => ({ image: "" }));
  c.shape(9 / 16); // as recorded: upright
  c.seen({ detail: { width: 1920, height: 1080 } });
  const lying = c.data.box;
  assert.ok(Math.abs(c.data.ratio - 16 / 9) < 1e-9 && lying.width > lying.height);
  c.seen({ detail: { width: 1921, height: 1080 } }); // the same shape, read off another still
  c.seen({ detail: { width: 0, height: 0 } }); // one that did not load
  assert.equal(c.data.box, lying);
});

test("a subtitle at the top is not under the buttons, which can also take another video", () => {
  const { c, told } = open(() => ({ image: "" })), sees = c.observers["caption, look, box"];
  const box = { screen: 260, width: 146, height: 260, font: 8 };
  sees.call(c, "你终于来了", "bold large top", box);
  assert.deepEqual([c.data.said, c.data.low], ["你终于来了", true]);
  sees.call(c, "你终于来了", "classic normal bottom", box);
  assert.equal(c.data.low, false);
  c.another(); c.play();
  assert.deepEqual(told.map(([name]) => name), ["swap", "play"]);
});
