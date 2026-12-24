const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const settle = () => new Promise(setImmediate);
const flip = (field, value) => ({ currentTarget: { dataset: { field } }, detail: { value } });
const base = {
  enabled: true, autoFilm: true, maxVariants: 5,
  model: { id: "ai-mix", durations: [15, 30], resolutions: ["720p"], ratios: ["9:16"] },
  voiceModels: [{ id: "tts", voices: ["清亮"], name: "配音" }],
  soundSkills: [{ id: "sound-music", name: "AI 背景音乐" }, { id: "sound-effects", name: "音效" }],
};
const sounds = { ...base, soundModel: { id: "seed", name: "声音", rate: 0.05, watchRate: 0.24, effectSeconds: 10, cutSeconds: 5 } };

async function open(config, draft) {
  const h = harness(), page = h.page("mix"), asked = [];
  await h.api.signIn();
  h.api.request = async () => config;
  h.wx.request = (o) => {
    asked.push(o.url);
    queueMicrotask(() => o.success({ statusCode: 200, data: { units: 848, voiceUnits: 800, musicUnits: 300, billingEnabled: true } }));
    return { abort() {} };
  };
  if (draft) h.wx.setStorageSync("mix-draft", draft);
  page.onShow();
  await page.load();
  await settle();
  const { mixInput } = h.service("../pages/mix/submit");
  return { page, asked, input: () => mixInput(page.data) };
}

test("AI 配乐 is off until asked for, priced, and never sent to a server without it", async () => {
  const { page, asked, input } = await open(sounds);
  assert.equal("soundModel" in input().mix, false);
  page.chooseMusic(); // leaves the volume at 0
  page.toggle(flip("autoScore", true));
  await settle();
  assert.equal(input().mix.soundModel, "seed");
  assert.equal(input().mix.musicVolume, 0.2);
  assert.equal(input().mix.aiMusic, true);
  assert.match(asked.at(-1), /sound=seed&music=1&tts/);
  assert.equal(page.data.musicUnit, 300);
  page.volume({ detail: { value: 0 } });
  assert.equal("soundModel" in input().mix, false, "silent music is not made");
  page.volume({ detail: { value: 30 } });
  page.setData({ musicId: "asset:song" });
  assert.equal("soundModel" in input().mix, false, "an uploaded track wins");

  page.chooseMusic();
  assert.deepEqual([input().mix.aiMusic, input().mix.musicVolume], [true, 0.3], "still on once the track is removed");
  page.setData({ musicId: "asset:song" });
  page.toggle(flip("autoCuts", true));
  assert.deepEqual([input().mix.cutSounds, "aiMusic" in input().mix, input().mix.music], [true, false, "asset:song"], "转场音效 goes with any music");

  const older = await open(base);
  older.page.toggle(flip("autoScore", true));
  assert.equal("soundModel" in older.input().mix, false);
});

test("re-editing keeps AI 配乐", async () => {
  const { page, input } = await open(sounds, { kind: "mix", model: "ai-mix", prompt: "春天", assets: [], ratio: "9:16", resolution: "720p", duration: 30,
    mix: { style: "clean", narration: false, captions: false, keepOriginalAudio: true, musicVolume: 0.4, soundModel: "seed", aiMusic: true, musicNote: "钢琴" } });
  assert.equal(page.data.autoScore, true);
  assert.deepEqual([input().mix.musicNote, input().mix.musicVolume], ["钢琴", 0.4]);
});

test("AI makes a sound edit's sound unless the user's own audio is chosen", () => {
  const { settings, soundInput } = harness().service("../pages/mix/sound-data");
  const source = { id: "v", data: { type: "video/mp4", duration: 11 } };
  const plain = settings(sounds, "effects");
  assert.deepEqual([plain.made, plain.canMake, plain.full], [true, true, true], "ready to go as it opens");
  const draft = { ...plain, config: sounds, source, full: false };
  assert.throws(() => soundInput(draft), /请描述想要的音效/);
  const input = soundInput({ ...draft, description: "开门声" });
  assert.deepEqual([input.prompt, input.mix.soundModel, input.mix.music], ["开门声", "seed", undefined]);
  const again = settings(sounds, "effects", input);
  assert.deepEqual([again.made, again.description], [true, "开门声"]);
  const whole = soundInput({ ...draft, full: true, start: 4, description: "[0-2秒] 开门" });
  assert.deepEqual([whole.mix.sound.full, whole.mix.sound.start], [true, 0]);
  assert.equal(settings(sounds, "effects", whole).full, true);
  assert.throws(() => soundInput({ ...draft, made: false }), /请先上传/);
  assert.equal(settings(sounds, "music", { prompt: "", mix: { sound: { action: "music" }, music: "asset:a", musicVolume: 0.2 } }).made, false);
  assert.deepEqual([settings(base, "effects").made, settings(base, "effects").full], [false, false], "no AI here: the user's audio");
  const music = settings(sounds, "music");
  assert.deepEqual([music.made, music.full], [true, false]);
  const scored = soundInput({ ...music, config: sounds, source });
  assert.match(scored.prompt, /纯音乐/);
  assert.equal(settings(sounds, "music", scored).description, "", "its stand-in words are not shown as the user's");
});

