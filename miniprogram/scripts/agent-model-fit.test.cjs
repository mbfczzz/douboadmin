const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// 确认生成 picks the model fitting the plan: its length first (a 30-second
// plan goes to a 30-second model, a shorter one to a 15-second model), then
// its resolution and ratio; a reference video longer than a model takes
// rules that model out. The card's own pick stays with its plan only.
const ids = (list) => list.map((m) => m.id);
const refs = (seconds) => ({ omni_ref: { image: { maxCount: 9, maxSizeMB: 30 }, video: { maxCount: 3, maxSizeMB: 50, maxSeconds: seconds } } });
const lengths = (to) => Array.from({ length: to - 3 }, (_, i) => i + 4);
const video = (id, longest, more = {}) => ({ id, name: id, kind: "video", modes: ["t2v", "omni_ref"], referenceTypes: ["image", "video"], durations: lengths(longest), ratios: ["9:16", "16:9"], resolutions: ["480p", "720p", "1080p"], referenceRules: refs(longest), ...more });
// The admin's order puts the 30-second model first.
const models = [video("sd25", 30), video("sd20", 15), video("sd20fast", 15, { resolutions: ["480p", "720p"] })];
const plan = (duration, more = {}) => ({ kind: "video", title: "口播", duration, ratio: "9:16", resolution: "720p", prompt: "口播取自@视频1，画面参考@图片1", shots: [], ...more });
const materials = (seconds) => [
  { id: "p1", data: { type: "image/jpeg", size: 1000, url: "/p1.jpg" } },
  { id: "v1", data: { type: "video/mp4", size: 1000, url: "/v1.mp4", duration: seconds } },
];

test("the plan's length picks the model: 30 seconds a 30-second one, shorter a 15-second one", () => {
  const { planModels } = harness().service("../pages/agent/plan");
  assert.deepEqual(ids(planModels(plan(30), models, materials(8))), ["sd25", "sd20", "sd20fast"]);
  assert.deepEqual(ids(planModels(plan(10), models, materials(8))), ["sd20", "sd20fast", "sd25"]);
  // 1080p: only the full models make it; the 15-second one still first.
  assert.deepEqual(ids(planModels(plan(10, { resolution: "1080p" }), models, materials(8))), ["sd20", "sd25", "sd20fast"]);
  // A 20-second reference video: only the model taking 30 seconds of it.
  assert.deepEqual(ids(planModels(plan(10), models, materials(20))), ["sd25"]);
  // 33.8 seconds: none, said as the model taking the longest says it.
  const { planInput } = harness().service("../pages/agent/plan");
  assert.throws(() => planInput(plan(30), models, materials(33.8), "s1"), /视频1 时长 33\.8 秒，sd25 最长只能参考 30 秒，请剪短后重新上传/);
  // Named as the project names it: only 视频2 is sent, and it is 视频2 that is too long.
  const two = [{ id: "v0", data: { type: "video/mp4", size: 1, duration: 5 } }, ...materials(33.8)];
  assert.throws(() => planInput(plan(10, { prompt: "参考@视频2" }), models, two, "s1"), /：视频2 时长 33\.8 秒/);
  // A model under 15 seconds is the 15-second tier: the admin's order decides among them.
  const cheap = video("cheap10", 10);
  assert.deepEqual(ids(planModels(plan(10), [...models, cheap], materials(8))).slice(0, 2), ["sd20", "sd20fast"]);
  // No resolution in the plan: the Agent's 720p, not the model's lowest (480p).
  assert.equal(planInput(plan(10, { resolution: undefined }), models, materials(8), "s1").resolution, "720p");
});

