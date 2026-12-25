const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const { open, plain, tap, settle, config, video } = require("./agent-post-fixture.cjs");

// The one-tap tools at their edges: points not seen yet on a row that opens more, a message already full, a server with little to offer.
const priced = { "/jobs/quote": (body) => ({ units: body.mix?.post?.translate ? 2500 : 0, billingEnabled: true, sufficient: true, availableUnits: 99999 }) };

test("翻译成外语 tapped before its points showed: each language shows its own, and the one chosen goes at them", async () => {
  const { p, component, sheets, posted, pick } = await open([video("v")], priced);
  const done = p.addSound(tap({ id: "vg" }));
  await settle();
  component.opened = 0;
  component.pick(tap({ key: "translate", value: "核价中…" })); // the finger came down before the points did
  await settle();
  assert.deepEqual([sheets.at(-1).title, plain(component.data.items.map((i) => [i.key, i.value]))], ["翻译成外语", [["英语", "25 积分"], ["日语", "25 积分"]]]);
  await pick("日语");
  await done;
  assert.deepEqual(posted().map((j) => [j.mix.post.translate, j.expectedCostUnits]), [["日语", 2500]]);
});

test("翻译成外语 with its points seen: they head the languages, which need not repeat them", async () => {
  const { p, component, sheets, posted, pick } = await open([video("v")], priced);
  const done = p.addSound(tap({ id: "vg" }));
  await pick("translate");
  assert.deepEqual([sheets.at(-1).title, plain(component.data.items.map((i) => [i.key, i.value || ""]))], ["翻译成外语 · 25 积分", [["英语", ""], ["日语", ""]]]);
  await pick("英语");
  await done;
  assert.deepEqual(posted().map((j) => [j.mix.post.translate, j.expectedCostUnits]), [["英语", 2500]]);
});

test("a message, or a project, that is full takes no picture more and says how many it holds", async () => {
  const { h, p, errors } = await open([video("v")]);
  const files = (n, prefix) => Array.from({ length: n }, (_, i) => ({ id: prefix + i, label: "图片" + (i + 1), data: { type: "image/jpeg" } }));
  p.setData({ attached: files(9, "a") });
  await p.captureFrame(tap({ asset: "asset-v" }));
  assert.deepEqual([errors, h.nav.length, p.data.uploading], [["每条消息最多 9 个素材"], 0, false]);
  p.setData({ attached: [], materials: files(60, "m") });
  await p.captureFrame(tap({ asset: "asset-v" }));
  assert.deepEqual([errors.at(-1), h.nav.length, p.data.uploading], ["每个项目最多 60 个素材", 0, false]);
  p.setData({ materials: files(59, "m") });
  const done = p.captureFrame(tap({ asset: "asset-v" })); // room for one: the page to cut it out opens
  await settle();
  assert.equal(h.nav.length, 1);
  h.nav[0].events.picked([]);
  await done;
});

test("a 旁白 comes last where there is nothing of the user's own to set up; a plan's button with no plan does nothing", async () => {
  const { p, component, posted } = await open([video("v")], { "/mix/config": () => ({ ...config, soundSkills: [], post: { dub: true } }) });
  void p.addSound(tap({ id: "vg" }));
  await settle();
  assert.deepEqual(plain(component.data.items.map((i) => i.key)), ["both", "music", "effects", "read", "mute"]); // what is made, then what is taken off
  await p.runPost(tap({}));
  await p.runPost(tap({ id: "no-such-message" }));
  assert.equal(posted().length, 0);
});

