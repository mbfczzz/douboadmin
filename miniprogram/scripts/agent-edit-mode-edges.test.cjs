const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// 编辑模式 when things go wrong: the server cannot say, refuses an edit,
// a model takes fewer pictures, the plan wants another resolution, or
// what can edit changes between the card's price and 确认生成.
const refs = (images) => ({ omni_ref: { image: { maxCount: images, maxSizeMB: 30 }, video: { maxCount: 3, maxSizeMB: 50, maxSeconds: 15 } } });
const video = (id, more = {}) => ({ id, name: id, kind: "video", modes: ["t2v", "omni_ref"], referenceTypes: ["image", "video"], durations: [5, 9, 10, 15], ratios: ["9:16"], resolutions: ["480p", "720p", "1080p"], referenceRules: refs(9), ...more });
const models = [video("plain"), video("editor"), video("one", { referenceRules: refs(1) })];
const footage = (id, pictures = 1) => [
  ...Array.from({ length: pictures }, (_, i) => ({ id: "p" + i, data: { type: "image/jpeg", size: 1000, url: "/p" + i + ".jpg" } })),
  { id, data: { type: "video/mp4", size: 2000, url: "/" + id + ".mp4", duration: 9.02 } },
];
const plan = (more = {}) => ({ kind: "video", title: "换人", duration: 10, ratio: "9:16", resolution: "720p", prompt: "编辑@视频1，把女主的脸换成@图片1", shots: [], editVideo: "视频1", faceSwap: true, ...more });
const options = (more = {}) => ({ seconds: 10, models: { editor: 2, one: 2 }, resolutions: { editor: ["480p", "720p"], one: ["720p"] }, ...more });

// look(n): the n-th edit-options answer (an object, 404 or 500).
async function open(materials, look, refuse = () => "") {
  const h = harness();
  await h.api.signIn();
  const quoted = [], asked = [], looks = [];
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data) => o.success({ statusCode: 200, data });
    if (path === "/config") return ok({ models });
    if (path.startsWith("/agent/edit-options/")) {
      const answer = look(looks.push(path));
      return typeof answer === "number" ? o.success({ statusCode: answer, data: { error: "暂不可用" } }) : ok(answer);
    }
    if (path === "/jobs/quote") {
      quoted.push(o.data);
      const why = refuse(o.data);
      return why ? o.success({ statusCode: 400, data: { error: why } }) : ok({ units: 600, billingEnabled: true });
    }
    return ok({ items: [], total: 0 });
  };
  h.wx.showModal = (o) => (asked.push(o), o.success?.({ confirm: true }));
  const page = h.page("agent");
  page.load = async () => {};
  page.poll = () => {};
  page.setData({ session: { id: "s1", version: 1, data: { title: "换人", skill: "general", assets: [] }, assets: [] }, materials });
  return { h, page, quoted, asked, looks };
}
const settle = async (page, quoted, n) => {
  for (let i = 0; quoted.length < n && i < 100; i++) await new Promise((r) => setTimeout(r, 5));
  await new Promise((r) => setTimeout(r, 10));
};

test("the server cannot say: the card asks to retry, 确认生成 never makes it another way", async () => {
  let fail = true;
  const { h, page, quoted } = await open(footage("v-fail"), () => (fail ? 503 : options()));
  page.setData({ messages: [{ id: "a", role: "assistant", plan: plan(), latest: true }] });
  await page.priceLatest();
  assert.equal(page.data.planPrice.failed, true);
  assert.equal(page.data.planPrice.note, "编辑能力暂时无法读取");
  assert.equal(quoted.length, 0, "not priced as another way");
  const sent = [];
  h.api.submitInput = async (input) => (sent.push(input), { id: "j", input });
  const asked = [];
  h.wx.showModal = (o) => (asked.push(o.content), o.success?.({ confirm: true }));
  await page.generatePlan({ currentTarget: { dataset: { id: "a" } } });
  assert.equal(sent.length, 0);
  fail = false;
  await page.retryQuote();
  assert.equal(quoted.at(-1).mode, "video_edit");
  page.onUnload();
});