test("each model's own limits: resolutions in its mode, the nearest length; not the prompt's length", () => {
  const { planModels } = harness().service("../pages/agent/plan");
  // A prompt longer than a model takes is the model's to refuse, not a reason to pass it over.
  const long = plan(10, { prompt: "口播取自@视频1，画面参考@图片1。" + "镜头".repeat(1500) });
  const short = video("short", 15, { settings: { maxPromptChars: 2000 } });
  assert.deepEqual(ids(planModels(long, [short, video("sd25", 30)], materials(8))), ["short", "sd25"]);
  // Resolutions per mode, as the config would send them (today the server
  // sends none for video models, and submit checks none: the two agree). If
  // it ever does, a model making 1080p only from text does not count with materials.
  const textOnly1080 = video("t1080", 15, { resolutionByMode: { omni_ref: ["480p", "720p"] } });
  assert.deepEqual(ids(planModels(plan(10, { resolution: "1080p" }), [textOnly1080, video("sd25", 30)], materials(8))), ["sd25", "t1080"]);
  // No model makes 18 s: the one making 20 s (2 off) before the one making 15 s (3 off).
  const twenty = { ...video("twenty", 15), durations: [5, 10, 20] };
  assert.deepEqual(ids(planModels(plan(18), [video("sd20", 15), twenty], materials(8))), ["twenty", "sd20"]);
});

test("the create page refuses a reference video longer than its model takes, as the server would", () => {
  const { referenceError } = harness().service("../services/creation/references");
  assert.equal(referenceError(models[1], materials(15)), "");
  assert.equal(referenceError(models[1], materials(15.04)), "参考视频1 时长 15.1 秒，sd20 最长只能参考 15 秒，请剪短后再提交");
  assert.equal(referenceError(models[1], [{ id: "old", data: { type: "video/mp4", size: 1 } }]), "", "a length not known is left to the server");
  // …and one shorter than the server's minSeconds (官方 2 s), before it is priced.
  const withMin = { ...models[1], referenceRules: { omni_ref: { video: { ...models[1].referenceRules.omni_ref.video, minSeconds: 2 } } } };
  assert.equal(referenceError(withMin, materials(1.2)), "参考视频1 只有 1.2 秒，至少需要 2 秒，请换一段更长的视频");
  assert.equal(referenceError(withMin, materials(1.98)), "", "2 s as measured");
  const { lengthProblem } = harness().service("../services/reference-clip");
  assert.match(lengthProblem(1.5, models[1], models), /原视频只有 1\.5 秒，参考视频至少需要 2 秒/);
});

test("确认生成 uses the best fit; the last pick only when it fits as well, the card's pick only for its plan", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const quoted = [];
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data) => o.success({ statusCode: 200, data });
    if (path === "/config") return ok({ models });
    if (path === "/jobs/quote") return quoted.push(o.data.model), ok({ units: 100, billingEnabled: true });
    return ok({ items: [], total: 0 });
  };
  page.setData({ session: { id: "s1", version: 1, data: { title: "口播", skill: "general", assets: [] }, assets: [] }, materials: materials(8) });
  h.wx.setStorageSync("model-pick:agent-video", "sd25"); // picked for an earlier 30-second plan
  page.setData({ messages: [{ id: "a", role: "assistant", prompt: "使用参考模式", plan: plan(10), latest: true }] });
  await page.priceLatest();
  assert.equal(page.data.planModel, "sd20", "a 10-second plan is not sent to the 30-second model last picked");
  h.wx.setStorageSync("model-pick:agent-video", "sd20fast"); // as good for 10 s at 720p
  page.setData({ messages: [{ id: "b", role: "assistant", prompt: "使用参考模式", plan: plan(10), latest: true }] });
  await page.priceLatest();
  assert.equal(page.data.planModel, "sd20fast", "among equals, the one last picked");
  page.choosePlanModel({ detail: { id: "sd25" } }); // picked on this plan's card
  await page.priceLatest();
  assert.equal(page.data.planModel, "sd25");
  page.setData({ messages: [{ id: "c", role: "assistant", prompt: "使用参考模式", plan: plan(30), latest: true }] });
  await page.priceLatest();
  assert.equal(page.data.planModel, "sd25", "a 30-second plan: the 30-second model");
  page.setData({ messages: [{ id: "d", role: "assistant", prompt: "使用参考模式", plan: plan(12), latest: true }] });
  await page.priceLatest();
  assert.equal(page.data.planModel, "sd20", "the card's pick stayed with its own plan");
  assert.deepEqual(quoted, ["sd20", "sd20fast", "sd25", "sd25", "sd20"]);
  // No model takes a 33.8-second video: the card says why, nothing is quoted.
  page.setData({ materials: materials(33.8), messages: [{ id: "e", role: "assistant", prompt: "使用参考模式", plan: plan(30), latest: true }] });
  await page.priceLatest();
  assert.match(page.data.planPrice.note, /^暂无能生成这版方案的模型：视频1 时长 33\.8 秒，sd25 最长只能参考 30 秒/);
  assert.equal(page.data.planPrice.spec, "");
  assert.equal(quoted.length, 5);
  page.onUnload();
});

