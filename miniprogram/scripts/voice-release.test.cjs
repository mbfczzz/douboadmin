const { test } = require("node:test");
const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const { harness } = require("./harness.cjs");
const { mic, voice, socket, touch, settle, recorded } = require("./voice-fixture.cjs");

async function setup(timers = {}) {
  const h = harness(timers);
  await h.api.signIn();
  return { h, m: mic(h), s: socket(h), ...voice(h) };
}

const lastFrame = { frameBuffer: new Uint8Array([1]).buffer, isLastFrame: true };

test("the mic key retains a hit area through the recording layout change", () => {
  const source = readFileSync("components/voice-input/index.wxss", "utf8");
  const key = source.match(/\.voice-key\.is-hidden\s*{([^}]+)}/)[1];
  assert.doesNotMatch(key, /(?:width|height):\s*0\b|display:\s*none|pointer-events:\s*none|visibility:\s*hidden/);
  const wxml = readFileSync("components/voice-input/index.wxml", "utf8");
  assert.match(wxml, /<view class="voice-row" bindtouchend="end" bindtouchcancel="cancel">/);
});

test("release with no changed touch stops once and takes the timer off screen immediately", async () => {
  const cleared = [];
  const { c, m, s, words, busy } = await setup({ setInterval: () => 17, clearInterval: (id) => cleared.push(id) });
  c.touchKey(touch("touchstart"));
  await c.holdMic();
  m.start();
  s.open();
  c.end({ type: "touchend", touches: [], changedTouches: [] });
  assert.deepEqual([c.data.state, m.stops, ...cleared], ["stopping", 1, 17]);
  c.end(touch("touchend"));
  assert.equal(m.stops, 1);
  m.frame(lastFrame);
  m.stop(recorded);
  s.message({ data: '{"text":"这句话保留下来"}' });
  await settle();
  assert.deepEqual([c.data.state, words, busy], ["", ["这句话保留下来"], [true, false]]);
});

test("a later press recovers a lost release without starting a second recording", async () => {
  const { c, m } = await setup();
  await c.start(touch("touchstart"));
  m.start();
  await c.start(touch("touchstart", 2, 200, 300, [1, 2]));
  c.cancel(touch("touchcancel", 2, 200, 300, [1]));
  assert.deepEqual([c.data.state, m.stops], ["recording", 0]);
  await c.start(touch("touchstart")); // the OS reused the identifier after dropping the previous release
  assert.deepEqual([c.data.state, m.stops, m.started.length], ["stopping", 1, 1]);
  m.frame(lastFrame);
  m.stop({ ...recorded, duration: 100 });
  assert.equal(c.data.state, "");
});

test("when the original touch disappears on move, its last cancel position is honored", async () => {
  const { c, m, s } = await setup();
  await c.start(touch("touchstart"));
  m.start();
  c.move(touch("touchmove", 1, 110));
  c.move(touch("touchmove", 2));
  assert.deepEqual([c.data.state, m.stops, s.closes], ["", 1, 1]);
  m.stop(recorded);
});

test("the recording limit and missing stop callback each end their respective state", async () => {
  const timers = new Map();
  let clock, now = Date.now();
  class TestDate extends Date { static now() { return now; } }
  const { c, m, busy } = await setup({
    Date: TestDate,
    setInterval: (fn) => { clock = fn; return 1; },
    setTimeout: (fn, ms) => { timers.set(ms, fn); return ms; },
    clearTimeout: (id) => timers.delete(id),
  });
  await c.start(touch("touchstart"));
  m.start();
  now += 60000;
  clock();
  assert.deepEqual([c.data.state, m.stops], ["stopping", 1]);
  now += 3200;
  timers.get(3200)();
  assert.deepEqual([c.data.state, busy.at(-1)], ["", false]);
  await c.start(touch("touchstart", 2));
  assert.equal(m.started.length, 2);
  c.abandon();
  m.start();
  m.stop(recorded);
});

test("release before native start handles a synchronous stop failure and can record again", async () => {
  const { c, m, busy } = await setup();
  const stop = m.recorder.stop;
  m.recorder.stop = () => { throw new Error("recorder unavailable"); };
  await c.start(touch("touchstart"));
  c.end(touch("touchend"));
  assert.equal(c.data.state, "stopping");
  m.start();
  assert.deepEqual([c.data.state, busy.at(-1)], ["", false]);
  m.recorder.stop = stop;
  await c.start(touch("touchstart"));
  m.start();
  c.cancel(touch("touchcancel"));
  m.stop(recorded);
  assert.deepEqual([m.started.length, m.stops, c.data.state], [2, 1, ""]);
});

test("an interrupted recorder can report stop twice before its final frame without keeping a stale timer", async () => {
  const grace = [];
  const { c, m, s, words } = await setup({
    setTimeout: (fn, ms) => { if (ms === 250) grace.push(fn); return setTimeout(fn, ms); },
  });
  await c.start(touch("touchstart"));
  m.start();
  s.open();
  c.end(touch("touchend"));
  m.stop(recorded);
  m.stop({ ...recorded, duration: 50 });
  assert.equal(grace.length, 1);
  m.frame(lastFrame);
  s.message({ data: '{"text":"只回填一次"}' });
  await settle();
  grace[0]();
  assert.deepEqual([c.data.state, words], ["", ["只回填一次"]]);
});
