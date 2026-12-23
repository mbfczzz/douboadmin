const test = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// A clock the preview's timers run on.
function clock() {
  let now = 0, seq = 0;
  const due = new Map();
  const add = (fn, ms, every) => (due.set(++seq, { fn, at: now + ms, every }), seq);
  return {
    Date: { now: () => now },
    setTimeout: (fn, ms) => add(fn, ms),
    clearTimeout: id => due.delete(id),
    setInterval: (fn, ms) => add(fn, ms, ms),
    clearInterval: id => due.delete(id),
    tick(ms) {
      const end = now + ms;
      for (;;) {
        const next = [...due.entries()].sort((a, b) => a[1].at - b[1].at)[0];
        if (!next || next[1].at > end) break;
        const [id, t] = next;
        if (t.every) due.set(id, { ...t, at: t.at + t.every });
        else due.delete(id);
        now = t.at;
        t.fn();
      }
      now = end;
    },
    waiting: () => due.size,
  };
}
function stage(props) {
  const time = clock(), h = harness(time), c = h.component("pages/mix/stage"), cuts = [];
  let view = () => {};
  Object.assign(c.data, { shots: [], assets: [], demo: [], look: "", ratio: "9:16", caption: "", scanning: false, size: "hero" }, props);
  c.triggerEvent = (name, detail) => name === "cut" && cuts.push(detail.index);
  c.createIntersectionObserver = () => ({ relativeToViewport() { return this; }, observe: (_, fn) => (view = fn), disconnect() {} });
  c.lifetimes.attached.call(c);
  const fx = () => Array.from(c.data.layers, l => l.fx); // host arrays: the page runs in its own realm
  const set = more => (Object.assign(c.data, more), c.refresh()); // as the observer does
  const onScreen = intersectionRatio => view({ intersectionRatio });
  return { c, time, cuts, fx, set, onScreen };
}
const demo = ["/1", "/2", "/3", "/4", "/5"];

test("踩点快剪 cuts its photos on its pace: punch zooms, hard cuts, a white flash every 4th", () => {
  const { c, time, fx } = stage({ demo, look: "beat" });
  assert.deepEqual([c.data.at, fx()], [0, ["cut"]]);
  const seen = [];
  for (let i = 0; i < 5; i++) {
    time.tick(1400);
    seen.push(fx().at(-1));
  }
  assert.deepEqual(seen, ["punch", "cut", "punch", "flash", "fade"], "the loop starts over with a fade");
  assert.equal(c.data.flashes.length, 1);
});

test("a slide pushes the last picture out; materials beat the examples", () => {
  const { c, time, fx, set } = stage({ demo, look: "outfit" });
  time.tick(2000);
  time.tick(2000);
  assert.deepEqual(fx(), ["out-left", "left"], "穿搭展示 slides every 2nd cut");
  set({ assets: [{ isImage: true, data: { url: "/mine" } }, { data: { url: "/v.mp4", thumbnailUrl: "/cover" } }, { data: { url: "/bare.mp4" } }] });
  assert.equal(c.data.layers.at(-1).src, "/mine");
  time.tick(2000);
  assert.equal(c.data.layers.at(-1).src, "/cover", "a video by its cover; one without a picture is skipped");
  time.tick(2000);
  assert.equal(c.data.layers.at(-1).src, "/mine");
});

