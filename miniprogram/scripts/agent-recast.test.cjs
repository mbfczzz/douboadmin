const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// 复刻模式 on the Agent's plan card: a third way beside 参考模式 and 编辑模式,
// with the 原片复刻 models alone (编辑模式 no longer lists them). A plan the
// server made for it (recast: the way) opens on it, its model chosen, and is
// sent with that way. A server from before it shows the two ways as always.
const refs = { omni_ref: { image: { maxCount: 9, maxSizeMB: 30 }, video: { maxCount: 3, maxSizeMB: 50, maxSeconds: 30 } } };
const editor = (id, name, recastModes) => ({ id, name, kind: "video", modes: ["video_edit"], referenceTypes: ["image", "video"], durations: [5, 9, 10, 15], ratios: [],
  resolutions: ["720p"], referenceRules: refs, settings: { remakeVideoEditEnabled: true }, ...(recastModes ? { recastModes } : {}) });
const plain = { ...editor("plain", "plain"), modes: ["t2v", "omni_ref"], ratios: ["9:16"], settings: {} };
const ways = { lite: ["object_swap", "motion_transfer"], recast: ["object_swap", "motion_transfer"], creative: ["creative_recast"] };
const catalog = (on = true) => [plain, editor("happy", "HappyWan 编辑"), editor("lite", "原片复刻 Lite", on && ways.lite), editor("recast", "原片复刻", on && ways.recast),
  editor("creative", "原片复刻 创意改写", on && ways.creative)];
const footage = (id) => [
  { id: "girl", data: { type: "image/jpeg", size: 1000, url: "/girl.jpg" } },
  { id, data: { type: "video/mp4", size: 2000, url: "/" + id + ".mp4", duration: 9.02 } },
];
const plan = (more = {}) => ({ kind: "video", title: "换人", duration: 10, ratio: "9:16", resolution: "720p", prompt: "编辑@视频1，把女主换成@图片1，其余保持原片", shots: [], editVideo: "视频1", ...(more.recast ? { prefer: "recast" } : {}), ...more });
let n = 0;

// Each test its own video: edit options are kept a minute per video.
async function setup(planned, options = {}, models = catalog()) {
  const h = harness(), materials = footage("src" + ++n);
  await h.api.signIn();
  const quoted = [], submitted = [], told = [];
  const edit = { seconds: 10, models: { happy: 2, lite: 9, recast: 9, creative: 9 }, recastModes: ways, ...options };
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data) => o.success({ statusCode: 200, data });
    if (path === "/config") return ok({ models });
    if (path === "/agent/edit-options/" + materials[1].id) return ok(edit);
    if (path === "/jobs/quote") return quoted.push(o.data), ok({ units: 600, billingEnabled: true });
    return ok({ items: [], total: 0 });
  };
  h.wx.showModal = (o) => o.success?.({ confirm: true });
  h.api.submitInput = async (input, _c, _q, details) => (submitted.push(input), told.push(details.notes), { id: "j", input });
  const page = h.page("agent");
  page.load = async () => {};
  page.poll = () => {};
  await page.loadModels(); // reads /config: is 复刻模式 on offer
  page.setData({ session: { id: "s1", version: 1, data: { title: "换人", skill: "general", assets: [] }, assets: [] }, materials });
  page.setData({ messages: [{ id: "a", role: "assistant", prompt: "用复刻模式把女主换成图片1", plan: planned, latest: true }] });
  await page.priceLatest();
  return { h, page, quoted, submitted, told, materials };
}
const select = (page, mode) => page.selectMode({ currentTarget: { dataset: { mode, id: "a" } } });
const confirm = (page) => page.generatePlan({ currentTarget: { dataset: { id: "a" } } });
const listed = (page) => Array.from(page.data.planModels, (m) => m.id);
const pick = async (page, quoted, id) => {
  page.choosePlanModel({ detail: { id } });
  for (let i = 0; quoted.at(-1).model !== id && i < 50; i++) await new Promise((r) => setTimeout(r, 5));
  await new Promise((r) => setTimeout(r, 5));
};

