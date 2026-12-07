const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// AI混剪 (rendered on the server): the page reads GET /mix/config (never /config's
// mixAvailable, which stays false for 1.0.3), offers what it says, and
// submits one job through the price confirmation.
const closed = { enabled: false, message: "AI混剪暂未开放", voiceModels: [] };
const open = {
  enabled: true,
  scriptLimit: 1000,
  model: { id: "ai-mix", durations: [10, 15, 20, 30, 45, 60], resolutions: ["720p", "1080p"], ratios: ["9:16", "16:9", "1:1"] },
  voiceModels: [
    { id: "tts-a", name: "配音 A", voices: ["温柔女声", "沉稳男声"] },
    { id: "tts-b", name: "配音 B", voices: ["童声"] },
  ],
};
const settle = () => new Promise(setImmediate);

test("closed: the page says so and nothing is submitted, whatever was left enabled", async () => {
  const h = harness(), page = h.page("mix"), paths = [];
  let submits = 0;
  h.api.request = async (path) => (paths.push(path), closed);
  h.api.submitInput = async () => submits++;
  await page.load();
  assert.deepEqual(paths, ["/mix/config"]);
  assert.deepEqual([page.data.config.enabled, page.data.config.message], [false, "AI混剪暂未开放"]);
  page.setData({ assets: [{ id: "image", data: { type: "image/jpeg" } }] });
  await page.generate();
  assert.equal(submits, 0);
  assert.deepEqual(page.data.features.map((f) => f.field), ["narration", "captions"], "语音转文字 / AI 改写 are not offered yet");
});

test("open: lengths, voices and every choice go into one mix job, then its task opens", async () => {
  const h = harness(), page = h.page("mix"), toasts = [], opened = [];
  let sent, channel;
  h.api.request = async () => open;
  h.api.submitInput = async (input, ch) => ((sent = input), (channel = ch), { id: "job-1" });
  h.api.error = (e) => toasts.push(e.message);
  h.wx.navigateTo = (o) => opened.push(o.url);
  await page.load();
  assert.deepEqual([page.data.durations.length, page.data.duration, page.data.durationIndex], [6, 30, 3]);
  page.duration({ detail: { value: 4 } });
  assert.equal(page.data.duration, 45);
  page.model({ detail: { value: "1" } });
  assert.deepEqual(JSON.parse(JSON.stringify([page.data.voices, page.data.selectedVoice])), [["童声"], "童声"]);
  page.model({ detail: { value: "0" } });
  page.voice({ detail: { value: "1" } });
  page.setData({ assets: [{ id: "v1", data: { type: "video/mp4" } }, { id: "p1", data: { type: "image/jpeg" } }], style: "cinematic", musicId: "asset:song", musicVolume: 30 });
  page.setFeature("narration", true);
  page.setFeature("captions", true);
  await page.generate();
  assert.deepEqual(toasts, ["开启配音或字幕时请填写文案"], "the text is asked for first");
  page.setData({ script: "春天来了。" });
  await page.generate();
  assert.equal(channel, "mix");
  assert.deepEqual(JSON.parse(JSON.stringify(sent)), {
    kind: "mix", model: "ai-mix", prompt: "春天来了。", assets: ["v1", "p1"], ratio: "9:16", resolution: "720p", duration: 45, voice: "沉稳男声",
    mix: { style: "cinematic", keepOriginalAudio: false, narration: true, ttsModel: "tts-a", captions: true, music: "asset:song", musicVolume: 0.3 },
  });
  await settle();
  assert.equal(page.data.busy, false);
});

test("再编辑 from 任务详情 restores the job's choices, its voice included", async () => {
  const h = harness(), page = h.page("mix");
  h.api.request = async (path) => (path === "/mix/config" ? open : { id: "song", data: { name: "我的音乐.mp3" } });
  h.storage.set("mix-draft", {
    kind: "mix", prompt: "保留脚本", assets: [], duration: 15, ratio: "16:9", resolution: "1080p", voice: "童声",
    mix: { style: "rhythm", keepOriginalAudio: false, narration: true, ttsModel: "tts-b", captions: true, music: "asset:song", musicVolume: 0.5 },
  });
  page.onShow();
  await settle();
  await settle();
  const d = page.data;
  assert.deepEqual([d.script, d.duration, d.ratio, d.resolution, d.style, d.narration, d.captions, d.musicVolume], ["保留脚本", 15, "16:9", "1080p", "rhythm", true, true, 50]);
  assert.deepEqual(JSON.parse(JSON.stringify([d.modelIndex, d.voices, d.voiceIndex, d.musicLabel])), [1, ["童声"], 0, "我的音乐.mp3"]);
});

test("a late music lookup cannot overwrite a newer user selection", async () => {
  const h = harness(), page = h.page("mix");
  let finish;
  h.api.request = async (path) => (path === "/mix/config" ? open : new Promise((resolve) => (finish = resolve)));
  page.setData({ musicId: "asset:old" });
  await page.load();
  page.chooseMusic({ detail: { value: "0" } });
  finish({ data: { name: "旧音乐.mp3" } });
  await settle();
  assert.equal(page.data.musicId, "");
  assert.equal(page.data.musicLabel, "不使用背景音乐");
});

test("leaving while a music picker is open prevents a late upload", async () => {
  const h = harness(), page = h.page("mix");
  page.setData({ config: { enabled: true } });
  let finish, uploads = 0;
  h.api.chooseReferenceFile = () => new Promise((resolve) => (finish = resolve));
  h.api.upload = async () => (uploads++, { id: "new", data: { name: "音乐" } });
  const task = page.uploadMusic();
  page.onUnload();
  finish({ path: "/tmp/music.mp3" });
  await task;
  assert.equal(uploads, 0);
  assert.equal(page.data.musicId, "");
});

test("a capability response arriving after leaving cannot update the page", async () => {
  const h = harness(), page = h.page("mix");
  let finish;
  h.api.request = () => new Promise((resolve) => (finish = resolve));
  const task = page.load();
  page.onUnload();
  finish(open);
  await task;
  assert.equal(page.data.config, null);
});
