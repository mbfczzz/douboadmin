const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const settle = async () => { for (let i = 0; i < 10; i++) await new Promise(setImmediate); };
const touch = (y, id = 1) => ({ touches: [{ clientY: y, identifier: id }], changedTouches: [{ clientY: y, identifier: id }] });
// WeChat's recorder: it says when it starts (onStart) and stops (onStop).
function mic(h, granted = true) {
  const m = { started: [], stops: 0 };
  h.wx.getRecorderManager = () => ({ onStart: (f) => (m.start = f), onStop: (f) => (m.stop = f), onError: (f) => (m.error = f), onInterruptionBegin: (f) => (m.interrupt = f), start: (o) => m.started.push(o), stop: () => m.stops++ });
  h.wx.getSetting = (o) => o.success({ authSetting: { "scope.record": granted } });
  return m;
}
function voice(h) {
  const c = h.component("components/voice-input");
  const words = [], busy = [];
  c.triggerEvent = (name, detail) => (name === "text" ? words.push(detail.text) : busy.push(detail.busy));
  return { c, words, busy };
}

// 按住 说话: held, a minute at most (16 kHz MP3); let go: the words come back
// as "text"; up past the line over the bar and let go: dropped (its late stop
// swallowed, not taken for the next); under a second: too short.
test("hold to talk turns the words into text", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h);
  const toasts = [], sent = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  h.wx.uploadFile = (o) => (sent.push(o.url), o.success({ statusCode: 200, data: JSON.stringify({ text: "帮我做一条探店视频" }) }));
  const { c, words, busy } = voice(h);
  c.barTop = 700;
  await c.start(touch(720));
  m.start();
  assert.equal(c.data.state, "recording");
  assert.deepEqual([m.started[0].duration, m.started[0].sampleRate], [60000, 16000]);
  c.move(touch(650)); // 50 px over the bar: not yet
  assert.equal(c.data.state, "recording");
  c.move(touch(620)); // past the line
  assert.equal(c.data.state, "cancel");
  c.end(touch(620));
  assert.deepEqual([c.data.state, m.stops], ["", 1]);
  await c.start(touch(720)); // pressed again before the dropped one has stopped
  assert.equal(m.started.length, 1, "waits for the old one");
  m.stop({ tempFilePath: "dropped.mp3", duration: 3000 }); // swallowed
  assert.deepEqual([words.length, sent.length], [0, 0]);

  await c.start(touch(720));
  m.start();
  c.end(touch(700, 2)); // another finger let go: still held
  assert.equal(c.data.state, "recording");
  c.end(touch(715));
  m.stop({ tempFilePath: "said.mp3", duration: 3200 });
  await settle();
  assert.deepEqual(words, ["帮我做一条探店视频"]);
  assert.match(sent[0], /\/api\/speech\/transcribe$/);
  assert.equal(c.data.state, "");
  assert.equal(busy[busy.length - 1], false);

  await c.start(touch(720));
  c.end(touch(720)); // a tap: let go before it started — stopped once it does
  const before = m.stops; // nothing sent to a recorder not started yet
  m.start();
  assert.equal(m.stops, before + 1, "the stop asked early is sent on start");
  m.stop({ tempFilePath: "short.mp3", duration: 400 });
  assert.equal(toasts.pop(), "说话时间太短");

  h.wx.uploadFile = (o) => o.success({ statusCode: 200, data: JSON.stringify({ text: "" }) });
  await c.start(touch(720));
  m.start();
  c.end(touch(720));
  m.stop({ tempFilePath: "quiet.mp3", duration: 2000 });
  await settle();
  assert.equal(toasts.pop(), "没有听清，请再说一次");

  await c.start(touch(720)); // the minute ends while over the ×: as cancelled
  m.start();
  c.move(touch(600));
  m.stop({ tempFilePath: "minute.mp3", duration: 60000 });
  await settle();
  assert.deepEqual([c.data.state, words.length], ["", 1]);
});

