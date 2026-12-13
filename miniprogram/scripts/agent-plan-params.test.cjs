const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// 确认生成 follows the plan's resolution, length and ratio; what the chosen
// model lacks becomes its nearest and is said on the card first.
const plain = (v) => JSON.parse(JSON.stringify(v));
const PLAN = { kind: "video", title: "春日咖啡", duration: 12, ratio: "9:16", prompt: "开场@图片2推门进店，特写拉花", shots: [{ time: "0-3秒", scene: "推门", asset: "图片2", line: "周末好去处" }] };
const materials = [
  { id: "p1", isImage: true, data: { type: "image/png", url: "/m/1.png" } },
  { id: "v1", isImage: false, data: { type: "video/mp4", url: "/m/v.mp4" } },
  { id: "p2", isImage: true, data: { type: "image/jpeg", url: "/m/2.jpg" } },
];
const models = [
  { id: "t2v", name: "只文生", kind: "video", modes: ["t2v"], referenceTypes: [], durations: [5, 10], ratios: ["9:16"], resolutions: ["720p"] },
  { id: "omni", name: "全能参考", kind: "video", modes: ["t2v", "omni_ref"], referenceTypes: ["image", "video"], durations: [5, 10, 15], ratios: ["9:16", "16:9"], resolutions: ["720p"] },
];

test("the newest plan shows its points on 确认生成, quoted once per plan and materials", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  let quotes = 0;
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data) => o.success({ statusCode: 200, data });
    if (path === "/config") return ok({ models });
    if (path === "/jobs/quote") return quotes++, ok({ units: 3500, billingEnabled: true });
    return ok({ items: [], total: 0 });
  };
  page.setData({ session: { id: "s1", version: 1, data: { title: "店", skill: "store", assets: [] }, assets: [] }, materials });
  page.setData({ messages: [{ id: "old", role: "assistant", plan: PLAN, latest: false }, { id: "new", role: "assistant", plan: PLAN, latest: true }] });
  await page.priceLatest();
  await page.priceLatest();
  // 12 s is not one of the model's lengths (5/10/15): said before the tap.
  assert.deepEqual(plain(page.data.planPrice), { id: "new", text: "35 积分", count: 1, note: "所选模型不支持 12 秒，将改用 10 秒", spec: "10 秒 · 720p · 9:16 · 参考 图片2" });
  assert.equal(quotes, 1, "the same plan and materials are not quoted twice");
  page.setData({ materials: materials.filter((m) => m.id !== "v1") }); // 图片2 is still there
  await page.priceLatest();
  assert.equal(quotes, 2, "changing the materials quotes again (it can change the model)");
  // 按量 (火山方舟 Seedance / Seedream): the card says it is the most.
  h.wx.request = (o) => o.success({ statusCode: 200, data: o.url.endsWith("/config") ? { models } : { units: 570, billingEnabled: true, perToken: true } });
  page.setData({ messages: [{ id: "ark", role: "assistant", plan: PLAN, latest: true }] });
  await page.priceLatest();
  assert.equal(page.data.planPrice.text, "最多 5.70 积分");
  page.setData({ messages: [{ id: "x", role: "assistant", plan: PLAN, latest: true }] });
  h.wx.request = (o) => (o.url.endsWith("/config") ? o.success({ statusCode: 200, data: { models: [] } }) : o.fail({ errMsg: "x" }));
  await page.priceLatest();
  assert.deepEqual(plain(page.data.planPrice), { id: "x", text: "", failed: true, count: 1, note: "所选模型不支持 12 秒，将改用 10 秒", spec: "10 秒 · 720p · 9:16 · 参考 图片2" }, "no price: what it makes stays");
  page.onUnload();
});

test("what the chosen model makes differently from the plan is said before 确认生成", () => {
  const h = harness();
  const { planInput, planChanges } = h.service("../pages/agent/plan");
  const at = (plan, id) => planChanges(plan, planInput(plan, models, materials, "s1", id));
  assert.equal(at({ ...PLAN, duration: 15 }, "omni"), "");
  // A 3:4 plan on a 9:16/16:9 model stays portrait, not the first ratio listed.
  const wide = [{ ...models[1], ratios: ["16:9", "9:16"] }];
  const input = planInput({ ...PLAN, duration: 15, ratio: "3:4" }, wide, materials, "s1", "omni");
  assert.equal(input.ratio, "9:16");
  assert.equal(planChanges({ ...PLAN, ratio: "3:4" }, input), "所选模型不支持 12 秒、3:4 画幅，将改用 15 秒、9:16 画幅");
  // Resolutions by height: 1080p sits nearer 2K than 480p; 2K is kept as the model writes it.
  const sharp = [{ ...models[1], resolutions: ["480p", "2k"] }];
  const r = (resolution) => planInput({ ...PLAN, duration: 15, resolution }, sharp, materials, "s1", "omni").resolution;
  assert.deepEqual([r("1080p"), r("2K"), r("")], ["2k", "2k", "480p"]);
  assert.equal(planChanges({ ...PLAN, duration: 15, resolution: "1080p" }, { resolution: "2k", duration: 15, ratio: "9:16" }), "所选模型不支持 1080p，将改用 2K");
  const auto = [{ ...models[1], ratios: ["adaptive"] }];
  assert.equal(planChanges({ ...PLAN, duration: 15 }, planInput({ ...PLAN, duration: 15 }, auto, materials, "s1", "omni")), "所选模型不支持 9:16 画幅，将改用 自适应画幅");
});
