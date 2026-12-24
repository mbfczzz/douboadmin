const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const { wxmlToJs } = require("miniprogram-compiler");
const { harness } = require("./harness.cjs");

// The Agent's 后期 plan as the server writes it (core/agent_post_bind.go).
const plain = (v) => JSON.parse(JSON.stringify(v));
const settle = async () => { for (let i = 0; i < 12; i++) await new Promise(setImmediate); };
const input = {
  kind: "mix", model: "ai-mix", prompt: "", resolution: "", ratio: "9:16", duration: 0, voice: "温柔女声", assets: ["a1", "a2"],
  mix: { style: "post", aiMusic: true, musicVolume: 0.3, post: { clips: [{ asset: 0, to: 13.2 }, { asset: 1 }], narration: "那一夜，雨下了很久。", subtitles: {} } },
};
const steps = ["拼接 2 段", "剪辑", "改成 9:16", "配乐", "旁白", "加字幕"];
const block = (fields) => "拼好并配上旁白。\n```plan\n" + JSON.stringify({ kind: "post", title: "雨夜成片", clips: [{ video: "成片1" }], duration: 28.2, steps, input, ...fields }) + "\n```";
const reply = (id, result) => ({ id, status: "succeeded", result, createdAt: "2026-12-24T00:00:00Z", input: { kind: "chat", prompt: "拼起来", sessionId: "p", assets: [] } });
const job = (id, status, of = input) => ({ id, status, createdAt: "2026-12-24T00:01:00Z", input: { ...of, sessionId: "p", prompt: steps.join("，"), duration: 29 } });

const parts = "pages/agent/parts/";
const code = wxmlToJs(process.cwd(), {
  wxmlList: ["pages/agent/index.wxml", "utils/prompt-text.wxml", ...fs.readdirSync(parts).filter((n) => n.endsWith(".wxml")).map((n) => parts + n)],
  wxsList: ["utils/mentions.wxs", "pages/agent/skill-suggestions.wxs", "pages/agent/composer.wxs", "pages/agent/gen-card.wxs"],
});
const ctx = vm.createContext({ window: { __webview_engine_version__: 0.02 } });
const render = vm.runInContext("(function(){" + code + "})()", ctx)("pages/agent/index.wxml");
const nodes = (n) => [n, ...Array.from(n?.children || []).flatMap(nodes)];
const words = (n) => nodes(n).filter((c) => typeof c === "string").join("");
const card = (data) => {
  const all = nodes(render(vm.runInContext("(" + JSON.stringify(data) + ")", ctx)));
  return { post: all.filter((n) => /(^| )post-card/.test(n.attr?.class || "")), plans: all.filter((n) => /^plan-card(?!.*post-card)/.test(n.attr?.class || "")) };
};

async function open(jobs, server) {
  const h = harness(), p = h.page("agent"), sent = [], errors = [];
  await h.api.signIn();
  const list = jobs.slice();
  h.wx.showToast = ({ title }) => errors.push(title);
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1].split("?")[0], body = o.data && plain(o.data);
    const answer = (data, statusCode = 200) => queueMicrotask(() => o.success({ statusCode, data }));
    if (path === "/jobs/quote") { const q = server(body); return answer(q.error ? q : { billingEnabled: true, sufficient: true, availableUnits: 99999, ...q }, q.error ? 400 : 200); }
    if (path === "/jobs" && o.method === "POST") { sent.push(body); const made = job("made" + sent.length, "queued", body); list.unshift(made); return answer(made); }
    if (path === "/jobs") return answer({ items: list, total: list.length, page: 1, size: 12 });
    return answer({});
  };
  p.setData({ ready: true, session: { id: "p", version: 1, data: { title: "t", skill: "general", assets: [] }, assets: [] }, model: "chat" });
  await p.load(true);
  await settle();
  // tap: once its points have been on the button a moment; quick: at the moment they came.
  const quick = (id) => p.runPost({ currentTarget: { dataset: { id } } });
  return { h, p, sent, errors, list, quick, tap: (id) => (p.setData({ "postPrice.at": 0 }), quick(id)) };
}

test("a 后期 plan is one card that says what it does and reads out its 旁白, with its points on the button", async () => {
  const { p } = await open([reply("r", block())], () => ({ units: 1860 }));
  const message = p.data.messages.at(-1);
  assert.equal(message.plan, undefined);
  assert.deepEqual([message.text, message.post.title, message.post.meta, plain(message.post.steps), message.post.said],
    ["拼好并配上旁白。", "雨夜成片", "成片约 28 秒", steps, "那一夜，雨下了很久。"]);
  const { post, plans } = card(p.data);
  assert.deepEqual([post.length, plans.length], [1, 0]);
  assert.match(words(post[0]), /雨夜成片.*拼接 2 段.*“那一夜，雨下了很久。”.*确认处理.*18\.60 积分/);
});

