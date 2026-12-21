const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const select = (page, mode, id = page.data.messages.find(m => m.latest).id) =>
  page.selectMode({ currentTarget: { dataset: { mode, id } } });

// 编辑模式 when things go wrong: the server cannot say, refuses an edit,
// a model takes fewer pictures, the plan wants another resolution, or
// what can edit changes between the card's price and 确认生成.
const refs = (images) => ({ omni_ref: { image: { maxCount: images, maxSizeMB: 30 }, video: { maxCount: 3, maxSizeMB: 50, maxSeconds: 15 } } });
const video = (id, more = {}) => ({ id, name: id, kind: "video", modes: ["t2v", "omni_ref"], referenceTypes: ["image", "video"], durations: [5, 9, 10, 15], ratios: ["9:16"], resolutions: ["480p", "720p", "1080p"], referenceRules: refs(9), ...more });
const settings = { remakeReferenceEnabled: true, remakeVideoEditEnabled: true };
const models = [video("plain"), video("editor", { settings }), video("one", { settings, referenceRules: refs(1) })];
const footage = (id, pictures = 1) => [
  ...Array.from({ length: pictures }, (_, i) => ({ id: "p" + i, data: { type: "image/jpeg", size: 1000, url: "/p" + i + ".jpg" } })),
  { id, data: { type: "video/mp4", size: 2000, url: "/" + id + ".mp4", duration: 9.02 } },
];
const plan = (more = {}) => ({ kind: "video", title: "换人", duration: 10, ratio: "9:16", resolution: "720p", prompt: "编辑@视频1，把女主的脸换成@图片1", shots: [], editVideo: "视频1", faceSwap: true, ...more });
const options = (more = {}) => ({ seconds: 10, models: { editor: 2, one: 2 }, resolutions: { editor: ["480p", "720p"], one: ["720p"] }, ...more });

// look(n): the n-th edit-options answer (an object, 404 or 500).
async function open(materials, look, refuse = () => "", catalog = models) {
  const h = harness();
  await h.api.signIn();
  const quoted = [], asked = [], looks = [];
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data) => o.success({ statusCode: 200, data });
    if (path === "/config") return ok({ models: catalog });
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
  await select(page, "edit");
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

test("a rejected edit waits for an explicit switch before reference generation", async () => {
  const { page, quoted } = await open(footage("v-refuse"), () => options(), (q) => (q.mode === "video_edit" ? "视频编辑提示词最多 20 字，请精简后再试" : ""));
  page.setData({ messages: [{ id: "a", role: "assistant", plan: plan(), latest: true }] });
  await page.priceLatest();
  await select(page, "edit");
  await settle(page, quoted, 2);
  assert.equal(page.data.planModes["a"], "edit");
  assert.ok(quoted.every(q=>q.mode==="video_edit"));
  await select(page, "ref");
  await settle(page, quoted, 3);
  assert.deepEqual(quoted.map((q) => q.mode), ["video_edit", "video_edit", "omni_ref"], "each editing model tried once, then the references");
  assert.match(page.data.planPrice.note, /参考模式.*人脸替换可能不成功/);
  page.onUnload();
});