test("a plan plays each cut for its own time with its words; editing words plays on", () => {
  const shots = [{ src: "/a", seconds: 2, text: "店门开了" }, { src: "/b", seconds: 0.5, text: "热汤" }, { src: "", seconds: 3, text: "" }];
  const { c, time, cuts, set } = stage({ shots, size: "plan", caption: "classic", look: "food" });
  assert.deepEqual(Array.from(c.data.bars), [2, 0.5, 3]);
  assert.equal(c.data.text, "店门开了");
  time.tick(1999);
  assert.equal(c.data.at, 0);
  time.tick(1);
  assert.deepEqual([c.data.at, c.data.text, cuts], [1, "热汤", [0, 1]], "the list hears every cut, the first too");
  const key = c.data.layers.at(-1).key;
  set({ shots: shots.map((s, i) => (i === 1 ? { ...s, text: "一锅热汤" } : s)) });
  assert.deepEqual([c.data.layers.at(-1).key, c.data.text], [key, "一锅热汤"]);
  c.seek({ currentTarget: { dataset: { i: 2 } } });
  assert.deepEqual([c.data.at, c.data.layers.at(-1).src, cuts.at(-1)], [2, "", 2], "a cut without a picture still keeps its time");
  const tick = c.data.tick;
  c.seek({ currentTarget: { dataset: { i: 2 } } });
  assert.notEqual(c.data.tick, tick, "the playing cut, tapped, fills its bar from the start");
  set({ shots: shots.slice(0, 2) });
  assert.deepEqual([c.data.at, Array.from(c.data.bars), cuts.at(-1)], [0, [2, 0.5], 0], "a changed plan starts over, and the list hears it");
});

test("paused, hidden or off screen it holds the cut and goes on with the time left", () => {
  const { c, time, onScreen } = stage({ demo, look: "mood" });
  time.tick(1000);
  c.toggle();
  time.tick(60000);
  assert.deepEqual([c.data.paused, c.data.at], [true, 0]);
  c.toggle();
  time.tick(2199);
  assert.equal(c.data.at, 0);
  time.tick(1);
  assert.equal(c.data.at, 1, "3.2 s in all");
  c.pageLifetimes.hide.call(c);
  time.tick(60000);
  assert.deepEqual([c.data.at, c.data.held], [1, true], "its bar and drift hold too");
  c.pageLifetimes.show.call(c);
  time.tick(3200);
  assert.deepEqual([c.data.at, c.data.held], [2, false]);
  onScreen(0);
  time.tick(60000);
  assert.deepEqual([c.data.at, c.data.held], [2, true], "scrolled away it holds");
  onScreen(0.4);
  time.tick(3200);
  assert.deepEqual([c.data.at, c.data.held], [3, false]);
  c.lifetimes.detached.call(c);
  assert.equal(time.waiting(), 0);
});

test("reading the materials flips through them quickly and says what it is doing", () => {
  const { c, time, fx, set } = stage({ assets: [{ isImage: true, data: { url: "/x" } }, { isImage: true, data: { url: "/y" } }], look: "mood" });
  set({ scanning: true });
  const notes = [c.data.note];
  for (let i = 0; i < 8; i++) {
    time.tick(600);
    assert.equal(fx().at(-1), "cut");
    notes.push(c.data.note);
  }
  assert.deepEqual([...new Set(notes)], ["正在看素材", "挑出好看的画面", "排镜头和节奏"]);
  c.toggle();
  assert.equal(c.data.paused, false, "no pausing while it reads");
  set({ scanning: false });
  assert.equal(c.data.note, "");
});

test("with one picture, or none, the notes still go on while AI reads", () => {
  const { c, time, set } = stage({ assets: [{ isImage: true, data: { url: "/x" } }] });
  set({ scanning: true });
  assert.equal(c.data.note, "正在看素材");
  time.tick(2400);
  assert.equal(c.data.note, "挑出好看的画面");
  set({ assets: [{ data: { url: "/bare.mp4" } }] });
  assert.deepEqual([c.data.layers.length, c.data.note], [0, "挑出好看的画面"], "no picture: still a note, never an empty pill");
  time.tick(2400);
  assert.equal(c.data.note, "排镜头和节奏");
  c.pageLifetimes.hide.call(c);
  time.tick(9600);
  assert.equal(c.data.note, "排镜头和节奏", "a hidden page is left alone");
  c.lifetimes.detached.call(c);
  assert.equal(time.waiting(), 0);
});

test("one picture holds still; none shows nothing", () => {
  const { c, time, set } = stage({ demo: ["/only"] });
  time.tick(10000);
  assert.deepEqual([c.data.at, time.waiting()], [0, 0]);
  set({ demo: [] });
  assert.equal(c.data.layers.length, 0);
});
