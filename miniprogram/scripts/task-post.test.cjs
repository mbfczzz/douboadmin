const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const { pickRow, shut } = require("./agent-post-fixture.cjs");

// 后期 and 截帧 on a task's page: what is on offer for this video, and where what comes of it goes.
const plain = (v) => JSON.parse(JSON.stringify(v));
const tap = (dataset) => ({ currentTarget: { dataset } });
const settle = async () => { for (let i = 0; i < 12; i++) await new Promise(setImmediate); };
const config = {
  enabled: true, subtitles: true, removeSubtitles: true, model: { id: "ai-mix", resolutions: ["720p"], durations: [10, 60] },
  translateLanguages: ["英语", "日语"], post: { erase: true, hear: true, dub: true, translate: true, separate: true },
  soundSkills: [["music", "AI 背景音乐"], ["redub", "一键重新配音"]].map(([id, name]) => ({ id: "sound-" + id, name, hint: "", icon: "sound" })),
};
const made = (input = {}, more = {}) => ({ id: "j", status: "succeeded", resultAssetId: "a", createdAt: "2026-12-24T00:00:00Z", ...more,
  input: { kind: "video", prompt: "她推开门", assets: [], resolution: "", ratio: "", duration: 0, ...input } });

async function open(job, server = {}) {
  const h = harness(), p = h.page("task-detail"), sent = [], asked = [], said = [];
  await h.api.signIn();
  h.wx.showToast = ({ title }) => said.push(title);
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1].split("?")[0], body = o.data && plain(o.data);
    const answer = (data, statusCode = 200) => queueMicrotask(() => o.success({ statusCode, data }));
    asked.push(path);
    if (server[path]) { const r = server[path](body); return answer(r.error ? { error: r.error } : r, r.error ? 400 : 200); }
    if (path === "/mix/config") return answer(server.config || config);
    if (path === "/jobs/quote") return answer({ units: body.mix.aiMusic ? 80 : 0, billingEnabled: true, sufficient: true, availableUnits: 99999 });
    if (path !== "/jobs") return answer({});
    sent.push(body);
    return server.gone && body.sessionId ? answer({ error: "创作项目不存在" }, 400) : answer({ id: "made", status: "queued", input: body });
  };
  const sheet = h.component("components/choice-sheet");
  p.selectComponent = (id) => (id === "#choice-sheet" ? sheet : null);
  h.pages.push(p);
  p.setData({ job: h.api.jobView(job), busy: false, working: false });
  const pick = async (key) => { await settle(); pickRow(sheet, key); await settle(); };
  const rows = () => plain(sheet.data.items.map((i) => [i.key, i.title, i.value || ""]));
  return { h, p, sent, asked, said, sheet, pick, rows };
}

test("后期: this video's tools; one tapped is sent in the task's own project, and its task opens", async () => {
  const { h, p, sent, pick, rows } = await open(made({ sessionId: "p" }));
  const done = p.workOver();
  await settle();
  assert.deepEqual([p.data.working, p.data.busy], [true, false]); // its own button turns, not 保存's
  assert.deepEqual(rows(), [["subtitles", "加字幕", "不扣积分"], ["erase", "去字幕", "不扣积分"], ["lines", "自己调字幕", ""], ["sound", "配声音", ""],
    ["ratio", "改横竖屏", "不扣积分"], ["speed", "变速", "不扣积分"], ["look", "调色", "不扣积分"]]);
  await p.workOver(); // a second tap while the sheet is open
  await pick("subtitles");
  await done;
  assert.deepEqual([sent.length, sent[0].sessionId, sent[0].assets, sent[0].mix.post, sent[0].expectedCostUnits], [1, "p", ["a"], { clips: [{ asset: 0 }], subtitles: {} }, 0]);
  assert.deepEqual([h.nav.at(-1).url, p.data.working], ["/pages/task-detail/index?id=made", false]);
});

test("后期: three sheets deep, the points of the language chosen are the ones sent", async () => {
  const quote = (body) => ({ units: body.mix.post.translate ? 250 : body.mix.aiMusic ? 80 : 0, billingEnabled: true, sufficient: true, availableUnits: 99999 });
  const { p, sent, sheet, pick } = await open(made(), { "/jobs/quote": quote });
  const done = p.workOver();
  await pick("sound");
  assert.equal(sheet.data.title, "配声音");
  await pick("translate");
  assert.deepEqual([sheet.data.title, plain(sheet.data.items.map((i) => i.key))], ["翻译成外语 · 2.50 积分", ["英语", "日语"]]);
  await pick("日语");
  await done;
  assert.deepEqual([sent[0].mix.post.translate, sent[0].expectedCostUnits, "sessionId" in sent[0]], ["日语", 250, false]);
});