test("a model's own picture limit and the nearest resolution", async () => {
  const { page, quoted } = await open(footage("v-limits", 2), () => options());
  page.setData({ messages: [{ id: "a", role: "assistant", plan: plan({ resolution: "1080p", prompt: "编辑@视频1，女主换成@图片1，衣服用@图片2" }), latest: true }] });
  await page.priceLatest();
  await select(page, "edit");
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
  await select(page, "edit");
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
    assert.deepEqual(asked, ["暂时不能生成"]);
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

test("each triggered card requires a choice before quoting, editing or generating", async () => {
  const { h, page, quoted, looks } = await open(footage("v-choice"), () => options());
  const card = id => ({ id, role: "assistant", plan: plan(), latest: true });
  const tap = id => ({ currentTarget: { dataset: { id } } });
  const sent = [];
  h.api.submitInput = async input => (sent.push(input), { id: "j", input });
  page.setData({ messages: [card("a")] });
  await page.priceLatest();
  assert.equal(page.data.planModes.a, "ask");
  assert.equal(page.data.planModels.length, 0);
  page.use(tap("a"));
  await page.generatePlan(tap("a"));
  assert.equal(sent.length, 0);
  assert.equal(h.storage.get("edit-draft"), undefined);
  assert.equal(quoted.length, 0);
  await select(page, "ref");
  page.choosePlanModel({ detail: { id: "editor" } });
  assert.equal(quoted.length, 1);
  await page.generatePlan(tap("a"));
  assert.deepEqual(Array.from(page.data.planModels, m => m.id), ["plain"]);
  assert.equal(sent[0].model, "plain");
  assert.equal(sent[0].mode, "omni_ref");
  assert.equal(looks.length, 0);
  page.setData({ messages: [card("b"), { ...card("old"), latest: false }] });
  await page.priceLatest();
  assert.equal(page.data.planModes.b, "ask");
  page.togglePlan(tap("old"));
  await page.generatePlan(tap("old"));
  assert.equal(sent.length, 1);
  await select(page, "edit", "old");
  await page.generatePlan(tap("old"));
  assert.equal(sent[1].mode, "video_edit");
  assert.equal(page.data.planModes.b, "ask");
  page.onUnload();
});

test("mode-specific card, preview, draft, quote and submission agree", async () => {
  const { h, page, quoted } = await open(footage("v-mode-text"), () => options());
  const event = { currentTarget: { dataset: { id: "a" } } };
  const header = "【画面文字限制】无字幕。\n";
  const prompt = header + "编辑@视频1，女主换成@图片1。台词“编辑@视频1”。";
  const editPrompt = header + "编辑@视频1。全片替换为@图片1。";
  const proposal = plan({ prompt, editPrompt });
  page.setData({ messages: [{ id: "a", latest: true, plan: proposal }] });
  const sent = [];
  h.api.submitInput = async input => (sent.push(input), { id: "j", input });
  await page.priceLatest();
  for (const mode of ["ref", "edit", "ref"]) {
    await select(page, mode);
    const expected = mode === "ref" ? prompt.replace("编辑", "参考") : editPrompt;
    assert.equal(page.data.modeText.a, expected);
    page.inspectPlan(event);
    page.use(event);
    await page.generatePlan(event);
    assert.equal(page.data.review.prompt, expected);
    assert.equal(h.storage.get("edit-draft").prompt, expected);
    assert.equal(quoted.at(-1).prompt, expected);
    assert.equal(sent.at(-1).prompt, expected);
    assert.equal(proposal.prompt, prompt);
  }
  page.onUnload();
});

test("a short edit summary restores missing scenes only in reference mode", async () => {
  const { page, quoted } = await open(footage("v-mode-shots", 2), () => options());
  const scene = "两人走进咖啡馆，转身走出门外，镜头跟随她们直到街角。";
  const proposal = plan({ prompt:"编辑@视频1，女主换成@图片1。", shots:[{ scene, time:"0–10秒", asset:"图片2" }] });
  page.setData({ messages: [{ id: "a", latest: true, plan: proposal }] });
  await page.priceLatest();
  await select(page, "ref");
  assert.ok(quoted.at(-1).prompt.includes(scene));
  assert.ok(!quoted.at(-1).assets.includes("p1"), "an unrelated shot thumbnail stays out");
  await select(page, "edit");
  assert.equal(quoted.at(-1).prompt, proposal.prompt);
  page.onUnload();
});

test("dual models stay edit-only in the Agent and reference fine-tuning even with stale selections", async () => {
  const { h, page, quoted } = await open(footage("v-filter"), () => options());
  const tap = { currentTarget: { dataset: { id: "a" } } };
  page.setData({ messages: [{ id: "a", latest: true, plan: plan() }] });
  await select(page, "edit");
  const editors = page.data.planModels.map(m => m.id);
  assert.deepEqual(Array.from(editors), ["editor", "one"]);
  await select(page, "ref");
  assert.ok(page.data.planModels.every(m => !editors.includes(m.id)));
  page.choosePlanModel({ detail: { id: "editor" } });
  assert.equal(page.data.planModel, "plain");
  assert.equal(quoted.at(-1).model, "plain");
  page.use(tap);
  const create = h.page("create");
  create.restoreAssets = () => {};
  create.onShow();
  await create.loadModels();
  assert.deepEqual(Array.from(create.data.availableModels, m => m.id), ["plain"]);
  page.onUnload();
});

test("a reference selection never falls through to an editor when there are no reference models", async () => {
  const { h, page, quoted } = await open(footage("v-empty"), () => options());
  h.service("../utils/config-cache").loadConfig = async () => ({ models: models.slice(1) });
  page.setData({ messages: [{ id: "a", latest: true, plan: plan() }] });
  await select(page, "ref");
  assert.equal(page.data.planModels.length, 0);
  assert.equal(page.data.planModel, "");
  assert.equal(quoted.length, 0);
  await select(page, "edit");
  assert.equal(quoted.at(-1).mode, "video_edit");
  page.onUnload();
});

test("an explicit reference request keeps its model group in fine tuning", async () => {
  const { h, page } = await open(footage("explicit-ref"), () => options());
  page.setData({ messages: [{ id: "r", latest: true, prompt: "只做参考复刻",
    plan: plan({ editVideo: undefined, prompt: "参考@视频1，人物用@图片1" }) }] });
  await page.priceLatest();
  assert.deepEqual(Array.from(page.data.planModels,m => m.id), ["plain"]);
  page.use({ currentTarget: { dataset: { id: "r" } } });
  const create = h.page("create");
  create.restoreAssets = () => {};
  create.onShow();
  await create.loadModels();
  assert.deepEqual(Array.from(create.data.availableModels,m => m.id), ["plain"]);
  page.onUnload();
});

test("a reference model moved into editing after the quote cannot be submitted", async () => {
  const { h, page } = await open(footage("ref-moved"), () => options());
  page.setData({ messages: [{ id: "a", latest: true, plan: plan() }] });
  await select(page, "ref");
  const sent = [];
  h.api.submitInput = async input => (sent.push(input), {id:"j",input});
  const config = h.service("../utils/config-cache");
  const read = config.loadConfig;
  config.loadConfig = force => force ? Promise.resolve({ models: models.map(m => ({ ...m, settings })) }) : read();
  await page.generatePlan({ currentTarget: { dataset: { id: "a" } } });
  assert.equal(sent.length,0);
  assert.equal(page.data.planModels.length,0);
  assert.equal(page.data.planModes.a,"ref");
  page.onUnload();
});

test("Agent quotes the compatible recommendation for each mode and keeps a manual pick", async () => {
  const catalog = [...models, { ...video("ref2"), settings: { remakePreferred: true } },
    { ...video("edit2"), settings: { remakePreferred: true, remakeVideoEditEnabled: true } }];
  const { h, page, quoted } = await open(footage("v-pref"), () => options({ models: { editor: 2, edit2: 2 } }), undefined, catalog);
  h.storage.set("model-pick:agent-video", "plain");
  page.setData({ messages: [{ id: "a", role: "assistant", plan: plan(), latest: true }] });
  await page.priceLatest();
  await select(page, "edit");
  assert.equal(page.data.planModel, "edit2");
  assert.equal(quoted.at(-1).model, "edit2");
  await select(page, "ref");
  assert.equal(page.data.planModel, "ref2");
  assert.equal(quoted.at(-1).model, "ref2");
  await page.choosePlanModel({ detail: { id: "plain" } });
  await page.priceLatest(true);
  assert.equal(page.data.planModel, "plain");
  assert.equal(quoted.at(-1).model, "plain");
});
