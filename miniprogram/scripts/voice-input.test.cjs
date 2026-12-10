const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const settle = async () => { for (let i = 0; i < 10; i++) await new Promise(setImmediate); };
// WeChat's recorder: it says when it starts (onStart) and stops (onStop).
function mic(h, granted = true) {
  const m = { started: [], stops: 0 };
  h.wx.getRecorderManager = () => ({ onStart: (f) => (m.start = f), onStop: (f) => (m.stop = f), onError: (f) => (m.error = f), onInterruptionBegin: (f) => (m.interrupt = f), start: (o) => m.started.push(o), stop: () => m.stops++ });
  h.wx.getSetting = (o) => o.success({ authSetting: { "scope.record": granted } });
  return m;
}
function voice(h, c = h.component("components/voice-input")) {
  const words = [], busy = [];
  let closed = 0;
  c.triggerEvent = (name, detail) => (name === "text" ? words.push(detail.text) : name === "close" ? closed++ : busy.push(detail.busy));
  const remount = () => {
    c.lifetimes.detached.call(c);
    c.setData({ state: "starting", clock: "0:00", left: 0 });
    c.lifetimes.attached.call(c);
    return settle();
  };
  return { c, words, busy, closed: () => closed, mount: () => (c.lifetimes.attached.call(c), settle()), remount };
}

// Tap-to-record inline bar: starts on mount (up to 60s, 16 kHz MP3); × drops
// it (swallowing late stop); ✓ stops and turns the words into text; under 1s
// or empty speech says why and closes.
test("tap-to-record inline bar turns words into text and supports cancel", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h);
  const toasts = [], sent = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  h.wx.uploadFile = (o) => (sent.push(o.url), o.success({ statusCode: 200, data: JSON.stringify({ text: "帮我做一条探店视频" }) }));

  const v = voice(h);
  await v.mount();
  m.start();
  assert.equal(v.c.data.state, "recording");
  assert.deepEqual([m.started[0].duration, m.started[0].sampleRate], [60000, 16000]);
  v.c.cancel();
  assert.deepEqual([v.c.data.state, m.stops, v.closed()], ["", 1, 1]);
  m.stop({ tempFilePath: "dropped.mp3", duration: 3000 }); // swallowed
  assert.deepEqual([v.words.length, sent.length], [0, 0]);

  await v.remount();
  m.start();
  v.c.finish();
  m.stop({ tempFilePath: "said.mp3", duration: 3200 });
  await settle();
  assert.deepEqual(v.words, ["帮我做一条探店视频"]);
  assert.match(sent[0], /\/api\/speech\/transcribe$/);
  assert.equal(v.c.data.state, "");
  assert.equal(v.busy[v.busy.length - 1], false);
  assert.equal(v.closed(), 2);

  await v.remount();
  v.c.finish(); // tapped before onStart: stopped as soon as it starts
  const before = m.stops;
  m.start();
  assert.equal(m.stops, before + 1, "the stop asked early is sent on start");
  m.stop({ tempFilePath: "short.mp3", duration: 400 });
  assert.equal(toasts.pop(), "说话时间太短");
  assert.equal(v.closed(), 3);

  h.wx.uploadFile = (o) => o.success({ statusCode: 200, data: JSON.stringify({ text: "" }) });
  await v.remount();
  m.start();
  v.c.finish();
  m.stop({ tempFilePath: "quiet.mp3", duration: 2000 });
  await settle();
  assert.equal(toasts.pop(), "没有听清，请再说一次");
  assert.equal(v.closed(), 4);
});

// First tap without permission authorizes and immediately starts recording;
// refused closes the inline bar and offers settings.
test("permission granted on first tap starts recording immediately; refused closes bar", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h, false);
  h.wx.authorize = (o) => o.success();
  const v1 = voice(h);
  await v1.mount();
  assert.deepEqual([m.started.length, v1.c.data.state], [1, "recording"]);
  v1.c.cancel();
  m.stop({ tempFilePath: "drop.mp3", duration: 1500 });

  const h2 = harness();
  await h2.api.signIn();
  const m2 = mic(h2, false);
  const modals = [];
  h2.wx.showModal = (o) => modals.push(o.title);
  h2.wx.authorize = (o) => o.fail({ errMsg: "authorize:fail auth deny" });
  const v2 = voice(h2);
  await v2.mount();
  assert.deepEqual([m2.started.length, modals, v2.closed()], [0, ["需要麦克风权限"], 1]);
});

// Page hidden while recording drops it and closes the bar; while transcribing
// it stays open so the recognized words still arrive.
test("page hide drops active recording but keeps in-flight transcription", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h);
  let resolveUpload;
  h.wx.uploadFile = (o) => (resolveUpload = () => o.success({ statusCode: 200, data: JSON.stringify({ text: "后台识别完成" }) }));

  const v = voice(h);
  await v.mount();
  m.start();
  v.c.pageLifetimes.hide.call(v.c);
  assert.deepEqual([v.c.data.state, v.closed()], ["", 1]);
  m.stop({ tempFilePath: "hidden.mp3", duration: 2000 });

  await v.remount();
  m.start();
  v.c.finish();
  m.stop({ tempFilePath: "wait.mp3", duration: 2000 });
  await settle();
  assert.equal(v.c.data.state, "busy");
  v.c.pageLifetimes.hide.call(v.c);
  assert.equal(v.closed(), 1);
  resolveUpload();
  await settle();
  assert.deepEqual(v.words, ["后台识别完成"]);
  assert.equal(v.closed(), 2);
});

// The Agent: mic button shows inside the right side of the composer when
// voiceReady; tapping it enters inline recording; recognized words append
// (within the limit) and return to the text input; quick replies return too.
test("Agent inline voice button appends recognized words into its input", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const wxml = require("node:fs").readFileSync("pages/agent/index.wxml", "utf8");
  assert.match(wxml, /wx:if="\{\{voiceReady&&!busy\}\}" class="voice-btn"/);
  assert.doesNotMatch(wxml, /voice-toggle/);

  page.setData({ prompt: "开场用门头", limit: 12, voiceReady: true, voiceMode: false, typing: true });
  page.openVoice();
  assert.deepEqual([page.data.voiceMode, page.data.typing], [true, false]);
  page.voiceBusy({ detail: { busy: true } });
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  page.voiceText({ detail: { text: "再加招牌菜特写" } });
  assert.deepEqual([page.data.prompt, page.data.voiceMode, page.data.voiceBusy], ["开场用门头 再加招牌菜特", false, false]);
  assert.match(toasts[0], /超出 12 字/);

  page.setData({ voiceMode: true });
  page.closeVoice();
  assert.deepEqual([page.data.voiceMode, page.data.voiceBusy], [false, false]);

  page.setData({ voiceMode: true });
  page.quick({ currentTarget: { dataset: { value: "改成 30 秒" } } });
  assert.deepEqual([page.data.prompt, page.data.voiceMode], ["改成 30 秒", false]);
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

// Voice input switched off on the server: the text input comes back.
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