test("a tool's page takes the video and its project along; with neither it opens as it is", () => {
  const { toolPage, postInput } = harness().service("video-tools");
  assert.equal(toolPage("/pages/mix/still"), "/pages/mix/still");
  assert.equal(toolPage("/pages/mix/subtitles", "a b"), "/pages/mix/subtitles?asset=a%20b");
  assert.equal(toolPage("/pages/mix/sound?action=music", "v", "p/1"), "/pages/mix/sound?action=music&asset=v&session=p%2F1");
  const input = postInput({ enabled: true }, "v", { speed: 2, ratio: "16:9", music: true }); // AI混剪 off sale: the server says so when it is sent
  assert.deepEqual(plain([input.model, input.ratio, input.assets, input.mix.aiMusic, input.mix.post]), ["", "16:9", ["v"], true, { clips: [{ asset: 0 }], speed: 2 }]);
});

test("an approval kept from a response that got lost is no approval now: tapped again before its points showed, they are asked", async () => {
  const { h, p, component, posted, errors } = await open([video("v")]);
  const pass = h.wx.request, asked = [];
  let lost = true;
  h.wx.request = (o) => (lost && o.method === "POST" && o.url.endsWith("/jobs") ? queueMicrotask(() => o.fail({ errMsg: "request:fail timeout" })) : pass(o));
  h.wx.showModal = async (o) => (asked.push(o.content), { confirm: true });
  const first = p.addSound(tap({ id: "vg" }));
  await settle();
  component.opened = component.painted = 0;
  component.pick(tap({ key: "music", value: "12 积分" })); // seen, and sent: the answer never came
  await first;
  assert.deepEqual([posted().length, asked.length, errors.length], [0, 0, 1]);
  lost = false;
  const again = p.addSound(tap({ id: "vg" }));
  await settle();
  component.opened = component.painted = 0;
  component.pick(tap({ key: "music", value: "核价中…" })); // this time the finger came before the points
  await again;
  assert.deepEqual([asked.length, /^12 积分/.test(asked[0]), posted().length, posted()[0].expectedCostUnits], [1, true, 1, 1200]);
});

test("a version of a video whose own making is not loaded may have subtitles already: 加字幕 opens its page instead of putting on a second set", async () => {
  const sped = { id: "s", status: "succeeded", resultAssetId: "asset-s", createdAt: "2026-12-24T00:00:00Z",
    input: { kind: "mix", prompt: "变速 1.5 倍", sessionId: "p", assets: ["asset-old"], mix: { style: "post", post: { clips: [{ asset: 0 }], speed: 1.5 } } } };
  for (const [older, pages, jobs] of [[true, ["/pages/mix/subtitles?asset=asset-s&session=p"], 0], [false, [], 1]]) {
    const { h, p, posted } = await open([sped]);
    assert.equal(p.data.messages.find((m) => m.id === "sg").gen.unsure, true);
    p.setData({ hasOlder: older }); // older: more of the conversation is still to be loaded
    await p.addSubtitles(tap({ id: "sg" }));
    assert.deepEqual([h.nav.map((n) => n.url), posted().length], [pages, jobs], older ? "more to load" : "all of it is here: made from the user's own video");
  }
  // A version of that version is no better known; the tools for it, attached to a message, leave the one-tap 加字幕 out too.
  const twice = { ...sped, id: "t", resultAssetId: "asset-t", input: { ...sped.input, prompt: "改成 16:9", assets: ["asset-s"] } };
  const chain = await open([twice, sped]);
  assert.equal(chain.p.data.messages.find((m) => m.id === "tg").gen.unsure, true);
  chain.p.setData({ hasOlder: true });
  void chain.p.workOver("asset-t");
  await settle();
  assert.deepEqual([chain.component.data.items.some((i) => i.key === "subtitles"), chain.component.data.items.some((i) => i.key === "lines")], [false, true]);
  // With what it was made from on the page, it is known: titled there, no 加字幕 here; untitled, one tap.
  const { p, posted } = await open([sped, { ...video("old"), resultAssetId: "asset-old" }]);
  assert.equal(p.data.messages.find((m) => m.id === "sg").gen.unsure, undefined);
  p.setData({ hasOlder: true });
  await p.addSubtitles(tap({ id: "sg" }));
  assert.equal(posted().length, 1);
});