test("确认生成 says what it makes: model, length, resolution, ratio, references and the reference video limit", () => {
  const { planInput, planDetails } = harness().service("../pages/agent/plan");
  const at = (seconds, id) => {
    const assets = materials(seconds);
    return planDetails(plan(10), planInput(plan(10), models, assets, "s1", id), models, assets);
  };
  const d = at(12.5, "sd20");
  assert.deepEqual(Array.from(d.rows, (r) => ({ label: r.label, value: r.value })), [
    { label: "模型", value: "sd20" }, { label: "时长", value: "10 秒" }, { label: "分辨率", value: "720p" }, { label: "比例", value: "9:16" },
    { label: "参考图片", value: "图片1" }, { label: "参考视频", value: "视频1（12.5 秒）" },
  ]);
  assert.deepEqual([...d.notes], ["sd20 参考视频最长 15 秒"]);
  // Shown small beside their names: a picture as itself, a video by its cover, marked and timed.
  const video = d.rows.find((r) => r.label === "参考视频").media[0];
  assert.deepEqual({ ...video }, { name: "视频1", url: "https://mbygkj.com/v1.mp4", thumb: "", video: true, note: "12.5 秒" });
  assert.equal(d.rows.find((r) => r.label === "参考图片").media[0].thumb, "https://mbygkj.com/p1.jpg");
  assert.equal(d.spec, "10 秒 · 720p · 9:16 · 参考 图片1、视频1（12.5 秒） · 参考视频上限 15 秒");
  assert.deepEqual([...at(undefined, "sd20").notes], ["sd20 参考视频最长 15 秒，视频1 的时长未读到，超过会被拒绝"]);
  // A 3:4 plan on a model making only 9:16 and 16:9: the change is said.
  const wide = planDetails(plan(10, { ratio: "3:4" }), planInput(plan(10, { ratio: "3:4" }), models, materials(5), "s1", "sd20"), models, materials(5));
  assert.match(wide.notes[0], /^所选模型不支持 3:4 画幅，将改用 9:16 画幅，可取消后在方案卡片上换模型$/);
});

test("free generations still confirm what will be made", async () => {
  const h = harness();
  await h.api.signIn();
  const asked = [];
  h.wx.showModal = async (o) => (asked.push(o), { confirm: false });
  h.wx.request = (o) => o.success({ statusCode: 200, data: { units: 0, billingEnabled: false } });
  const { confirmBudget } = h.service("../services/business");
  await assert.rejects(confirmBudget({ kind: "video" }, false, { rows: [{ label: "模型", value: "sd20" }], notes: ["sd20 参考视频最长 15 秒"] }));
  assert.equal(asked.length, 1);
  assert.equal(asked[0].title, "确认生成视频");
  assert.equal(asked[0].content, "本次不扣积分\n模型 sd20\nsd20 参考视频最长 15 秒");
  // Every picture or video is confirmed, free ones without details too (from
  // the input, the model named from the config last read).
  h.service("model-names").rememberModels([{ id: "sd20", name: "Seedance 2.0", kind: "video" }]);
  await assert.rejects(confirmBudget({ kind: "video", model: "sd20", duration: 5, ratio: "9:16" }));
  assert.equal(asked.length, 2);
  assert.equal(asked[1].content, "本次不扣积分\n模型 Seedance 2.0\n时长 5 秒\n比例 9:16");
});

