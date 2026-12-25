const { test } = require("node:test");
const assert = require("node:assert/strict");
const { open, plain, tap, settle, config, video } = require("./agent-post-fixture.cjs");

// What a finished video can be given without any model, and 一键精修, which leaves all of it to the Agent.
const now = { "/mix/config": () => ({ ...config, post: { ...config.post, tight: true, clean: true } }) };
const keys = (c) => plain(c.data.items.map((i) => i.key));

test("更多 lists the free moves of a server that has them, each one tap and one job", async () => {
  const one = await open([video("v")], now);
  void one.p.moreTools(tap({ id: "vg" }));
  await settle();
  assert.deepEqual(keys(one.component), ["still", "trim", "erase", "lines", "words", "cover", "tight", "ratio", "speed", "look", "moves"]);
  await one.pick("tight");
  const [job] = one.posted();
  assert.deepEqual([job.mix.post, job.sessionId, job.expectedCostUnits], [{ clips: [{ asset: 0 }], tight: true }, "p", 0]);

  for (const [key, edit] of Object.entries({ flip: { flip: true }, turn: { turn: 90 }, left: { turn: 270 }, reverse: { reverse: true }, fades: { fades: "both" } })) {
    const { p, component, pick, posted, errors } = await open([video("v")], now);
    void p.moreTools(tap({ id: "vg" }));
    await pick("moves");
    assert.deepEqual(keys(component), ["flip", "turn", "left", "reverse", "fades"]);
    assert.ok(component.data.items.every((i) => i.value === "不扣积分"));
    await pick(key);
    assert.deepEqual([posted()[0].mix.post, errors], [{ clips: [{ asset: 0 }], ...edit }, []]);
  }
});

test("降噪 is with the sounds, after 写旁白", async () => {
  const { p, component, pick, posted } = await open([video("v")], now);
  void p.addSound(tap({ id: "vg" }));
  await settle();
  assert.deepEqual(keys(component), ["both", "music", "effects", "read", "translate", "separate", "clean", "mute", "own"]);
  await pick("clean");
  assert.deepEqual(posted()[0].mix.post, { clips: [{ asset: 0 }], clean: true });
});

test("加花字 is written by who has seen the video", async () => {
  const { p, pick, posted } = await open([video("v")], now);
  void p.moreTools(tap({ id: "vg" }));
  await pick("words");
  assert.deepEqual([posted()[0].kind, posted()[0].about], ["chat", "asset-v"]);
  assert.match(posted()[0].prompt, /花字/);
});

test("一键精修 is on the newest untouched video, and is one message about it", async () => {
  const { p, posted } = await open([video("w"), video("v")]);
  const newest = p.data.messages.filter((m) => m.gen?.asset).at(-1);
  assert.equal(p.data.polishId, newest.id);
  p.setData({ prompt: "写到一半" });
  await p.polish(tap({ id: newest.id }));
  await settle();
  const [said] = posted();
  assert.deepEqual([said.kind, said.about, posted().length, p.data.prompt], ["chat", newest.gen.asset, 1, "写到一半"]);
  assert.match(said.prompt, /精修/);
});

test("一键精修 is not offered on a video already worked over, on a part of a drama, or with no video", async () => {
  const worked = { ...video("m", { kind: "mix", prompt: "加字幕", assets: ["asset-v"], mix: { style: "post", post: { clips: [{ asset: 0 }], subtitles: {} } } }), createdAt: "2026-12-24T01:00:00Z" };
  assert.equal((await open([worked, video("v")])).p.data.polishId, "");
  const picture = { ...video("i"), input: { kind: "image", prompt: "画", sessionId: "p", assets: [] } };
  assert.equal((await open([picture])).p.data.polishId, "");
  assert.equal((await open([])).p.data.polishId, "");
  const { p } = await open([video("v")]);
  const gen = p.data.messages.find((m) => m.gen?.asset).gen;
  gen.part = 1; gen.parts = 3;
  await p.pricePost();
  assert.equal(p.data.polishId, "");
});