test("an edit the server refuses falls back with its reason", async () => {
  const { page, quoted } = await open(footage("v-refuse"), () => options(), (q) => (q.mode === "video_edit" ? "视频编辑提示词最多 20 字，请精简后再试" : ""));
  page.setData({ messages: [{ id: "a", role: "assistant", plan: plan(), latest: true }] });
  await page.priceLatest();
  await settle(page, quoted, 3);
  assert.deepEqual(quoted.map((q) => q.mode), ["video_edit", "video_edit", "omni_ref"], "each editing model tried once, then the references");
  assert.equal(page.data.planPrice.note, "视频编辑提示词最多 20 字，将参考原片重新生成，人脸替换可能不成功（成片可能仍是原片人物）");
  page.onUnload();
});

test("a model's own picture limit and the nearest resolution", async () => {
  const { page, quoted } = await open(footage("v-limits", 2), () => options());
  page.setData({ messages: [{ id: "a", role: "assistant", plan: plan({ resolution: "1080p", prompt: "编辑@视频1，女主换成@图片1，衣服用@图片2" }), latest: true }] });
  await page.priceLatest();
  assert.deepEqual([...page.data.planModels.slice(0, 1).map((m) => m.id)], ["editor"], "the one-picture model is not offered for editing two");
  assert.equal(quoted.at(-1).resolution, "720p", "the nearest the edit allows, not its lowest");
  assert.match(page.data.planPrice.note, /^所选模型不支持 1080p，将改用 720p/);
  assert.match(page.data.planPrice.spec, /^编辑模式 · 10 秒（跟随原片）/);
  page.onUnload();
});

test("what can edit changes before 确认生成: priced again, not sent", async () => {
  let n = 0;
  const { h, page, quoted } = await open(footage("v-change"), () => (++n === 1 ? options() : options({ models: {} })));
  page.setData({ messages: [{ id: "a", role: "assistant", plan: plan(), latest: true }] });
  await page.priceLatest();
  assert.equal(quoted.at(-1).mode, "video_edit");
  const { loadEdit } = h.service("../pages/agent/edit-mode");
  void loadEdit; // the cache lasts a minute: let it expire
  const realNow = Date.now;
  Date.now = () => realNow() + 61000;
  try {
    const sent = [], asked = [];
    h.api.submitInput = async (input) => (sent.push(input), { id: "j", input });
    h.wx.showModal = (o) => (asked.push(o.title), o.success?.({ confirm: true }));
    await page.generatePlan({ currentTarget: { dataset: { id: "a" } } });
    assert.equal(sent.length, 0);
    assert.deepEqual(asked, ["生成方式有变化"]);
  } finally {
    Date.now = realNow;
  }
  page.onUnload();
});

test("one request per video at a time; the card says what it edits", async () => {
  const { h, looks } = await open(footage("v-once"), () => options());
  const { loadEdit } = h.service("../pages/agent/edit-mode");
  await Promise.all([loadEdit(plan(), footage("v-once")), loadEdit(plan(), footage("v-once"))]);
  assert.equal(looks.length, 1);
  const { splitReply } = h.service("../utils/agent-plan");
  const reply = '```plan\n{"kind":"video","title":"换人","prompt":"编辑@视频1，把女主换成@图片1","editVideo":"@视频1","editMode":true,"ratio":"16:9","duration":15,"shots":[]}\n```';
  const view = splitReply(reply).plan;
  assert.equal(view.meta, "视频 · 编辑视频1");
  assert.equal(view.asks.includes("改成横屏") || view.asks.some((a) => /秒/.test(a)), false);
});

test("turning removal off rechecks an editor that rejected only the longer prompt", async () => {
  const { page, quoted } = await open(footage("switch-length"), () => options({models:{editor:2}}),
    input => input.prompt.includes("不出现字幕") ? "编辑提示词过长" : "");
  page.setData({messages:[{id:"toggle",latest:true,plan:plan()}]});
  await page.toggleManual();
  await page.toggleSubtitles({detail:{value:true}});
  for(let i=0;i<60 && page.data.planPrice.pending;i++) await new Promise(r=>setTimeout(r,5));
  assert.equal(page.data.planModels.length,0);
  await page.toggleSubtitles({detail:{value:false}});
  assert.equal(page.data.planModel,"editor");
  assert.equal(quoted.at(-1).mode,"video_edit");
  assert.doesNotMatch(quoted.at(-1).prompt,/不出现字幕/);
  page.onUnload();
});