test("each model as it is: hidden resolutions, 方舟's total reference length, no listed lengths", () => {
  const { planModels, planChoice, planInput, planDetails } = harness().service("../pages/agent/plan");
  // A model hiding resolution sends its default (480p): a 1080p plan goes elsewhere.
  const hidden = video("hidden", 15, { settings: { hideResolution: true } });
  assert.deepEqual(ids(planModels(plan(10, { resolution: "1080p" }), [hidden, video("sd20", 15)], materials(8))), ["sd20", "hidden"]);
  // 方舟 Seedance counts reference videos together: two 8-second ones exceed 2.0's 15.
  const ark = (id, longest) => video(id, longest, { key: "arkvideo:" + id });
  const pair = [{ id: "v1", data: { type: "video/mp4", size: 1, duration: 8 } }, { id: "v2", data: { type: "video/mp4", size: 1, duration: 8 } }];
  const both = plan(10, { prompt: "参考@视频1和@视频2" });
  assert.deepEqual(ids(planModels(both, [ark("sd20", 15), ark("sd25", 30), video("relay20", 15)], pair)), ["relay20", "sd25"]);
  const d = planDetails(both, planInput(both, [ark("sd25", 30)], pair, "s1"), [ark("sd25", 30)], pair);
  assert.deepEqual([...d.notes], ["sd25 参考视频合计最长 30 秒"]);
  // A model listing no lengths comes after any that lists them, and says so.
  const free = { ...video("free", 15), durations: [] };
  assert.deepEqual(ids(planModels(plan(60), [free, video("sd25", 30)], materials(8))), ["sd25", "free"]);
  const only = planChoice(plan(10), [free], materials(8)).model;
  assert.match(planDetails(plan(10), planInput(plan(10), [free], materials(8), "s1", only.id), [free], materials(8)).spec, /^时长由模型决定 · /);
});

// The agent page on the models above; quotes answer at once unless held.
async function agentPage() {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const t = { sent: [], held: null, hold: false };
  h.wx.showModal = async () => ({ confirm: true });
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data, statusCode = 200) => o.success({ statusCode, data });
    if (path === "/config") return ok({ models });
    if (path === "/jobs/quote") {
      const answer = () => ok({ units: o.data.model === "sd25" ? 900 : 100, billingEnabled: true, sufficient: true, availableUnits: 5000 });
      return t.hold ? (t.held = [...(t.held || []), answer]) : answer();
    }
    if (path === "/jobs" && o.method === "POST") return t.sent.push(o.data.model), ok({ id: "g" + t.sent.length, status: "queued", input: o.data }, 202);
    return ok({ items: [], total: 0 });
  };
  page.setData({ session: { id: "s1", version: 1, data: { title: "口播", skill: "general", assets: [] }, assets: [] }, materials: materials(8) });
  return { h, page, t };
}

test("a model picked on a plan's card stays with that plan, even after a newer plan", async () => {
  const { page, t } = await agentPage();
  page.setData({ messages: [{ id: "b", role: "assistant", prompt: "使用参考模式", plan: plan(10), latest: true }] });
  await page.priceLatest();
  page.choosePlanModel({ detail: { id: "sd20fast" } });
  await page.priceLatest();
  page.setData({ messages: [{ id: "b", role: "assistant", prompt: "使用参考模式", plan: plan(10), latest: false }, { id: "c", role: "assistant", prompt: "使用参考模式", plan: plan(30), latest: true }], expanded: { b: true } });
  await page.priceLatest();
  assert.equal(page.data.planModel, "sd25", "the 30-second plan: the 30-second model");
  await page.generatePlan({ currentTarget: { dataset: { index: 0 } } });
  assert.deepEqual(t.sent, ["sd20fast"], "the earlier plan generated on the model picked for it");
  page.onUnload();
});

