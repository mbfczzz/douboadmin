const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// What the conversation brings into view when it changes: `bottom` is where
// its scroll-view goes, "end-a"/"end-b" in turn for its very end.
const settle = async () => { for (let i = 0; i < 12; i++) await new Promise(setImmediate); };
const input = { kind: "mix", model: "ai-mix", prompt: "", assets: ["a1"], ratio: "", resolution: "", duration: 0, mix: { style: "post", post: { clips: [{ asset: 0 }], subtitles: {} } } };
const plan = "好的。\n```plan\n" + JSON.stringify({ kind: "post", title: "成片", steps: ["加字幕"], duration: 10, input }) + "\n```";
const turn = (id, status, result) => ({ id, status, result, createdAt: "2026-12-24T00:00:00Z", input: { kind: "chat", prompt: "加字幕", sessionId: "p", assets: [] } });
const video = (status) => ({ id: "v", status, resultAssetId: status === "succeeded" ? "a1" : "", createdAt: "2026-12-24T00:00:00Z", input: { kind: "video", prompt: "拍", sessionId: "p", assets: [] } });

async function open(first) {
  const h = harness(), p = h.page("agent");
  await h.api.signIn();
  let list = first;
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1].split("?")[0];
    queueMicrotask(() => o.success({ statusCode: 200, data: path === "/jobs" ? { items: list, total: list.length, page: 1, size: 12 } : { units: 0, billingEnabled: true } }));
  };
  p.setData({ session: { id: "p", version: 1, data: { title: "t", skill: "general", assets: [] }, assets: [] }, model: "chat" });
  p.stream = () => undefined;
  const look = async (next) => { list = next || list; await p.load(true); await settle(); return p.data.bottom; };
  await look();
  return { p, look };
}

test("a 后期 plan arriving shows its button, which is below its last message's top", async () => {
  const { look } = await open([turn("t", "running")]);
  assert.match(await look([turn("t", "succeeded", plan)]), /^end-/);
});

test("a new reply is shown from its top; one written where 正在构思 was, to its end", async () => {
  const { p, look } = await open([turn("t", "queued")]);
  assert.equal(p.data.bottom, "mta");
  assert.match(await look([turn("t", "succeeded", "写好了。")]), /^end-/); // the same place again would not move
  const next = await open([turn("t", "succeeded", "写好了。")]);
  assert.equal(await next.look([turn("u", "succeeded", "再来一条。"), turn("t", "succeeded", "写好了。")]), "mua");
});

test("a finished video's card grows its buttons into view; nothing moves otherwise", async () => {
  const { look } = await open([video("running")]);
  const waiting = await look();
  assert.equal(await look(), waiting);
  const done = await look([video("succeeded")]);
  assert.match(done, /^end-/);
  assert.equal(await look(), done);
});

test("who scrolled up to read is not pulled down by a card that finishes", async () => {
  const { p, look } = await open([video("running")]);
  const at = p.data.bottom;
  p.follow = false;
  assert.equal(await look([video("succeeded")]), at);
});