test("确认处理 sends the server's own job once; done, the card offers it again", async () => {
  const { p, sent, tap, errors } = await open([reply("r", block())], () => ({ units: 1860 }));
  const id = p.data.messages.at(-1).id;
  await Promise.all([tap(id), tap(id)]);
  assert.equal(sent.length, 1);
  const { idempotencyKey, expectedCostUnits, sessionId, ...asked } = sent[0];
  assert.deepEqual([asked.assets, asked.mix, asked.ratio, asked.voice], [input.assets, input.mix, "9:16", "温柔女声"]);
  assert.deepEqual([expectedCostUnits, sessionId], [1860, "p"]);
  assert.equal(p.data.messages.find((m) => m.id === id).post.made, true);
  assert.match(words(card(p.data).post[0]), /再做一次/);
  await tap(id);
  assert.equal(sent.length, 1);
  assert.match(errors.at(-1), /正在处理/);
});

// 音乐小一点 after a 后期 is done: a new plan, not the one already carried out.
test("a plan shown again as it was (from what the phone kept) still has its points on the button", async () => {
  let quotes = 0;
  const { p } = await open([reply("r", block())], () => (quotes++, { units: 410 }));
  assert.deepEqual([p.data.postPrice.id, p.data.postPrice.units, quotes], ["ra", 410, 1]);
  p.setData({ postPrice: { id: "", text: "" } }); // as a page opened anew has it
  await p.load(true); // the same conversation: nothing in it changed
  await settle();
  assert.deepEqual([p.data.postPrice.id, p.data.postPrice.text, quotes], ["ra", "4.10 积分", 2]);
  await p.load(true);
  await settle();
  assert.equal(quotes, 2, "priced once");
});

test("a plan that only changes how loud, how written or whose voice is still to be done", async () => {
  const other = (mix, rest = {}) => ({ ...input, ...rest, mix: { ...input.mix, ...mix } });
  for (const [change, made] of [[other({}), true], [other({ musicVolume: 0.12 }), undefined], [other({ musicNote: "轻快" }), undefined],
    [other({ captionStyle: "glow" }), undefined], [other({}, { voice: "沉稳男声" }), undefined], [other({ aiMusic: false, music: "asset:m", musicVolume: 0.3 }), undefined]]) {
    const { p, sent, tap } = await open([reply("r2", block({ input: change })), job("done", "succeeded"), reply("r", block())], () => ({ units: 0 }));
    const { post, id } = p.data.messages.at(-1);
    assert.equal(post.made, made, JSON.stringify(change));
    assert.match(words(card(p.data).post.at(-1)), made ? /再做一次/ : /确认处理.*不扣积分/);
    await tap(id);
    assert.equal(sent.length, 1);
  }
});

// The server keeps on a finished job only what it had to leave out (job_view.go).
test("a finished 后期 says what it could not do, else what it did", async () => {
  for (const [stage, note] of [["", "拼接 2 段，剪辑"], ["没听到清楚的说话声，没有加字幕", "没听到清楚的说话声，没有加字幕"]]) {
    const { p } = await open([{ ...job("done", "succeeded"), resultAssetId: "a9", stage }], () => ({ units: 0 }));
    const done = nodes(render(vm.runInContext("(" + JSON.stringify(p.data) + ")", ctx))).filter((n) => /^gen-note/.test(n.attr?.class || ""));
    assert.equal(done.length, 1);
    assert.match(words(done[0]), new RegExp("^" + note));
    assert.equal(p.data.messages.at(-1).gen.titled, !stage); // else 加字幕 is offered again
  }
});

test("a price that rose is asked again, one that cannot be had says why", async () => {
  let units = 1860;
  const { h, p, sent, tap } = await open([reply("r", block())], () => ({ units }));
  const dialogs = [];
  h.wx.showModal = async (o) => (dialogs.push(o), { confirm: false });
  units = 3000;
  await tap(p.data.messages.at(-1).id);
  assert.deepEqual([dialogs.length, sent.length], [1, 0]);

  const gone = await open([reply("r", block())], () => ({ error: "视频已删除，请重新选择" }));
  assert.equal(gone.p.data.postPrice.note, "视频已删除，请重新选择");
  assert.match(words(card(gone.p.data).post[0]), /视频已删除/);
});