test("a quote answering late never overwrites the newer one on the card", async () => {
  const { page, t } = await agentPage();
  t.hold = true;
  page.setData({ messages: [{ id: "b", role: "assistant", prompt: "使用参考模式", plan: plan(10), latest: true }] });
  const older = page.priceLatest(); // sd20
  await new Promise((r) => setTimeout(r, 0));
  page.choosePlanModel({ detail: { id: "sd25" } });
  const newer = page.priceLatest();
  await new Promise((r) => setTimeout(r, 0));
  const [sd20, sd25] = t.held;
  sd25(); // the newer answers first
  await newer;
  sd20(); // then the older, late
  await older;
  assert.equal(page.data.planModel, "sd25");
  assert.equal(page.data.planPrice.text, "9 积分");
  assert.match(page.data.planPrice.spec, /^10 秒 · 720p · 9:16/);
  page.onUnload();
});

test("a long confirm dialog scrolls between its title and its buttons", () => {
  const fs = require("node:fs");
  const wxml = fs.readFileSync("components/ui-dialog/index.wxml", "utf8");
  assert.match(wxml, /<scroll-view scroll-y class="dialog-body" bindscroll="scrolled">[^]*class="dialog-rows"[^]*<\/scroll-view>\s*<\/view>\s*<text wx:if="\{\{footer\}\}" class="dialog-footer">[^]*<view class="dialog-actions">/, "the footer and buttons stay outside the scroll");
  const css = fs.readFileSync("components/ui-dialog/index.wxss", "utf8");
  assert.match(css, /\.dialog \{[^}]*max-height: 92vh;/);
  assert.match(css, /\.dialog-body \{[^}]*max-height: calc\(92vh - 282px\);/);
});

test("a plan that cannot be made says why, whole, in a dialog on 确认生成", async () => {
  const { h, page, t } = await agentPage();
  const asked = [];
  h.wx.showModal = async (o) => (asked.push(o), { confirm: true });
  page.setData({ materials: materials(33.8), messages: [{ id: "x", role: "assistant", prompt: "使用参考模式", plan: plan(30), latest: true }] });
  await page.priceLatest();
  assert.match(page.data.planPrice.note, /视频1 时长 33\.8 秒/);
  await page.generatePlan({ currentTarget: { dataset: { index: 0 } } });
  assert.equal(asked.length, 1);
  assert.equal(asked[0].title, "暂时不能生成");
  assert.equal(asked[0].showCancel, false);
  assert.match(asked[0].content, /视频1 时长 33\.8 秒，sd25 最长只能参考 30 秒，请剪短后重新上传/);
  assert.equal(t.sent.length, 0);
  assert.equal(page.data.generating, false);
  page.onUnload();
});

test("many references are summed up on the card and listed whole in the dialog", () => {
  const { planInput, planDetails } = harness().service("../pages/agent/plan");
  const many = [...Array.from({ length: 6 }, (_, i) => ({ id: "p" + i, data: { type: "image/jpeg", size: 1 } })), ...materials(8).slice(1)];
  const p = plan(10, { prompt: Array.from({ length: 6 }, (_, i) => "@图片" + (i + 1)).join("、") + "，@视频1" });
  const d = planDetails(p, planInput(p, models, many, "s1"), models, many);
  assert.match(d.spec, / · 参考 图片1、图片2、图片3 等 6 张、视频1（8 秒） · /);
  assert.equal(d.rows.find((r) => r.label === "参考图片").value, "图片1、图片2、图片3、图片4\n图片5、图片6", "the dialog lists them all, four to a line");
});
