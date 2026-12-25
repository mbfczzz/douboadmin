const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const { open, plain, tap, settle, config, video } = require("./agent-post-fixture.cjs");

test("加字幕 on a finished video is one tap: submitted at once, free, in its project", async () => {
  const { p, posted, asked, errors } = await open([video("v")]);
  await p.addSubtitles(tap({ id: "vg" }));
  const [job] = posted();
  assert.deepEqual([job.kind, job.model, job.sessionId, job.assets], ["mix", "ai-mix", "p", ["asset-v"]]);
  assert.deepEqual(job.mix.post, { clips: [{ asset: 0 }], subtitles: {} });
  assert.equal(job.expectedCostUnits, 0);
  assert.equal(asked.filter(([path]) => path === "/jobs/quote").length, 1);
  const card = p.data.messages.at(-1).gen;
  assert.deepEqual([card.steps, card.titled, card.status], ["加字幕", true, "queued"]);
  await p.addSubtitles(tap({ id: "vg" })); // tapped again while it runs
  assert.equal(posted().length, 1);
  assert.match(errors.at(-1), /正在处理/);
  assert.equal(p.data.working, "");
});

test("配声音 shows every row's points and a tap on one is all it takes", async () => {
  const { p, component, sheets, pick, posted } = await open([video("v")]);
  const done = p.addSound(tap({ id: "vg" }));
  await settle();
  assert.equal(sheets[0].items[0].value, "核价中…");
  assert.deepEqual(plain(component.data.items.map((i) => [i.key, i.value || ""])),
    [["both", "12 积分"], ["music", "12 积分"], ["effects", "12 积分"], ["read", ""], ["translate", "不扣积分"], ["separate", "不扣积分"], ["mute", "不扣积分"], ["own", ""]]);
  await pick("both");
  await done;
  const [job] = posted();
  assert.deepEqual([job.mix.aiMusic, !!job.mix.post.effects, job.expectedCostUnits], [true, true, 1200]);
});

test("去掉声音 is one tap of 配声音: all of the video's sound goes, for nothing", async () => {
  const { p, pick, posted } = await open([video("v")]);
  const done = p.addSound(tap({ id: "vg" }));
  await pick("mute");
  await done;
  const [job] = posted();
  assert.deepEqual([job.assets, job.mix.post, job.mix.aiMusic, job.expectedCostUnits], [["asset-v"], { clips: [{ asset: 0 }], voice: "mute" }, undefined, 0]);
});

test("music asked for in one tap is not made twice, though the server says how loud it is", async () => {
  const mix = { style: "post", keepOriginalAudio: true, aiMusic: true, musicVolume: 0.3, soundModel: "seed", post: { clips: [{ asset: 0 }] } };
  const { p, pick, posted, errors } = await open([video("v")], { adds: { mix, duration: 10 } });
  for (const [key, jobs] of [["music", 1], ["music", 1], ["effects", 2]]) {
    const done = p.addSound(tap({ id: "vg" }));
    await pick(key);
    await done;
    assert.equal(posted().length, jobs, key);
  }
  assert.deepEqual(plain(errors), ["这一步正在处理，完成后会出现在对话里"]);
});

test("another frame fills it, and is not made twice though the server keeps the job as the 后期 before it done again", async () => {
  // The video had subtitles put on here: the server makes it from the video before them, with them set in the new frame.
  const mix = { style: "post", keepOriginalAudio: true, post: { clips: [{ asset: 0 }], crop: true, subtitles: {} } };
  const { p, pick, posted, errors } = await open([video("v")], { adds: { assets: ["asset-before"], mix, prompt: "改成 16:9，加字幕" } });
  for (const jobs of [1, 1]) {
    const done = p.workOver("asset-v");
    await settle();
    await pick("ratio");
    await pick("16:9");
    await done;
    assert.equal(posted().length, jobs);
  }
  const [job] = posted();
  assert.deepEqual([job.ratio, job.assets, job.mix.post, job.expectedCostUnits], ["16:9", ["asset-v"], { clips: [{ asset: 0 }], crop: true }, 0]);
  assert.deepEqual(plain(errors), ["这一步正在处理，完成后会出现在对话里"]);
});

test("后期 of a video opens 配声音 as a sheet of its own, each row with its own points", async () => {
  const units = (mix) => (mix.aiMusic ? 100 : 0) + (mix.post.effects ? 700 : 0) + (mix.post.translate ? 600 : 0);
  const { p, component, pick, posted } = await open([video("v")], { "/jobs/quote": (body) => ({ units: units(body.mix), billingEnabled: true, sufficient: true, availableUnits: 99999 }) });
  const done = p.workOver("asset-v");
  await settle();
  const rows = () => plain(component.data.items.map((i) => [i.key, i.value || ""]));
  assert.deepEqual(rows(), [["subtitles", "不扣积分"], ["erase", "不扣积分"], ["lines", ""], ["sound", ""], ["ratio", "不扣积分"], ["speed", "不扣积分"], ["look", "不扣积分"]]);
  await pick("sound");
  assert.deepEqual(rows(), [["both", "8 积分"], ["music", "1 积分"], ["effects", "7 积分"], ["read", ""], ["translate", "6 积分"], ["separate", "不扣积分"], ["mute", "不扣积分"], ["own", ""]]);
  await pick("music");
  await done;
  assert.deepEqual([posted()[0].expectedCostUnits, posted()[0].mix.aiMusic, posted()[0].assets], [100, true, ["asset-v"]]);
});

