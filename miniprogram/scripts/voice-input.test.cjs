const { test } = require("node:test");
const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const { harness } = require("./harness.cjs");

const settle = async () => { for (let i = 0; i < 6; i++) await new Promise(setImmediate); };

function mic(h, granted = true) {
  const m = { started: [], stops: 0 };
  h.wx.getRecorderManager = () => ({
    onStart: (f) => { m.start = f; },
    onStop: (f) => { m.stop = f; },
    onError: (f) => { m.error = f; },
    onInterruptionBegin() {},
    onFrameRecorded: (f) => { m.frame = f; },
    start: (o) => m.started.push(o),
    stop: () => m.stops++,
  });
  h.wx.getSetting = (o) => o.success({ authSetting: { "scope.record": granted } });
  return m;
}
function voice(h) {
  const c = h.component("components/voice-input"), words = [], busy = [], modes = [];
  c.setData({ available: true });
  c.triggerEvent = (name, detail) => {
    if (name === "text") words.push(detail.text);
    if (name === "busy") busy.push(detail.busy);
    if (name === "mode") modes.push(detail.active);
  };
  c.lifetimes.attached.call(c);
  return { c, words, busy, modes };
}
function socket(h) {
  const s = { sent: [], closes: 0 };
  h.wx.connectSocket = (o) => {
    s.options = o;
    return {
      onOpen: (f) => { s.open = f; },
      onMessage: (f) => { s.message = f; },
      onError: (f) => { s.error = f; },
      onClose: (f) => { s.closed = f; },
      send: (msg) => { s.sent.push(msg.data); msg.success(); },
      close: () => s.closes++,
    };
  };
  return s;
}
function touch(type, id = 1, y = 200, x = 300) {
  const changedTouches = [{ identifier: id, clientX: x, clientY: y }];
  return { type, changedTouches, touches: changedTouches };
}
const recorded = { duration: 2400, tempFilePath: "voice.mp3" };

test("holding the mic sends frames before release and waits for the final text", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h), s = socket(h), v = voice(h);
  assert.equal(m.started.length, 0);
  v.c.touchKey(touch("touchstart"));
  assert.equal(m.started.length, 0);
  await v.c.holdMic();
  m.start();
  const head = new Uint8Array([1, 2]).buffer, tail = new Uint8Array([3]).buffer;
  m.frame({ frameBuffer: head, isLastFrame: false });
  s.open();
  assert.match(s.options.url, /^wss:\/\/mbygkj\.com\/api\/speech\/stream$/);
  assert.match(s.options.header.Authorization, /^Bearer /);
  assert.deepEqual(s.sent, [head]);
  v.c.end(touch("touchend", 2));
  assert.equal(m.stops, 0);
  v.c.end(touch("touchend"));
  m.stop(recorded);
  m.frame({ frameBuffer: tail, isLastFrame: true });
  assert.deepEqual(s.sent, [head, tail, "finish"]);
  assert.equal(v.c.data.state, "working");
  assert.deepEqual(v.words, []);
  s.message({ data: JSON.stringify({ text: "帮我做一条探店视频" }) });
  await settle();
  assert.deepEqual(v.words, ["帮我做一条探店视频"]);
  assert.equal(v.c.data.state, "");
  assert.equal(v.busy.at(-1), false);
});

test("tapping the mic key changes mode without recording, dragging aborts tap, and wide pad records on hold", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h), s = socket(h), v = voice(h);
  v.c.touchKey(touch("touchstart"));
  v.c.endKey(touch("touchend"));
  assert.deepEqual([v.c.data.mode, m.started.length], [true, 0]);
  v.c.touchKey(touch("touchstart"));
  v.c.move(touch("touchmove", 1, 200, 260));
  v.c.endKey(touch("touchend", 1, 200, 260));
  assert.equal(v.c.data.mode, true);
  v.c.touchKey(touch("touchstart"));
  v.c.endKey(touch("touchend"));
  assert.equal(v.c.data.mode, false);
  v.c.toggleMode();
  await v.c.start(touch("touchstart"));
  m.start();
  s.open();
  v.c.end(touch("touchend"));
  m.frame({ frameBuffer: new Uint8Array([1]).buffer, isLastFrame: true });
  m.stop(recorded);
  s.message({ data: JSON.stringify({ text: "保留的文字" }) });
  await settle();
  assert.deepEqual(v.modes, [true, false, true, false]);
  assert.deepEqual(v.words, ["保留的文字"]);
});

test("sliding up cancels the socket and drops a late recorder result", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h), s = socket(h), v = voice(h);
  await v.c.start(touch("touchstart"));
  m.start();
  s.open();
  v.c.move(touch("touchmove", 1, 115));
  assert.equal(v.c.data.state, "cancel");
  v.c.end(touch("touchend", 1, 115));
  m.stop(recorded);
  assert.deepEqual([m.stops, s.closes, v.c.data.state, v.words.length], [1, 1, "", 0]);
  assert.deepEqual(s.sent, []);
});

test("releasing while permission is pending never starts recording", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h, false), v = voice(h);
  let allow;
  h.wx.authorize = (o) => { allow = o.success; };
  const start = v.c.start(touch("touchstart"));
  v.c.end(touch("touchend"));
  allow();
  await start;
  assert.equal(m.started.length, 0);
  await v.c.start(touch("touchstart"));
  assert.equal(m.started.length, 1);
  v.c.lifetimes.detached.call(v.c);
  m.start();
  m.stop(recorded);
});