test("translating and separating are AI's where it can, the old ways a tab away", () => {
  const { settings, soundInput } = harness().service("../pages/mix/sound-data");
  const config = { ...sounds, soundLanguages: ["普通话", "英语"], translateLanguages: ["普通话", "英语", "越南语"],
    soundSkills: [{ id: "sound-translate", name: "翻译" }, { id: "sound-separate", name: "分离" }],
    soundTools: { translate: { id: "seed", rate: 0.2 }, separate: { id: "seed", rate: 0.02 } } };
  const source = { id: "v", data: { type: "video/mp4", duration: 11 } };
  const plain = settings(config, "translate");
  assert.deepEqual([plain.made, plain.canMake, plain.languages.length, plain.languages[plain.language]], [true, true, 3, "英语"]);
  const job = soundInput({ ...plain, config, source, made: true, languages: config.translateLanguages, language: 2 });
  assert.deepEqual([job.mix.soundModel, job.mix.sound.action, job.mix.sound.language, "ttsModel" in job.mix], ["seed", "translate", "越南语", false]);
  const again = settings(config, "translate", job);
  assert.deepEqual([again.made, again.languages[again.language], again.translation], [true, "越南语", ""]);

  const stems = settings(config, "separate");
  assert.equal("soundModel" in soundInput({ ...stems, config, source, made: false }).mix, false, "普通分离 stays free");
  const split = soundInput({ ...stems, config, source, made: true, stem: "backing" });
  assert.deepEqual([split.mix.soundModel, split.mix.sound.stem], ["seed", "backing"]);
  const short = { id: "v", data: { type: "video/mp4", duration: 3 } };
  const large = { id: "v", data: { type: "video/mp4", duration: 90, size: 250 * 1024 * 1024 } };
  for (const unseen of [short, large]) assert.throws(() => soundInput({ ...stems, config, source: unseen, made: true }), /4 秒到 6 分钟之间、200 MB 以内/);
  assert.equal(settings({ ...config, soundTools: undefined }, "separate").canMake, false);
});

test("AI 配全片 sees the video, so nothing need be described", () => {
  const { settings, soundInput } = harness().service("../pages/mix/sound-data");
  const at = (duration) => ({ ...settings(sounds, "effects"), config: sounds, made: true, full: true, source: { id: "v", data: { type: "video/mp4", duration } } });
  const job = soundInput(at(11));
  assert.match(job.prompt, /按画面/);
  assert.equal(settings(sounds, "effects", job).description, "");
  assert.throws(() => soundInput(at(3)), /请描述/);
});

test("a made sound shows the most it costs, as the server holds it", () => {
  const { soundCost } = harness().service("../pages/mix/sound-data");
  const config = { ...sounds, soundTools: { translate: { id: "seed", rate: 0.2 }, separate: { id: "seed", rate: 0.02 } } };
  const cost = (action, more = {}, duration = 11.2) =>
    soundCost({ config, action, made: true, full: false, start: 0, source: { id: "v", data: { duration } }, ...more });
  assert.deepEqual([cost("music"), cost("music", { start: 6 }), cost("effects"), cost("effects", { full: true }), cost("effects", { full: true }, 3)],
    ["0.80", "0.50", "0.50", "2.70", "0.30"]);
  assert.deepEqual([cost("translate"), cost("separate"), cost("separate", { made: false }), cost("music", { source: null })], ["2.30", "0.30", "", ""]);
});

test("a 转场音效 shows the most it costs, up to 0.1", () => {
  const wxs = { exports: {} };
  new Function("module", require("node:fs").readFileSync(require("node:path").join(__dirname, "../pages/mix/mix.wxs"), "utf8"))(wxs);
  const { each } = wxs.exports;
  assert.deepEqual([each(0.05, 5), each(0.06, 5), each(0.05), each(0, 5)], ["，每次最多 0.3 积分", "，每次最多 0.3 积分", "，每秒 0.05 积分", ""]);
});