// The microphone is asked for before a press records (WeChat's dialog would
// take the finger off the bar); refused, the way to settings is offered.
test("the microphone is asked for before the first press", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h, false);
  const toasts = [], modals = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  h.wx.showModal = (o) => modals.push(o.title);
  h.wx.authorize = (o) => o.success();
  const { c } = voice(h);
  await c.start(touch(720));
  assert.deepEqual([m.started.length, c.data.state, toasts[0]], [0, "", "已允许使用麦克风，请按住说话"]);
  c.end(touch(720));
  await c.start(touch(720));
  assert.equal(m.started.length, 1, "allowed: the next press records");

  const h2 = harness();
  await h2.api.signIn();
  const m2 = mic(h2, false);
  const modals2 = [];
  h2.wx.showModal = (o) => modals2.push(o.title);
  h2.wx.authorize = (o) => o.fail({ errMsg: "authorize:fail auth deny" });
  const v = voice(h2);
  await v.c.start(touch(720));
  assert.deepEqual([m2.started.length, modals2], [0, ["需要麦克风权限"]]);
});

// The Agent: the toggle shows only while recognition is set up; the words
// join what is written (within the limit) and the keyboard comes back; text
// put in from elsewhere (a quick reply) brings the keyboard back too.
test("Agent puts the words said into its input", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const wxml = require("node:fs").readFileSync("pages/agent/index.wxml", "utf8");
  assert.match(wxml, /wx:if="\{\{voiceReady\}\}" class="voice-toggle /);
  page.setData({ prompt: "开场用门头", limit: 12, voiceMode: false, typing: true });
  page.toggleVoice();
  assert.deepEqual([page.data.voiceMode, page.data.typing], [true, false]);
  page.voiceBusy({ detail: { busy: true } }); // held or turning into text
  page.toggleVoice();
  assert.equal(page.data.voiceMode, true, "the words on their way are not lost");
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  page.voiceText({ detail: { text: "再加招牌菜特写" } });
  assert.deepEqual([page.data.prompt, page.data.voiceMode, page.data.voiceBusy], ["开场用门头 再加招牌菜特", false, false]);
  assert.match(toasts[0], /超出 12 字/);
  page.setData({ voiceMode: true });
  page.quick({ currentTarget: { dataset: { value: "改成 30 秒" } } });
  assert.deepEqual([page.data.prompt, page.data.voiceMode], ["改成 30 秒", false]);
});

// As WeChat sends them: touchend's touches still list the fingers left down;
// a second finger lifting does not end the recording held by the first.
test("a second finger lifting leaves the recording alone", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h);
  const { c } = voice(h);
  await c.start(touch(720, 1));
  m.start();
  c.end({ type: "touchend", changedTouches: [{ clientY: 700, identifier: 2 }], touches: [{ clientY: 720, identifier: 1 }] });
  c.cancel({ type: "touchcancel", changedTouches: [{ clientY: 700, identifier: 2 }], touches: [{ clientY: 720, identifier: 1 }] });
  assert.deepEqual([c.data.state, m.stops], ["recording", 0]);
});

// WeChat never answering a stop (some phones, an interruption) does not
// leave the microphone stuck: after a few seconds it is taken back.
test("a microphone WeChat never answers is taken back", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h);
  const { record, stop } = h.service("microphone");
  const one = { stopped() {}, failed() {} }, two = { stopped() {}, failed() {} };
  const now = Date.now;
  record(one, {});
  m.start();
  stop(one); // asked to stop; no onStop ever comes
  assert.throws(() => record(two, {}), /还在结束/);
  Date.now = () => now() + 4000;
  try {
    record(two, {});
  } finally {
    Date.now = now;
  }
  assert.equal(m.started.length, 2);
});

// The 按住说话 switched off on the server: the keyboard comes back.
test("voice input switched off brings the keyboard back", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  page.setData({ voiceMode: true, voiceReady: true });
  h.api.request = async () => ({ models: [], voiceInput: false });
  const cache = h.service("../utils/config-cache");
  cache.clearConfig?.();
  await page.loadModels();
  assert.deepEqual([page.data.voiceReady, page.data.voiceMode], [false, false]);
});