test("the plan reads the way it was made for, only from a plan of 编辑模式", () => {
  const { splitReply } = harness().service("../utils/agent-plan");
  const reply = (more) => '好的。\n```plan\n{"kind":"video","title":"换人","prompt":"编辑@视频1，把女主换成@图片1","editVideo":"@视频1","shots":[]' + more + "}\n```";
  assert.equal(splitReply(reply(',"editMode":true,"recast":"motion_transfer"')).plan.recast, "motion_transfer");
  assert.equal(splitReply(reply(',"editMode":true,"recast":"motion_transfer","prefer":"edit"')).plan.prefer, "recast", "its card opens on it");
  assert.equal(splitReply(reply(',"editMode":true,"recast":"object_swap","prefer":"recast"')).plan.prefer, "recast", "recommended by the server, not asked for");
  assert.equal(splitReply(reply(',"editMode":true,"prefer":"recast"')).plan.prefer, undefined, "it takes the way too");
  assert.equal(splitReply(reply(',"editMode":true')).plan.recast, undefined);
  assert.equal(splitReply(reply(',"recast":"object_swap"')).plan.recast, undefined, "not a plan of 编辑模式");
  assert.equal(splitReply(reply(',"editMode":true,"recast":"<b>x</b>"')).plan.recast, undefined, "not a word of it");
  assert.equal(splitReply(reply(',"editMode":true,"recast":true')).plan.recast, undefined);
});

test("a plan made for 复刻模式 opens on it with its models alone, and is sent that way", async () => {
  const { page, quoted, submitted, told } = await setup(plan({ recast: "object_swap" }));
  assert.equal(page.data.recastOn, true);
  assert.equal(page.data.planModes.a, "recast", "no tap needed");
  assert.deepEqual(listed(page), ["lite", "recast", "creative"], "the 原片复刻 models, and no other editor");
  assert.equal(page.data.planModel, "lite", "the first that replaces a subject");
  assert.match(page.data.planModels[0].description, /^复刻模式：物体替换 \/ 动作迁移/);
  const sent = quoted.at(-1);
  assert.deepEqual({ mode: sent.mode, model: sent.model, recastMode: sent.recastMode, ratio: sent.ratio, assets: [...sent.assets] },
    { mode: "video_edit", model: "lite", recastMode: "object_swap", ratio: "", assets: [page.data.materials[1].id, "girl"] });
  assert.match(page.data.planPrice.spec, /^复刻模式 · 10 秒（跟随原片） · 720p · 原片画幅/);
  assert.match(page.data.planPrice.note, /复刻模型生成较慢，一般要等十几到四十分钟/);
  await confirm(page);
  assert.equal(submitted.at(-1).recastMode, "object_swap");
  assert.match(told.at(-1)[0], /生成较慢/, "the confirm dialog says how long too");
  assert.ok(told.at(-1).some((note) => /^复刻模式：照着原片/.test(note)) && !told.at(-1).some((note) => /^编辑模式/.test(note)));
  // Another 原片复刻 model: the same way, if it has it; one that has not leaves the way to the server.
  await pick(page, quoted, "recast");
  assert.equal(quoted.at(-1).recastMode, "object_swap");
  await pick(page, quoted, "creative");
  assert.equal(quoted.at(-1).recastMode, undefined);
  // 编辑模式 is the other editors' alone, and says nothing of 复刻.
  await select(page, "edit");
  assert.deepEqual(listed(page), ["happy"]);
  assert.equal(quoted.at(-1).model, "happy");
  assert.equal(quoted.at(-1).recastMode, undefined);
  assert.match(page.data.planPrice.spec, /^编辑模式 · /);
  assert.equal(page.data.planPrice.note, "");
  // …and back, where the way is sent again.
  await select(page, "recast");
  assert.equal(quoted.at(-1).model, "lite");
  assert.equal(quoted.at(-1).recastMode, "object_swap");
});

