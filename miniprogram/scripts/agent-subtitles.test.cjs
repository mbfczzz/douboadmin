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
  assert.equal(h.nav[0].url, "/pages/mix/subtitles?asset=v&session=p");
  assert.equal(page.data.prompt, "留着这段");
  assert.equal(page.data.skillsOpen, false);
  assert.deepEqual(plain(page.data.pinnedSkills.map((s) => s.id)), ["poster"]);
  assert.deepEqual(plain(page.data.session.data.skills), ["remake", "teardown", "poster"]);
  assert.ok(page.data.actions.video.some((s) => s.id === "post"));
  assert.equal(h.sent.length, 0);
});

test("what is typed about subtitles or sound goes to the Agent, which plans it", async () => {
  const { h, page } = agent(), turns = [];
  h.service("jobs"); // loaded, so the turn can be watched
  h.service("chat-model").chatModel = async () => ({ id: "chat", name: "豆包" });
  const messages = h.service("../utils/chat").chatMessages([
    { id: "job", input: { kind: "video", sessionId: "p" }, resultAssetId: "made", status: "succeeded" },
  ]);
  h.api.submitInput = async (input) => (turns.push(plain(input)), { id: "t" + turns.length, status: "succeeded", input });
  page.load = page.loadModels = async () => undefined;
  page.setData({ session: { id: "p", data: { skills: [] } } });
  for (const text of ["给刚才的视频配字幕", "视频去字幕", "加背景音乐"]) {
    page.setData({ messages, prompt: text });
    await page.send();
    assert.equal(turns.at(-1)?.prompt, text);
  }
  assert.deepEqual([h.nav.length, turns.length, turns[0].kind], [0, 3, "chat"]);
});

test("an older server is asked in its own way: the lines and their times, the original sound, the smallest fitting price tier", () => {
  const h = harness(), { subtitleInput, restoreSubtitles, savedLines } = h.service("../pages/mix/subtitle-data");
  const { spread, textLines } = h.service("../pages/mix/subtitle-lines");
  const pasted = (script) => spread(textLines(script), 12.5);
  const draft = { ...restoreSubtitles(), config, source, lines: pasted("  春天来了\n\n去公园吧。") };
  const input = subtitleInput(draft);
  assert.deepEqual(plain(input.assets), ["v"]);
  assert.equal(input.kind, "mix");
  assert.equal(input.duration, 15);
  assert.equal(input.ratio, "");
  assert.equal(input.prompt, "春天来了\n去公园吧。");
  assert.deepEqual(plain(input.mix.subtitles.times), [[0, 5.56], [5.56, 12.5]]);
  assert.equal(input.mix.keepOriginalAudio, true);
  assert.equal(input.mix.narration, false);
  assert.deepEqual(plain(savedLines(input, 12.5)), plain(draft.lines));
  // A job saved before lines had times: shared out as it was made.
  const old = { ...input, mix: { ...input.mix, subtitles: { position: "top", size: "small" } } };
  assert.deepEqual(plain(savedLines(old, 12.5)), plain(draft.lines));
  assert.deepEqual(plain(savedLines(undefined, 12.5)), []);
  assert.throws(() => subtitleInput({ ...draft, lines: [{ text: " ", start: 0, end: 1 }] }), /添加字幕/);
  assert.throws(() => subtitleInput({ ...draft, lines: pasted("字".repeat(1001)) }), /1000/);
  assert.throws(() => subtitleInput({ ...draft, source: { ...source, data: { ...source.data, duration: 61 } } }), /60 秒/);
  const sharp = (width, height) => subtitleInput({ ...draft, source: { ...source, data: { ...source.data, width, height } } }).resolution;
  assert.deepEqual([sharp(720, 1280), sharp(1080, 1920), sharp(2160, 3840), sharp(480, 854)], ["720p", "1080p", "1080p", "720p"], "as clear as the video");
});