test("what a plan leaves unsaid is said plainly: its title, which part it is, where its first picture is from", () => {
  const { readPost, readFilm, partName, joinNote, sameWork } = harness().service("../utils/post-plan");
  const bare = { ...input, voice: "", ratio: "", mix: { style: "post", post: { clips: [{ asset: 0 }] } } };
  const { input: job, ...shown } = readPost({ kind: "post", steps: ["加字幕", 7, "  "], input: bare });
  assert.deepEqual([plain(shown), job], [{ title: "后期处理", steps: ["加字幕"], meta: "" }, bare]);
  assert.deepEqual([{}, { part: 1 }, { part: 1, parts: 1 }, { part: 2, parts: 6 }].map(partName), ["", "第 1 段", "第 1 段", "第 2/6 段"]);
  assert.deepEqual([{ part: 1, from: "v" }, { part: 3, from: "v", fromAt: 12.44 }, { part: 2 }].map(joinNote),
    ["首帧已取好：上一条视频的最后一帧", "首帧已取好：第 2 段第 12.4 秒的画面", ""]);
  assert.deepEqual(plain([readFilm({ part: 0, film: { title: "雨夜" } }), readFilm({ part: 2.7, film: { title: "雨夜", parts: [1] }, from: "v", fromAt: -1 }), readFilm({ part: 1 })]),
    [{}, { part: 2, parts: 2, film: "雨夜", from: "v", fromAt: 0 }, { part: 1, parts: 1, film: "" }]);
  // The same work, however the music's loudness was written; other work when anything of it differs.
  const loud = (musicVolume) => ({ ...input, mix: { ...input.mix, musicVolume } });
  assert.deepEqual([sameWork(loud(undefined), loud(0.3)), sameWork(loud(0.3), loud(0.5)), sameWork(input, { ...input, ratio: "16:9" }), sameWork(input, { ...input, mix: { style: "fast" } })], [true, false, false, false]);
});

test("a 后期 plan without its job cannot be confirmed, and is never taken for a generation", () => {
  const { splitReply } = harness().service("../utils/agent-plan");
  for (const fields of [{ input: undefined }, { input: { ...input, mix: { style: "post" } } }, { steps: [] }, { input: { ...input, kind: "video" } }]) {
    const r = splitReply(block(fields));
    assert.deepEqual([r.plan, r.post, r.broken], [undefined, undefined, true], JSON.stringify(fields));
  }
});

test("确认处理 tapped the moment its points came asks them first; a quote that fails is not asked again on every look", async () => {
  const { h, p, sent, quick } = await open([reply("r", block())], () => ({ units: 1860 }));
  const id = p.data.messages.at(-1).id, asked = [];
  let yes = false;
  h.wx.showModal = async (o) => (asked.push(o.content), { confirm: yes });
  await quick(id); // the finger was already on its way when "18.60 积分" was painted
  assert.deepEqual([sent.length, asked.length, /^18\.60 积分/.test(asked[0])], [0, 1, true]);
  yes = true;
  await quick(id);
  assert.deepEqual([sent.length, sent[0].expectedCostUnits], [1, 1860]);

  let quotes = 0;
  const failing = await open([reply("r", block())], () => (quotes++, { error: "读不出那条视频的时长" }));
  assert.deepEqual([quotes, failing.p.data.postPrice.note], [1, "读不出那条视频的时长"]);
  for (let i = 0; i < 4; i++) { // the conversation is looked at again while something else is being made
    failing.list.unshift(job("other" + i, "running", { kind: "image", prompt: "画", sessionId: "p", assets: [] }));
    await failing.p.load(true);
    await settle();
  }
  assert.deepEqual([quotes, failing.p.data.postPrice.note], [1, "读不出那条视频的时长"]);
});

test("a job that went is known as sent even when the list cannot be read again; one tapped then left for another page is not sent", async () => {
  const { h, p, sent, errors, tap } = await open([reply("r", block())], () => ({ units: 1860 }));
  const id = p.data.messages.at(-1).id, pass = h.wx.request;
  h.wx.request = (o) => (o.url.includes("/jobs?") ? queueMicrotask(() => o.fail({ errMsg: "request:fail" })) : pass(o));
  await tap(id);
  await tap(id); // the card could not be shown as sent: a second tap makes no second job
  assert.deepEqual([sent.length, /正在处理/.test(errors.at(-1)), p.data.generating], [1, true, false]);

  const away = await open([reply("r", block())], () => ({ units: 1860 }));
  const quote = away.h.wx.request;
  away.h.wx.request = (o) => { if (o.url.endsWith("/jobs/quote")) away.p.visible = false; quote(o); }; // another tab, before the points were checked again
  await away.tap(away.p.data.messages.at(-1).id);
  assert.deepEqual([away.sent.length, away.p.data.generating], [0, false]);
});