test("a language is chosen on a second sheet; what cannot be made here says why", async () => {
  const a = await open([video("v")]);
  const done = a.p.addSound(tap({ id: "vg" }));
  await a.pick("translate");
  assert.deepEqual(plain(a.component.data.items.map((i) => i.key)), ["英语", "日语"]);
  await a.pick("日语");
  await done;
  assert.equal(a.posted()[0].mix.post.translate, "日语");

  const b = await open([video("v")], { "/jobs/quote": () => ({ error: "视频要在 4 秒到 6 分钟之间" }) });
  const refused = b.p.addSound(tap({ id: "vg" }));
  await b.pick("separate");
  await refused;
  assert.deepEqual([b.posted().length, b.component.data.items[4].off], [0, true]);
  assert.match(b.errors.at(-1), /4 秒/);
});

test("a price that has gone up since the row showed it is asked again", async () => {
  let units = 1200;
  const { h, p, pick, posted } = await open([video("v")], { "/jobs/quote": () => ({ units, billingEnabled: true, sufficient: true, availableUnits: 99999 }) });
  const dialogs = [];
  h.wx.showModal = async (o) => (dialogs.push(o), { confirm: false });
  const done = p.addSound(tap({ id: "vg" }));
  await settle();
  units = 2400;
  await pick("music");
  await done;
  assert.deepEqual([dialogs.length, posted().length], [1, 0]);
});

test("更多 asks the Agent to shorten or join, and offers joining only with several videos", async () => {
  const one = await open([video("v")]);
  void one.p.moreTools(tap({ id: "vg" }));
  await settle();
  assert.deepEqual(plain(one.component.data.items.map((i) => i.key)), ["still", "trim", "erase", "lines", "cover", "ratio", "speed", "look"]);
  one.p.setData({ prompt: "写到一半" });
  await one.pick("trim");
  const [said] = one.posted();
  assert.deepEqual([said.kind, said.about, said.sessionId, said.assets], ["chat", "asset-v", "p", []]);
  assert.match(said.prompt, /剪短/);
  assert.equal(one.p.data.prompt, "写到一半");

  const read = await open([video("v")]); // a 旁白 is written by who has seen the video
  void read.p.addSound(tap({ id: "vg" }));
  await read.pick("read");
  assert.deepEqual([read.posted()[0].kind, read.posted()[0].about], ["chat", "asset-v"]);
  assert.match(read.posted()[0].prompt, /写一段.*旁白，配音/);

  const cover = await open([video("v")]);
  void cover.p.moreTools(tap({ id: "vg" }));
  await cover.pick("cover");
  assert.deepEqual([cover.posted()[0].kind, cover.posted()[0].about], ["chat", "asset-v"]);
  assert.match(cover.posted()[0].prompt, /做一张封面/);

  const two = await open([video("w"), video("v")]);
  void two.p.moreTools(tap({ id: "wg" }));
  await two.pick("join");
  assert.deepEqual([two.posted()[0].kind, "about" in two.posted()[0]], ["chat", false]);
});

test("调色 is two taps and free: a colour of the video, in its project", async () => {
  const { p, pick, component, posted, errors } = await open([video("v")]);
  void p.moreTools(tap({ id: "vg" }));
  await pick("look");
  assert.deepEqual(plain(component.data.items.map((i) => [i.title, i.value])).slice(0, 3), [["调亮", "不扣积分"], ["更鲜艳", "不扣积分"], ["偏暖", "不扣积分"]]);
  await pick("warm");
  const [job] = posted();
  assert.deepEqual([job.mix.post, job.sessionId, job.expectedCostUnits], [{ clips: [{ asset: 0 }], look: ["warm"] }, "p", 0]);
  assert.deepEqual(errors, []);
});

test("做成视频 is said of the picture on that card, and what the server attached is read in", async () => {
  const made = { ...video("i"), input: { kind: "image", prompt: "画", sessionId: "p", assets: [] } };
  const file = { id: "asset-i", version: 1, data: { type: "image/png", size: 9, url: "/m/i.png" } };
  let reads = 0;
  const { p, posted } = await open([made], {
    adds: { assets: ["asset-i"] },
    "/agent/sessions/p": () => (reads++, { id: "p", version: 2, data: { title: "t", skill: "general", assets: ["asset-i"] }, assets: [file] }),
  });
  await p.animate(tap({ id: "ig" }));
  await settle();
  const [said] = posted();
  assert.deepEqual([said.kind, said.prompt, said.about, said.assets], ["chat", "把刚才这张图做成视频", "asset-i", []]);
  assert.deepEqual([reads, plain(p.data.materials.map((m) => m.id))], [1, ["asset-i"]]);
  // Known by now: the project is not read again.
  p.setData({ prompt: "让刚才的图片动起来", messages: p.data.messages.filter((m) => m.role !== "assistant") });
  p.history = p.history.filter((j) => j.input.kind !== "chat");
  await p.send();
  await settle();
  assert.deepEqual([posted().length, reads], [2, 1]);
});

test("without AI sounds, 配声音 is the tools for the user's own audio", () => {
  const { soundTools, titleTools, shapeTools, videoTools } = harness().service("video-tools");
  const bare = { ...config, post: { hear: false }, soundSkills: config.soundSkills.slice(3) };
  assert.deepEqual(plain(soundTools(bare, "v").map((t) => [t.key, t.page])),
    [["sound-music", "/pages/mix/sound?action=music"], ["sound-separate", "/pages/mix/sound?action=separate"], ["mute", null]]); // …and all of it taken off, which takes no model
  assert.deepEqual(plain(titleTools(bare, "v").map((t) => t.key)), ["erase", "lines"]);
  assert.equal(titleTools(bare, "v")[0].page, "/pages/mix/remove-subtitles");
  assert.deepEqual(plain(shapeTools({ ...config, post: undefined }, "v")), []);
  assert.equal(videoTools(config, "v").find((t) => t.key === "sound").more.length, 7);
});
