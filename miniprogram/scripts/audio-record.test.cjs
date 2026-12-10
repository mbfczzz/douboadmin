const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const json = (v) => JSON.parse(JSON.stringify(v));
const audio = (id, duration) => ({ id, data: { type: "audio/mpeg", url: "/m/" + id, duration, size: 1 } });
// A model taking reference audio as 火山方舟 Seedance 2.0 does: 2–15 s each, 15 s in all.
const model = { id: "sd", name: "Seedance 2.0", kind: "video", modes: ["omni_ref"], referenceTypes: ["image", "video", "audio"], referenceRules: { omni_ref: { audio: { maxCount: 3, maxSizeMB: 15, minSeconds: 2, maxSeconds: 15 } } }, settings: {} };

test("the app declares why it requests the recording permission", () => {
  const app = require("../app.json");
  assert.match(app.permission?.["scope.record"]?.desc || "", /创作.*参考音频/);
});

// The lengths the model takes, as the server words them; what a new
// recording may still be.
test("reference audio lengths follow the model", () => {
  const { referenceError, audioRoom } = harness().service("creation/references");
  assert.equal(referenceError(model, [audio("a", 10)]), "");
  assert.match(referenceError(model, [audio("a", 1.2)]), /至少 2 秒/);
  assert.match(referenceError(model, [audio("a", 16)]), /最长只能参考 15 秒/);
  assert.match(referenceError(model, [audio("a", 9), audio("b", 9)]), /加起来不能超过 15 秒/);
  assert.equal(referenceError(model, [audio("a", 0)]), "", "a length not known yet passes");
  assert.deepEqual(json(audioRoom(model, [audio("a", 9.5)])), { max: 5, min: 2 });
  assert.deepEqual(json(audioRoom({ ...model, referenceRules: {} }, [])), { max: 15, min: 2 });
});

// The recorder: stops itself at the most allowed, refuses a too short
// recording, plays back, and hands the file on 使用; leaving stops it.
test("the recorder keeps to the model's length", () => {
  const h = harness();
  const handlers = {}, started = [];
  let stops = 0;
  h.wx.getRecorderManager = () => ({ onStop: (f) => (handlers.stop = f), onError: (f) => (handlers.error = f), onInterruptionBegin: (f) => (handlers.interrupt = f), start: (o) => started.push(o), stop: () => stops++ });
  const played = [];
  h.wx.createInnerAudioContext = () => ({ onEnded() {}, onStop() {}, onTimeUpdate() {}, onError() {}, play() { played.push(this.src); }, pause() {}, stop() {} });
  const c = h.component("components/audio-recorder");
  const done = [];
  c.triggerEvent = (name, detail) => done.push([name, detail]);
  Object.assign(c.data, { show: true, max: 12, min: 2 });
  c.reset();
  assert.match(c.data.hint, /最长 12 秒/);
  c.toggle();
  assert.deepEqual(json(started[0]), { duration: 12000, format: "mp3", sampleRate: 44100, numberOfChannels: 1, encodeBitRate: 128000 });
  handlers.stop({ tempFilePath: "short.mp3", duration: 1500, fileSize: 10 });
  assert.deepEqual([c.data.state, /太短/.test(c.data.hint)], ["idle", true]);
  c.toggle();
  handlers.stop({ tempFilePath: "rec.mp3", duration: 12000, fileSize: 99 });
  assert.deepEqual(json([c.data.state, c.data.clock, c.data.percent]), ["done", "0:12", 100]);
  c.toggle(); // 试听
  assert.deepEqual(played, ["rec.mp3"]);
  c.use();
  c.use(); // a second tap: nothing more
  assert.deepEqual(json(done), [["done", { path: "rec.mp3", duration: 12, size: 99 }]]);
  c.redo();
  c.toggle();
  handlers.interrupt(); // a call comes in: the recording ends there, kept so far
  assert.equal(stops, 1);
  handlers.stop({ tempFilePath: "cut.mp3", duration: 5000, fileSize: 40 });
  assert.equal(c.data.state, "done");
  c.redo();
  c.toggle();
  c.pageLifetimes.hide.call(c); // the app goes to the background while recording
  assert.equal(stops, 2);
  assert.equal(done[done.length - 1][0], "close");
});

test("a missing WeChat privacy declaration is distinct from a denied microphone", () => {
  const h = harness();
  const modals = [];
  h.wx.showModal = (options) => modals.push(options);
  h.wx.getRecorderManager = () => ({
    onStop() {}, onError() {}, onInterruptionBegin() {},
    start() { throw new Error("start:fail api scope is not declared in the privacy agreement"); },
    stop() {},
  });
  const c = h.component("components/audio-recorder");
  c.toggle();
  assert.equal(c.data.state, "idle");
  assert.match(c.data.hint, /微信隐私配置/);
  assert.equal(modals[0].title, "录音功能暂不可用");
  assert.match(modals[0].content, /用户隐私保护指引.*录音用途/);
  assert.equal(modals[0].showCancel, false);
});

// 创作's 音频 tile: 录音 opens the sheet with what the model still takes;
// 使用 uploads the recording and adds it, checked as a file is.
test("创作 records a reference audio within the model's length", async () => {
  const h = harness();
  const { addAudio, useRecording } = h.service("creation/record-reference");
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  const page = { assetRevision: 0, data: { assets: [audio("a", 10)], maxReferences: 9, availableModels: [model], model: "sd", uploading: false, restoring: false, busy: false, modelsLoading: false, modelError: "" }, setData(v) { Object.assign(this.data, v); }, refreshParameters() {} };
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 0 });
  await addAudio(page);
  assert.deepEqual([page.data.recordOpen, page.data.recordMax, page.data.recordMin], [true, 5, 2]);
  h.api.upload = async () => audio("r", 4.9);
  await useRecording(page, { path: "rec.mp3", duration: 4.9 });
  assert.deepEqual(json(page.data.assets.map((a) => a.id)), ["a", "r"]);
  assert.deepEqual([page.data.recordOpen, page.data.uploading, errors], [false, false, []]);
  await addAudio(page); // 14.9 s used: no room for 2 s more
  assert.match(errors[0], /已到上限/);
  assert.equal(page.data.recordOpen, false);
});