test("后期: a tool with a page of its own opens there, with the video and its project", async () => {
  const { h, p, sent, pick } = await open(made({ sessionId: "p 1" }));
  const done = p.workOver();
  await pick("lines");
  await done;
  assert.deepEqual([h.nav.at(-1).url, sent.length, p.data.working], ["/pages/mix/subtitles?asset=a&session=p%201", 0, false]);
});

test("后期: what was done to the video before is put right from the original, never a second time over it", async () => {
  const titled = made({ kind: "mix", prompt: "加字幕", sessionId: "p", assets: ["v"], mix: { style: "post", post: { clips: [{ asset: 0 }], subtitles: {} } } });
  const { h, p, pick, rows } = await open(titled);
  const done = p.workOver();
  await settle();
  assert.deepEqual(rows().slice(0, 2), [["erase", "去字幕", "不扣积分"], ["lines", "改字幕", ""]]);
  await pick("lines");
  await done;
  assert.equal(h.nav.at(-1).url, "/pages/mix/subtitles?job=j&asset=a&session=p");
});

test("后期: a version of a video worked over before is not given subtitles by one tap, which it may have already", async () => {
  const version = (prompt, mix) => made({ kind: "mix", prompt, assets: ["v"], mix: { style: "post", post: { clips: [{ asset: 0 }] }, ...mix } });
  const keys = async (job) => {
    const { p, sheet } = await open(job);
    void p.workOver();
    await settle();
    return plain(sheet.data.items.map((i) => i.key)).slice(0, 3);
  };
  assert.deepEqual(await keys(version("配乐", { aiMusic: true })), ["erase", "lines", "sound"]);
  assert.deepEqual(await keys(made({ kind: "mix", prompt: "音乐", assets: ["v"], mix: { style: "sound", sound: { action: "music" } } })), ["erase", "lines", "sound"]);
  assert.deepEqual(await keys(version("去字幕", { post: { clips: [{ asset: 0 }], erase: true } })), ["subtitles", "erase", "lines"]);
  assert.deepEqual(await keys(made()), ["subtitles", "erase", "lines"], "a video as it was generated has none");
});

test("后期: the project deleted since does not hold the video back; a refusal is said and frees the button", async () => {
  const gone = await open(made({ sessionId: "p" }), { gone: true });
  const done = gone.p.workOver();
  await gone.pick("erase");
  await done;
  assert.deepEqual([gone.sent.map((i) => i.sessionId || ""), gone.h.nav.at(-1).url], [["p", ""], "/pages/task-detail/index?id=made"]);

  const refused = await open(made(), { "/jobs": () => ({ error: "去字幕暂不可用，请去掉这一项再试" }) });
  const tried = refused.p.workOver();
  await refused.pick("erase");
  await tried;
  assert.deepEqual([refused.said, refused.h.nav.length, refused.p.data.working], [["去字幕暂不可用，请去掉这一项再试"], 0, false]);
});

test("后期: closed without a choice, left meanwhile, or nothing on offer", async () => {
  const closed = await open(made());
  const done = closed.p.workOver();
  await settle();
  shut(closed.sheet);
  await done;
  assert.deepEqual([closed.sent.length, closed.h.nav.length, closed.p.data.working], [0, 0, false]);

  for (const [when, jobs] of [["/jobs/quote", 0], ["/jobs", 1]]) { // hidden before it is sent: not sent; after: sent, and its task opens once this page is back
    const left = await open(made());
    const going = left.p.workOver();
    const answer = left.h.wx.request;
    left.h.wx.request = (o) => { if (o.url.endsWith(when)) left.p.visible = false; answer(o); };
    await left.pick("erase");
    assert.deepEqual([left.sent.length, left.h.nav.length, left.said], [jobs, 0, []], when);
    left.p.visible = true;
    await going;
    assert.deepEqual([left.h.nav.map((n) => n.url), left.p.data.working], [jobs ? ["/pages/task-detail/index?id=made"] : [], false], when);
  }
  const closedUnder = await open(made()); // the page closed meanwhile: nothing opens
  const sent = closedUnder.p.workOver();
  const pass = closedUnder.h.wx.request;
  closedUnder.h.wx.request = (o) => { if (o.url.endsWith("/jobs")) closedUnder.p.destroyed = true; pass(o); };
  await closedUnder.pick("erase");
  await sent;
  assert.deepEqual([closedUnder.sent.length, closedUnder.h.nav.length], [1, 0]);

  const none = await open(made(), { config: { enabled: false } });
  await none.p.workOver();
  assert.deepEqual([none.said, none.p.data.working], [["后期处理暂未开放"], false]);

  for (const job of [made({}, { deleted: true }), made({}, { resultAssetId: "" })]) {
    const { p, asked } = await open(job);
    await p.workOver();
    p.still();
    assert.deepEqual([asked, p.data.working], [[], false]);
  }
});

test("截帧 opens on the video this task made", async () => {
  const { h, p } = await open(made({}, { resultAssetId: "a/1" }));
  p.still();
  assert.equal(h.nav.at(-1).url, "/pages/mix/still?asset=a%2F1");
});
