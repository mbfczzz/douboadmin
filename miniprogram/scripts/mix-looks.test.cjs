const test = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const base = {
  enabled: true, autoFilm: true, storyboard: true, distinctBatch: true, maxVariants: 5,
  model: { id: "ai-mix", durations: [15, 30], resolutions: ["720p"], ratios: ["9:16"] },
  voiceModels: [{ id: "tts", voices: ["清亮"], name: "配音" }],
};
const tap = dataset => ({ currentTarget: { dataset } });
async function open(config, draft) {
  const h = harness(), page = h.page("mix"), sent = [];
  await h.api.signIn();
  h.api.request = async () => config;
  h.api.submitInput = async input => (sent.push(input), { id: "job" });
  if (draft) {
    h.storage.set("mix-draft", draft);
    page.onShow();
    await new Promise(setImmediate);
  }
  await page.load();
  page.setData({ assets: [{ id: "a", isImage: true, data: { type: "image/png", url: "/a" } }] });
  return { page, sent };
}

test("a chosen look goes with the mix, AI 来选 sends none", async () => {
  const send = async prepare => {
    const { page, sent } = await open({ ...base, looks: ["beat", "outfit"] });
    assert.deepEqual(Array.from(page.data.looks, l => l.value), ["", "beat", "outfit"], "only what the server knows");
    prepare(page);
    await page.generate();
    return sent[0].mix;
  };
  const beat = page => page.option(tap({ field: "look", value: "beat" }));
  assert.equal((await send(() => {})).look, undefined);
  assert.equal((await send(beat)).look, "beat");
  const manual = await send(page => {
    beat(page);
    page.option(tap({ field: "auto", value: false }));
  });
  assert.deepEqual([manual.style, manual.look], ["clean", undefined], "a manual mix has its own styles");
});

test("a server without looks is never sent one", async () => {
  const { page, sent } = await open(base);
  page.setData({ look: "beat" });
  await page.generate();
  assert.deepEqual([page.data.looks.length, sent[0].mix.look], [0, undefined]);
});

test("再编辑 keeps the look, unless it is no longer offered", async () => {
  const draft = { kind: "mix", prompt: "", assets: [], duration: 15, ratio: "9:16", resolution: "720p",
    mix: { style: "auto", look: "outfit", keepOriginalAudio: true, narration: false, captions: true, musicVolume: 0.2 } };
  assert.equal((await open({ ...base, looks: ["outfit"] }, draft)).page.data.look, "outfit");
  assert.equal((await open({ ...base, looks: ["beat"] }, draft)).page.data.look, "");
});

test("先看方案 is a plain switch, a suggestion fills the change and clears again", async () => {
  const { page } = await open(base);
  page.toggle({ currentTarget: { dataset: { field: "choosing" } }, detail: { value: true } });
  assert.deepEqual([page.data.choosing, page.data.on.choosing], [true, undefined]);
  const text = page.data.tweaks[0];
  page.tweak(tap({ text }));
  assert.equal(page.data.change, text);
  page.tweak(tap({ text }));
  assert.equal(page.data.change, "");
});