test("lines set by hand are put on as 后期: as sharp as the video, up to six minutes, and read back as they were", () => {
  const h = harness(), { subtitleInput, restoreSubtitles, savedLines } = h.service("../pages/mix/subtitle-data");
  const open = { ...config, post: { hear: true }, toolSeconds: 360 };
  const long = { ...source, data: { ...source.data, duration: 300 } };
  const draft = { config: open, source: long, style: "bold", size: "large", position: "top",
    lines: [{ text: " 第一句 ", start: 1, end: 4 }, { text: "", start: 5, end: 6 }, { text: "字".repeat(400), start: 290, end: 300 }] };
  const input = plain(subtitleInput(draft));
  assert.deepEqual(input.mix.post, { clips: [{ asset: 0 }], subtitles: { position: "top", size: "large",
    lines: [{ text: "第一句", at: 1, to: 4 }, { text: "字".repeat(400), at: 290, to: 300 }] } });
  assert.deepEqual([input.mix.style, input.mix.captionStyle, input.resolution, input.duration, input.mix.keepOriginalAudio], ["post", "bold", "", 0, true]);
  assert.deepEqual(plain(restoreSubtitles(input)), { size: "large", position: "top", style: "bold" });
  assert.deepEqual(plain(savedLines(input, 300)), [{ text: "第一句", start: 1, end: 4 }, { text: "字".repeat(400), start: 290, end: 300 }]);
  assert.deepEqual(plain(savedLines({ mix: { post: { subtitles: {} } } }, 300)), [], "as it was heard: nothing written down");
  assert.throws(() => subtitleInput({ ...draft, source: { ...long, data: { ...long.data, duration: 361 } } }), /6 分钟/);
  assert.throws(() => subtitleInput({ ...draft, lines: Array.from({ length: 301 }, (_, i) => ({ text: "字", start: i, end: i + 1 })) }), /太多/);
});

test("what is heard is laid out as the video shows it: long lines in parts, without the mark they end on", () => {
  const h = harness(), { shownLines } = h.service("../pages/mix/subtitle-data"), { parts } = h.service("../pages/mix/subtitle-lines");
  const long = { text: "我等了你很久，外面一直在下雨，路上滑，你是怎么过来的呢？", start: 2, end: 8 };
  const shown = plain(shownLines([{ text: "你终于来了。", start: 0.8, end: 2 }, long, { text: "。", start: 8, end: 9 }, { text: "嗯", start: 9, end: 9.1 }]));
  assert.deepEqual(shown.map((l) => l.text), ["你终于来了", "我等了你很久，外面一直在下雨，路上滑", "你是怎么过来的呢？"]);
  assert.deepEqual([shown[1].start, shown[2].end, shown[1].end === shown[2].start], [2, 8, true]);
  assert.ok(plain(parts({ text: "字".repeat(50), start: 0, end: 5 })).every((l) => Array.from(l.text).length <= 20 && l.end > l.start));
});

