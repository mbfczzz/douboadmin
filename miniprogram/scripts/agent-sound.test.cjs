const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const plain = (v) => JSON.parse(JSON.stringify(v));
const tap = (dataset) => ({ currentTarget: { dataset } });
const names = {
  redub: "一键重新配音", effects: "AI 配音效", cast: "多角色配音",
  translate: "视频翻译配音", separate: "人声伴奏分离", music: "AI 背景音乐",
};
const soundSkills = Object.entries(names).map(([action, name]) => ({ id: "sound-" + action, name, category: "视频后期", output: "视频" }));
const config = {
  enabled: true, soundSkills, soundLanguages: ["英语", "日语"], maxDialogueLines: 6,
  model: { id: "ai-mix", resolutions: ["720p"], durations: [10, 15, 20, 60] },
  voiceModels: [{ id: "tts", name: "配音", voices: ["男声", "女声"] }],
};
const video = { id: "v", isVideo: true, data: { type: "video/mp4", duration: 11.3, url: "https://example.test/v.mp4" } };

test("all six tools of the skill menu open their page without changing pins, sending a chat or dropping a draft", async () => {
  const h = harness(), p = h.page("agent");
  const { skillState } = h.service("../pages/agent/skills");
  const pins = ["remake", "copy", "product"];
  const skills = [...soundSkills, ...pins.map((id) => ({ id, name: id }))];
  p.setData({ ...skillState(skills, pins), skills, session: { id: "p", data: { skills: pins } }, attached: [video], prompt: "未发送的草稿" });
  for (const s of soundSkills) {
    h.service("../utils/navigation").resetNavigation(p);
    p.setData({ skillsOpen: true });
    await p.selectSkill(tap({ id: s.id, pin: true }));
    assert.equal(h.nav.at(-1).url, "/pages/mix/sound?action=" + s.id.slice(6) + "&asset=v&session=p");
  }
  assert.equal(h.nav.length, 6);
  assert.equal(h.sent.length, 0);
  assert.equal(p.data.prompt, "未发送的草稿");
  assert.deepEqual(p.data.session.data.skills, pins);
  h.service("../utils/navigation").resetNavigation(p);
  p.setData({ attached: [], messages: [{ gen: { asset: "first" } }, { gen: { asset: "last" } }, { gen: {} }] });
  await p.selectSkill(tap({ id: "sound-music", pin: false }));
  assert.equal(h.nav.at(-1).url, "/pages/mix/sound?action=music&asset=last&session=p", "with the video made last");
});

test("editor requests preserve video, voice order and chosen track through re-edit", () => {
  const { settings, soundInput } = harness().service("../pages/mix/sound-data");
  for (const action of Object.keys(names)) {
    const draft = { ...settings(config, action), config, source: video, script: "中文", translation: "Hello",
      music: "asset:bgm", lines: [{ voice: 1, text: "甲" }, { voice: 0, text: "乙" }], stem: "backing" };
    const input = soundInput(draft);
    assert.equal(input.kind, "mix");
    assert.equal(input.duration, 15);
    assert.equal(input.mix.sound.action, action);
    assert.deepEqual(plain(input.assets), ["v"]);
    assert.equal(input.mix.captions, false);
    assert.equal(input.mix.narration, false);
    const restored = settings(config, action, input);
    if (action === "translate") assert.equal(restored.translation, "Hello");
    if (action === "cast") assert.deepEqual(plain(restored.lines), draft.lines);
    if (draft.musicMode) assert.equal(restored.music, "asset:bgm");
    if (action === "separate") assert.equal(restored.stem, "backing");
  }
  assert.throws(() => settings({ ...config, soundSkills: [] }, "redub"), /暂未开放/);
  assert.throws(() => soundInput({ ...settings(config, "music"), config, source: video }), /上传/);
});

test("translation is reviewed before posting exactly one approved mix job", async () => {
  const h = harness(), page = h.page("mix", "sound.ts");
  await h.api.signIn();
  const sent = [];
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data) => o.success({ statusCode: 200, data });
    if (path === "/mix/config") return ok(config);
    if (path === "/assets/v") return ok(video);
    if (path === "/mix/sound-plan") return ok({ text: "Hi." });
    if (path === "/jobs/quote" || path === "/jobs") sent.push({ path, body: o.data });
    if (path === "/jobs/quote") return ok({ units: 0, billingEnabled: false });
    if (path === "/jobs") return ok({ id: "made", input: o.data });
    return ok({});
  };
  page.sourceOptions = { action: "translate", asset: "v" };
  await page.load();
  page.change({ ...tap({ field: "script" }), detail: { value: "你好" } });
  await page.plan(tap({}));
  assert.equal(page.data.translation, "Hi.");
  assert.equal(sent.length, 0);
  page.change({ ...tap({ field: "translation" }), detail: { value: "Hello." } });
  await Promise.all([page.generate(), page.generate()]);
  assert.deepEqual(sent.map((r) => r.path), ["/jobs/quote", "/jobs"]);
  assert.equal(sent[1].body.prompt, "Hello.");
  assert.equal(sent[1].body.mix.sound.language, "英语");
  assert.equal(sent[1].body.mix.ttsModel, "tts");
  assert.equal(sent[1].body.mix.keepOriginalAudio, false);
  assert.match(h.nav.at(-1).url, /task-detail.*made/);
});

test("cancelling analysis keeps manual audio settings", async () => {
  const h = harness(), p = h.page("mix", "sound.ts");
  p.setData({ ...h.service("../pages/mix/sound-data").settings(config, "effects"), source: video, config, start: 1.2, volume: 31 });
  let finish;
  h.api.request = () => new Promise((r) => { finish = r; });
  const pending = p.plan(tap({}));
  p.onHide();
  finish({ start: 8, volume: 92, hint: "late" });
  await pending;
  assert.equal(p.data.start, 1.2);
  assert.equal(p.data.volume, 31);
  assert.equal(p.data.processing, "");
});

test("the picture chosen is where the sound starts, shown with how long it lasts", () => {
  const h = harness(), p = h.page("mix", "sound.ts");
  const open = (action) => { p.setData({ ...h.service("../pages/mix/sound-data").settings(config, action), config }); p.useFile(video); p.scrub({ detail: { at: 3.2 } }); };
  open("music");
  assert.deepEqual([p.data.start, plain(p.data.marks)], [3.2, [{ start: 3.2, end: 11.3 }]]);
  open("effects");
  assert.deepEqual(plain(p.data.marks), [{ start: 3.2, end: 4.2 }]);
  p.setData({ music: "asset:bgm" });
  assert.equal(h.service("../pages/mix/sound-data").soundInput(p.data).mix.sound.start, 3.2);
});