test("the way asked for chooses the model that has it", async () => {
  const creative = await setup(plan({ recast: "creative_recast" }));
  assert.equal(creative.page.data.planModel, "creative");
  assert.equal(creative.quoted.at(-1).recastMode, "creative_recast");
  const motion = await setup(plan({ recast: "motion_transfer" }));
  assert.equal(motion.page.data.planModel, "lite");
  assert.equal(motion.quoted.at(-1).recastMode, "motion_transfer");
});

test("with no 原片复刻 model for this video the card says so, and the other ways are a tap away", async () => {
  // Too long for those models, or taken off since the plan was made.
  const { page, quoted } = await setup(plan({ recast: "object_swap" }), { models: { happy: 2 } });
  assert.equal(page.data.planModes.a, "recast");
  assert.deepEqual(listed(page), []);
  assert.match(page.data.planPrice.note, /当前素材暂无可用的复刻模型/);
  assert.equal(quoted.length, 0, "nothing priced, nothing made another way");
  await select(page, "edit");
  assert.equal(page.data.planModel, "happy");
  assert.equal(quoted.at(-1).recastMode, undefined);
});

test("参考模式 chosen by the user stays chosen", async () => {
  const { page, quoted } = await setup(plan({ recast: "object_swap" }));
  await select(page, "ref");
  assert.equal(page.data.planModes.a, "ref");
  assert.equal(quoted.at(-1).mode, "omni_ref");
  assert.equal(quoted.at(-1).recastMode, undefined);
  await page.priceLatest(true);
  assert.equal(page.data.planModes.a, "ref", "priced again, it is not turned back");
});

test("a plan not made for it asks which way, 复刻模式 among them, and leaves the way to the server", async () => {
  const { page, quoted, submitted, told } = await setup(plan());
  assert.equal(page.data.planModes.a, "ask");
  await select(page, "edit");
  assert.deepEqual(listed(page), ["happy"], "编辑模式 lists no 原片复刻 model");
  await select(page, "recast");
  assert.deepEqual(listed(page), ["lite", "recast", "creative"]);
  assert.equal(page.data.planModel, "lite");
  assert.equal(quoted.at(-1).recastMode, undefined, "the server reads the way from the words");
  assert.match(page.data.planPrice.note, /生成较慢/);
  await confirm(page);
  assert.equal(submitted.at(-1).model, "lite");
  assert.equal(submitted.at(-1).mode, "video_edit");
  assert.match(told.at(-1)[0], /生成较慢/);
});

test("复刻模式 needs a picture: a plan that brings none is told so", async () => {
  const { page, quoted } = await setup(plan({ recast: "object_swap", prompt: "编辑@视频1，把杯子换成红色" }));
  assert.equal(page.data.planModes.a, "recast");
  assert.deepEqual(listed(page), []);
  assert.match(page.data.planPrice.note, /复刻模式要带一张参考图/);
  assert.equal(quoted.length, 0);
});

test("a server from before 复刻模式: two ways as always, those models among the editors", async () => {
  const { page } = await setup(plan(), { recastModes: undefined }, catalog(false));
  assert.equal(page.data.recastOn, false, "no third way is shown");
  assert.equal(page.data.planModes.a, "ask");
  await select(page, "edit");
  assert.deepEqual(listed(page), ["happy", "lite", "recast", "creative"]);
  assert.equal(page.data.planPrice.note, "");
});

test("去编辑页精调 from 复刻模式 opens 创作 in 复刻模式, with the plan's way", async () => {
  const { h, page } = await setup(plan({ recast: "motion_transfer" }));
  page.use({ currentTarget: { dataset: { id: "a" } } });
  const draft = h.storage.get("edit-draft");
  assert.deepEqual({ mode: draft.mode, recast: draft.recast }, { mode: "video_edit", recast: "motion_transfer" });
  await select(page, "edit");
  page.use({ currentTarget: { dataset: { id: "a" } } });
  assert.equal(h.storage.get("edit-draft").recast, undefined);
});
