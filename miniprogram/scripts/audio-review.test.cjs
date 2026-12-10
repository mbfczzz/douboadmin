const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const json = (v) => JSON.parse(JSON.stringify(v));
const audio = (id, duration) => ({ id, data: { type: "audio/mpeg", url: "/m/" + id, duration, size: 1 } });
const model = { id: "sd", name: "Seedance 2.0", kind: "video", modes: ["omni_ref"], referenceTypes: ["image", "video", "audio"], referenceRules: { omni_ref: { audio: { maxCount: 3, maxSizeMB: 15, minSeconds: 2, maxSeconds: 15 } } }, settings: {} };
const editor = (assets) => ({ assetRevision: 0, data: { assets, maxReferences: 9, availableModels: [model], model: "sd", uploading: false, restoring: false, busy: false, modelsLoading: false, modelError: "", recordReplace: "" }, setData(v) { Object.assign(this.data, v); }, refreshParameters() {} });

// An audio reference tapped opens the sheet on it: its length, played with
// the bar following, 完成 keeps it; 重录 records one in its place, as long as
// the model takes beside the other audio.
test("an audio reference is listened to and recorded again in its place", async () => {
  const h = harness();
  const { reviewAudio, useRecording } = h.service("creation/record-reference");
  const page = editor([audio("a", 6), audio("b", 5)]);
  reviewAudio(page, "b");
  assert.deepEqual(json([page.data.recordOpen, page.data.recordSrc, page.data.recordLength, page.data.recordReplace, page.data.recordMax]), [true, "/m/b", 5, "b", 9]);

  let player;
  h.wx.createInnerAudioContext = () => (player = { onEnded(f) { this.ended = f; }, onStop() {}, onTimeUpdate(f) { this.time = f; }, onError() {}, play() {}, pause() {}, stop() {} });
  const c = h.component("components/audio-recorder");
  const events = [];
  c.triggerEvent = (name, detail) => events.push([name, detail]);
  Object.assign(c.data, { show: true, max: 9, min: 2, src: "/m/b", length: 5 });
  c.reset();
  assert.deepEqual(json([c.data.title, c.data.state, c.data.clock, c.data.maxClock, c.data.kept]), ["参考音频", "done", "0:05", "", true]);
  c.toggle(); // 试听
  assert.equal(player.src, "/m/b");
  Object.assign(player, { duration: 5, currentTime: 2.5 });
  player.time();
  assert.deepEqual(json([c.data.percent, c.data.clock, c.data.maxClock]), [50, "0:02", "0:05"], "where it is, of the whole");
  player.ended();
  assert.deepEqual(json([c.data.playing, c.data.percent, c.data.clock, c.data.maxClock]), [false, 100, "0:05", ""]);
  c.use(); // 完成: kept as it is
  assert.deepEqual(events.map((e) => e[0]), ["close"]);
  c.redo();
  assert.deepEqual([c.data.title, c.data.state, c.data.kept], ["录音", "idle", false]);

  h.api.upload = async () => audio("r", 8);
  await useRecording(page, { path: "rec.mp3", duration: 8 });
  assert.deepEqual(json(page.data.assets.map((a) => a.id)), ["a", "r"], "in its place");
  assert.deepEqual([page.data.recordOpen, page.data.recordReplace], [false, ""]);
});

// The tile: a speaker and the length (not a stretched file glyph); a tap listens.
test("an audio reference shows a speaker and its length", () => {
  const fs = require("node:fs");
  const wxml = fs.readFileSync("pages/create/index.wxml", "utf8");
  assert.match(wxml, /class="reference-audio"[^>]*bindtap="previewReference"/);
  assert.match(wxml, /refs\.length\(item\.data\.duration\)/);
  assert.doesNotMatch(wxml, /file-muted\.png/);
});

// While the references cannot change (uploading, submitting) or the model
// takes no audio, the sheet only plays: no 重录.
test("an audio reference only plays when it cannot be recorded again", () => {
  const h = harness();
  const { reviewAudio } = h.service("creation/record-reference");
  const busy = editor([audio("a", 6)]);
  busy.data.uploading = true;
  reviewAudio(busy, "a");
  assert.deepEqual([busy.data.recordOpen, busy.data.recordMax], [true, 0]);
  const other = editor([audio("a", 6)]);
  other.data.availableModels = [{ ...model, referenceTypes: ["image"] }];
  reviewAudio(other, "a");
  assert.deepEqual([other.data.recordOpen, other.data.recordMax], [true, 0]);
});

// 任务详情: a reference audio (a speaker on its tile) plays in the sheet, listening only.
test("任务详情 plays a reference audio", () => {
  const h = harness();
  const page = h.page("task-detail");
  page.setData({ assets: [{ id: "a", kind: "audio", isImage: false, isVideo: false, label: "音频1", data: { url: "https://cdn.test/a.mp3", duration: 7 } }] });
  page.previewChip({ currentTarget: { dataset: { id: "a" } } });
  assert.deepEqual([page.data.audioSrc, page.data.audioLength], ["https://cdn.test/a.mp3", 7]);
  page.closeAudio();
  assert.equal(page.data.audioSrc, "");
  const wxml = require("node:fs").readFileSync("pages/task-detail/index.wxml", "utf8");
  assert.match(wxml, /<audio-recorder show="\{\{!!audioSrc\}\}" max="\{\{0\}\}"/);
});
