const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const { wxmlToJs } = require("miniprogram-compiler");
const { drawn } = require("./drawn.cjs");
const { open: openAgent, plain, tap, settle, config, video } = require("./agent-post-fixture.cjs");
const mix = require("./mix-fixture.cjs");

// This mini-program on a server from before 截帧, 长剧 and 后期: what that server cannot take is not offered, the rest works as it did.
const parts = "pages/agent/parts/";
const code = wxmlToJs(process.cwd(), {
  wxmlList: ["pages/agent/index.wxml", "utils/prompt-text.wxml", ...fs.readdirSync(parts).filter((n) => n.endsWith(".wxml")).map((n) => parts + n)],
  wxsList: ["utils/mentions.wxs", "pages/agent/skill-suggestions.wxs", "pages/agent/composer.wxs", "pages/agent/gen-card.wxs"],
});
const ctx = vm.createContext({ window: { __webview_engine_version__: 0.02 } });
const render = vm.runInContext("(function(){" + code + "})()", ctx)("pages/agent/index.wxml");
const nodes = (n) => [n, ...Array.from(n?.children || []).flatMap(nodes)];
const cards = (data) => nodes(render(vm.runInContext("(" + JSON.stringify(data) + ")", ctx))).filter((n) => /(^| )gen-card/.test(n.attr?.class || ""))
  .map((card) => ({ actions: /has-actions/.test(card.attr.class), taps: nodes(card).map((n) => n.attr?.catchtap).filter(Boolean) }));
const old = { ...config, post: undefined, stills: undefined, translateLanguages: undefined };

test("a finished video's card offers only what the server takes", async () => {
  const picture = { ...video("i"), input: { kind: "image", prompt: "画", sessionId: "p", assets: [] } };
  const { p } = await openAgent([picture, video("v")], { "/mix/config": () => old });
  const both = (more) => cards({ ...plain(p.data), ...more });
  assert.deepEqual(both({}), [{ actions: true, taps: ["goOn", "addSubtitles", "addSound", "moreTools", "polish"] }, { actions: true, taps: ["animate"] }]);
  assert.deepEqual(both({ filmAvailable: false }), [{ actions: true, taps: ["addSubtitles", "addSound", "moreTools"] }, { actions: false, taps: [] }]);
  assert.deepEqual(both({ filmAvailable: false, subtitlesAvailable: false, soundSkills: [] }), [{ actions: false, taps: [] }, { actions: false, taps: [] }]);
  assert.deepEqual(both({ subtitlesAvailable: false, soundSkills: [] }), [{ actions: true, taps: ["goOn", "captureFrame", "polish"] }, { actions: true, taps: ["animate"] }]);
});

test("更多 and 后期 list no 截帧, 做封面 or one-tap work on a server without them, and what is listed opens its page", async () => {
  const { h, p, component, pick, posted } = await openAgent([video("v")], { "/mix/config": () => old });
  p.setData({ filmAvailable: false });
  const done = p.moreTools(tap({ id: "vg" }));
  await settle();
  assert.deepEqual(plain(component.data.items.map((i) => [i.key, i.value || ""])), [["erase", ""], ["lines", ""]]);
  await pick("lines");
  await done;
  assert.deepEqual([h.nav.map((n) => n.url), posted().length], [["/pages/mix/subtitles?asset=asset-v&session=p"], 0]);
  const sounds = await openAgent([video("v")], { "/mix/config": () => old });
  const sound = sounds.p.addSound(tap({ id: "vg" }));
  await settle();
  assert.equal(sounds.component.data.items.every((i) => !i.value), true, "nothing is priced: every row is a page of its own");
  await sounds.pick(sounds.component.data.items[0].key);
  await sound;
  assert.deepEqual([sounds.posted().length, sounds.h.nav.length], [0, 1]);
});

test("the tool pages show a video's stills only where the server cuts them, and send the older job", async () => {
  for (const [server, frames] of [[{}, true], [{ stills: undefined, post: undefined, toolSeconds: undefined }, false]]) {
    const subtitles = await mix.open("subtitles.ts", { asset: "v" }, { server });
    assert.equal(drawn("pages/mix/subtitles.wxml", subtitles.p).find("mix-frame").attr.frames, frames);
    const music = await mix.open("sound.ts", { action: "music", own: "1", asset: "v" }, { server });
    assert.equal(drawn("pages/mix/sound.wxml", music.p).find("mix-frame").attr.frames, frames);
    subtitles.p.show([{ text: "第一句", start: 1, end: 4 }], 1);
    await subtitles.p.generate();
    assert.deepEqual([!!subtitles.sent[0].mix.post, !!subtitles.sent[0].mix.subtitles], [frames, !frames]);
  }
});

test("an older server's limits are its own: a minute of video, a thousand characters of subtitles", async () => {
  const server = { stills: undefined, post: undefined, toolSeconds: undefined, scriptLimit: undefined };
  const { p, asked, sent } = await mix.open("subtitles.ts", { asset: "v" }, { server });
  p.show([{ text: "字".repeat(1001), start: 1, end: 4 }], 1);
  await p.generate();
  assert.deepEqual([sent.length, asked.at(-1)], [0, "字幕最多 1000 字，请精简"]);
  p.show([{ text: "字".repeat(1000), start: 1, end: 4 }], 1);
  await p.generate();
  assert.deepEqual([sent.length, sent[0].duration, sent[0].resolution], [1, 15, "1080p"]);
  const long = await mix.open("subtitles.ts", { asset: "v" }, { server, source: mix.video(75) });
  assert.equal([long.p.data.loadError, ...long.asked].filter((t) => /请先剪短/.test(t || "")).join(), "暂时支持 60 秒以内的视频，请先剪短");
  assert.equal(long.p.data.source, null);
  // A longest length that is no whole number of minutes is said in seconds.
  const odd = await mix.open("subtitles.ts", { asset: "v" }, { server: { ...server, model: { id: "ai-mix", resolutions: ["720p"], durations: [10, 100] } }, source: mix.video(120) });
  assert.equal([odd.p.data.loadError, ...odd.asked].filter((t) => /请先剪短/.test(t || "")).join(), "暂时支持 100 秒以内的视频，请先剪短");
});