test("a line goes where the picture is, and its edges move without ever overlapping", async () => {
  const h = harness(), page = h.page("mix", "subtitles.ts"), errors = [];
  h.api.error = (e) => errors.push(e.message);
  page.setData({ config });
  page.useSource(source);
  const at = (n) => page.scrub({ detail: { at: n } });
  const times = () => plain(page.data.lines.map((l) => [l.start, l.end]));
  const type = (index, value) => page.editLine({ ...tap({ index }), detail: { value } });
  at(4); page.add(); type(0, "第二句");
  assert.deepEqual([times(), page.data.focus, page.data.preview], [[[4, 6.5]], 0, "第二句"]);
  at(1); assert.equal(page.data.preview, "");
  page.add(); type(0, "第一句");
  at(5); page.add(); type(2, "第三句"); // inside one that shows: that one ends here
  assert.deepEqual(times(), [[1, 3.5], [4, 5], [5, 7.5]]);
  at(5.1); page.add(); // just after its beginning: the same line
  assert.deepEqual([page.data.lines.length, page.data.active], [3, 2]);
  page.edge(tap({ index: 0, side: "end", step: "2.5" })); // the next gives way but stays readable
  assert.deepEqual(times(), [[1, 4.7], [4.7, 5], [5, 7.5]]);
  page.edge(tap({ index: 0, side: "start", step: "-0.1" }));
  assert.equal(page.data.lines[0].start, 0.9);
  page.edge(tap({ index: 2, side: "start", step: "99" }));
  assert.deepEqual(times()[2], [7.2, 7.5]);
  page.selectLine(tap({ index: 0 }));
  at(8); // looking for where it should end: still the line being set
  assert.deepEqual([page.data.active, page.data.preview], [0, ""]);
  page.selectLine({ ...tap({}), detail: { index: 1 } });
  assert.deepEqual([page.data.at, page.data.preview], [4.7, "第二句"]);
  at(12.4); page.add();
  assert.match(errors[0], /片尾/);
  page.edge(tap({ index: 2, side: "end", step: "99" })); // no later than the very end
  assert.equal(page.data.lines[2].end, 12.5);
  page.removeLine(tap({ index: 1 }));
  const input = h.service("../pages/mix/subtitle-data").subtitleInput(page.data);
  assert.equal(input.prompt, "第一句\n第三句");
  let last = 0;
  for (const [start, end] of input.mix.subtitles.times) { assert.ok(start >= last && end > start && end <= 12.5); last = end; }
});

test("random edits always leave times the server takes", () => {
  const { insertLine, moveEdge, spread } = harness().service("../pages/mix/subtitle-lines");
  let seed = 7;
  const rnd = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  for (let run = 0; run < 200; run++) {
    const seconds = Math.floor((1 + rnd() * 30) * 100) / 100;
    let lines = run % 2 ? spread(["一", "两个字", "这是一句长一点的话"], seconds) : [];
    for (let i = 0; i < 40; i++) {
      const at = Math.min(seconds, Math.round(rnd() * seconds * 10) / 10);
      if (rnd() < 0.4) try { lines = insertLine(lines, at, seconds).lines; } catch { /* no room */ }
      else if (lines.length) lines = moveEdge(lines, Math.floor(rnd() * lines.length), rnd() < 0.5 ? "start" : "end", at, seconds);
      let last = 0;
      for (const l of lines) {
        assert.ok(l.start >= last && l.end <= seconds && Math.round(l.end * 100) > Math.round(l.start * 100), JSON.stringify({ seconds, lines }));
        last = l.end;
      }
    }
  }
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
  assert.equal(page.data.preview, "第一句");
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
  const restored = h.service("../pages/mix/subtitle-data").savedLines(posts[1], 12.5);
  assert.deepEqual(plain(restored), [{ text: "校对后的字", start: 6, end: 9 }]);
  assert.match(h.nav[0].url, /task-detail.*new/);
});

test("a cancelled transcription leaves the draft intact", async () => {
  const h = harness(), page = h.page("mix", "subtitles.ts");
  let finish;
  h.service("request").request = () => new Promise((resolve) => { finish = resolve; });
  page.setData({ config, source, script: "手写内容" });
  const pending = page.listen();
  await new Promise(setImmediate);
  page.onHide();
  finish({ status: "done", lines });
  await pending;
  assert.equal(page.data.listening, false);
  assert.equal(page.data.script, "手写内容");
  assert.equal(page.data.lines.length, 0);
});

test("missing speech recognition, silence, and stale source choices never create an empty mix", async () => {
  const h = harness(), page = h.page("mix", "subtitles.ts");
  page.setData({ config, source });
  h.service("request").request = async () => ({ status: "done", lines: [] });
  await page.listen();
  assert.match(page.data.notice, /没有识别到人声/);
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  await page.generate();
  assert.equal(h.sent.length, 0);
  assert.match(errors[0], /添加字幕/);
  const { h: old, page: agentPage } = agent();
  agentPage.setData({ subtitlesAvailable: false });
  await agentPage.openSubtitles(tap({ asset: "old-video" }));
  assert.equal(old.nav.length, 0);
});
