const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const plain = (v) => JSON.parse(JSON.stringify(v));
const tap = (dataset) => ({ currentTarget: { dataset } });
const skills = ["remake", "teardown", "poster", "subtitles"].map((id) => ({ id, name: id }));
const source = { id: "v", data: { duration: 12.5, type: "video/mp4", url: "https://fixture.test/clip.mp4" } };
const config = { enabled: true, transcribe: true, subtitles: true, scriptLimit: 1000,
  model: { id: "ai-mix", durations: [10, 15, 20, 60], resolutions: ["720p", "1080p"] } };
const lines = [{ text: "第一句", start: 1, end: 4 }, { text: "第二句", start: 6, end: 9 }];

function agent() {
  const h = harness(), page = h.page("agent"), pins = ["remake", "teardown", "poster"];
  page.setData({ skills, session: { id: "p", data: { skills: pins } },
    ...h.service("../pages/agent/skills").skillState(skills, pins) });
  return { h, page };
}

test("subtitle editor leaves the legacy project and draft untouched without sending", async () => {
  const { h, page } = agent();
  page.setData({ prompt: "留着这段", attached: [{ ...source, isVideo: true }], skillsOpen: true });
  await page.selectSkill(tap({ id: "subtitles", pin: true }));
  assert.equal(h.nav[0].url, "/pages/mix/subtitles?asset=v");
  assert.equal(page.data.prompt, "留着这段");
  assert.equal(page.data.skillsOpen, false);
  assert.deepEqual(plain(page.data.pinnedSkills.map((s) => s.id)), ["poster"]);
  assert.deepEqual(plain(page.data.session.data.skills), ["remake", "teardown", "poster"]);
  assert.ok(page.data.actions.video.some((s) => s.id === "subtitles"));
  assert.equal(h.sent.length, 0);
});

test("direct caption requests use the last completed video, ordinary briefs and no-subtitle requests stay in chat", async () => {
  const { h, page } = agent();
  const { asksForSubtitles } = h.service("../pages/agent/skill-actions");
  for (const text of ["不要加字幕", "加字幕吗？", "做个视频，加字幕", "字幕怎么配", "不添加字幕"]) {
    assert.equal(asksForSubtitles(text), false);
  }
  const messages = h.service("../utils/chat").chatMessages([
    { id: "job", input: { kind: "video", sessionId: "p" }, resultAssetId: "made", status: "succeeded" },
  ]);
  page.setData({ messages, prompt: "给刚才的视频配字幕" });
  await page.send();
  assert.equal(h.nav[0].url, "/pages/mix/subtitles?asset=made");
  assert.equal(h.sent.length, 0);
});

test("manual captions preserve the video and original audio and select the smallest fitting price tier", () => {
  const { subtitleInput, restoreSubtitles } = harness().service("../pages/mix/subtitle-data");
  const draft = { ...restoreSubtitles(), config, source, script: "  春天来了\n\n去公园吧。", resolution: "720p" };
  const input = subtitleInput(draft);
  assert.deepEqual(plain(input.assets), ["v"]);
  assert.equal(input.kind, "mix");
  assert.equal(input.duration, 15);
  assert.equal(input.ratio, "");
  assert.equal(input.prompt, "春天来了\n去公园吧。");
  assert.equal(input.mix.keepOriginalAudio, true);
  assert.equal(input.mix.narration, false);
  assert.equal(restoreSubtitles(input).script, input.prompt);
  assert.throws(() => subtitleInput({ ...draft, script: " " }), /填写字幕/);
  assert.throws(() => subtitleInput({ ...draft, script: "字".repeat(1001) }), /1000/);
  assert.throws(() => subtitleInput({ ...draft, source: { ...source, data: { ...source.data, duration: 61 } } }), /60 秒/);
});

test("corrected lines keep ASR timings through quote, submit and re-edit; clearing one skips only that interval", async () => {
  const h = harness(), page = h.page("mix", "subtitles.ts");
  await h.api.signIn();
  const posts = [];
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data) => o.success({ statusCode: 200, data });
    if (path === "/mix/config") return ok(config);
    if (path === "/assets/v") return ok(source);
    if (path === "/mix/transcript") return ok({ status: "done", lines: plain(lines) });
    if (path === "/jobs/quote") {
      posts.push(o.data);
      return ok({ units: 0, billingEnabled: false });
    }
    if (path === "/jobs") {
      posts.push(o.data);
      return ok({ id: "new", input: o.data });
    }
    return ok({});
  };
  page.sourceOptions = { asset: "v" };
  await page.load();
  await page.listen();
  assert.equal(page.data.manual, false);
  page.editLine({ ...tap({ index: 0 }), detail: { value: "" } });
  page.editLine({ ...tap({ index: 1 }), detail: { value: "校对后的字" } });
  page.choose(tap({ field: "position", value: "top" }));
  await Promise.all([page.generate(), page.generate()]);
  assert.equal(posts.length, 2);
  for (const input of posts) {
    assert.equal(input.prompt, "校对后的字");
    assert.equal(input.mix.subtitles.position, "top");
    assert.deepEqual(plain(input.mix.subtitles.times), [[6, 9]]);
  }
  const restored = h.service("../pages/mix/subtitle-data").restoreSubtitles(posts[1]);
  assert.deepEqual(plain(restored.lines), [{ text: "校对后的字", start: 6, end: 9 }]);
  assert.match(h.nav[0].url, /task-detail.*new/);
});

test("a cancelled transcription leaves the manual draft intact", async () => {
  const h = harness(), page = h.page("mix", "subtitles.ts");
  let finish;
  h.service("request").request = () => new Promise((resolve) => { finish = resolve; });
  page.setData({ config, source, script: "手写内容" });
  const pending = page.listen();
  page.onHide();
  finish({ status: "done", lines });
  await pending;
  assert.equal(page.data.listening, false);
  assert.equal(page.data.manual, true);
  assert.equal(page.data.script, "手写内容");
  assert.equal(page.data.lines.length, 0);
});

test("missing speech recognition, silence, and stale source choices never create an empty mix", async () => {
  const h = harness(), page = h.page("mix", "subtitles.ts");
  page.setData({ config, source, resolution: "720p" });
  h.service("request").request = async () => ({ status: "done", lines: [] });
  await page.listen();
  assert.equal(page.data.manual, true);
  assert.match(page.data.notice, /没有识别到人声/);
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  await page.generate();
  assert.equal(h.sent.length, 0);
  assert.match(errors[0], /填写字幕/);
  const { h: old, page: agentPage } = agent();
  agentPage.setData({ subtitlesAvailable: false });
  await agentPage.openSubtitles(tap({ asset: "old-video" }));
  assert.equal(old.nav.length, 0);
});