test("a server with no WebSocket route uses the existing audio upload", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h), s = socket(h), v = voice(h);
  const uploads = [];
  h.wx.uploadFile = (o) => {
    uploads.push(o.url);
    o.success({ statusCode: 200, data: JSON.stringify({ text: "兼容转写" }) });
  };
  await v.c.start(touch("touchstart"));
  m.start();
  s.error();
  v.c.end(touch("touchend"));
  m.frame({ frameBuffer: new Uint8Array([1]).buffer, isLastFrame: true });
  m.stop(recorded);
  await settle();
  assert.match(uploads[0], /\/api\/speech\/transcribe$/);
  assert.deepEqual(v.words, ["兼容转写"]);
});

test("page hide cancels a held recording and retains an in-flight final result", async () => {
  const h = harness();
  await h.api.signIn();
  const m = mic(h), s = socket(h), v = voice(h);
  await v.c.start(touch("touchstart"));
  m.start();
  v.c.pageLifetimes.hide.call(v.c);
  m.stop(recorded);
  assert.equal(v.c.data.state, "");
  await v.c.start(touch("touchstart"));
  m.start();
  s.open();
  v.c.end(touch("touchend"));
  m.frame({ frameBuffer: new Uint8Array([1]).buffer, isLastFrame: true });
  m.stop(recorded);
  v.c.pageLifetimes.hide.call(v.c);
  s.message({ data: JSON.stringify({ text: "识别完成" }) });
  await settle();
  assert.deepEqual(v.words, ["识别完成"]);
});

test("Agent keeps the text composer and appends recognized words without sending", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const wxml = readFileSync("pages/agent/index.wxml", "utf8");
  assert.match(wxml, /<voice-input.*bind:text="voiceText"/);
  assert.match(readFileSync("components/voice-input/index.wxml", "utf8"), /catchtouchstart="start".*catchtouchend="end"/);
  page.setData({ prompt: "开场用门头", limit: 12, voiceReady: true, typing: true });
  page.voiceMode({ detail: { active: true } });
  const before = h.sent.length;
  await page.send();
  assert.equal(h.sent.length, before);
  assert.equal(page.data.prompt, "开场用门头");
  page.voiceBusy({ detail: { busy: true } });
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  page.voiceText({ detail: { text: "再加招牌菜特写" } });
  assert.equal(page.data.prompt, "开场用门头 再加招牌菜特");
  assert.equal(page.data.typing, false);
  assert.match(toasts[0], /超出 12 字/);
});

test("a microphone WeChat never answers is taken back", async () => {
  const h = harness();
  const m = mic(h);
  const { record, stop } = h.service("microphone");
  const one = { stopped() {}, failed() {} }, two = { stopped() {}, failed() {} };
  const now = Date.now;
  record(one, {});
  m.start();
  stop(one);
  assert.throws(() => record(two, {}), /还在结束/);
  Date.now = () => now() + 4000;
  try {
    record(two, {});
  } finally {
    Date.now = now;
  }
  assert.equal(m.started.length, 2);
});

test("switching off voice hides the mic", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  page.setData({ voiceReady: true });
  h.api.request = async () => ({ models: [], voiceInput: false });
  await page.loadModels();
  assert.equal(page.data.voiceReady, false);
});

test("stream finishing before socket open clears the 4s handshake timer and falls back cleanly on disconnect", async () => {
  const timers = [];
  const cleared = [];
  const h = harness({
    setTimeout: (fn, ms) => { const id = timers.length + 1; timers.push({ id, fn, ms }); return id; },
    clearTimeout: (id) => cleared.push(id),
  });
  await h.api.signIn();
  const m = mic(h), s = socket(h), v = voice(h);
  await v.c.start(touch("touchstart"));
  m.start();
  m.frame({ frameBuffer: new Uint8Array([1]).buffer, isLastFrame: false });
  v.c.end(touch("touchend"));
  m.stop(recorded);
  timers.find((t) => t.ms === 250).fn();
  await settle();
  s.open();
  assert.equal(cleared.includes(1), true);
  assert.equal(timers.some((t) => t.ms === 12000), true);
  const uploads = [];
  h.wx.uploadFile = (o) => { uploads.push(o.url); o.success({ statusCode: 200, data: JSON.stringify({ text: "断线兜底" }) }); };
  s.closed();
  await settle();
  assert.match(uploads[0], /\/api\/speech\/transcribe$/);
  assert.deepEqual(v.words, ["断线兜底"]);
});

test("missing token clears finger state and agent hides send in voice mode", async () => {
  const h = harness();
  const m = mic(h), v = voice(h);
  v.c.touchKey(touch("touchstart"));
  await v.c.holdMic();
  assert.equal(v.c.finger, undefined);
  await h.api.signIn();
  v.c.touchKey(touch("touchstart"));
  v.c.endKey(touch("touchend"));
  assert.equal(v.c.data.mode, true);
  assert.equal(m.started.length, 0);
  const wxml = readFileSync("pages/agent/index.wxml", "utf8");
  assert.match(wxml, /wx:elif="\{\{!voiceMode&&!voiceBusy\}\}" class="send/);
});
