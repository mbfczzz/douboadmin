const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");

test("quotes say 按次 or 按秒 with the per-second rate and this run's total", () => {
  const { quoteParts } = harness().service("../services/estimate");
  assert.deepEqual({ ...quoteParts({ units: 3500, billingEnabled: true, perSecond: true }, 5) },
    { quoteMode: "按秒", quoteRate: "每秒 7 积分 × 5 秒", quoteText: "本次 35 积分" });
  assert.deepEqual({ ...quoteParts({ units: 3500, billingEnabled: true, perSecond: false }, 5) },
    { quoteMode: "按次", quoteRate: "", quoteText: "本次 35 积分" });
  assert.deepEqual({ ...quoteParts({ units: 6500, referenceUnits: 3000, billingEnabled: true, perSecond: true }, 5) },
    { quoteMode: "按秒", quoteRate: "生成 35 + 参考 30 积分（折后）", quoteText: "本次 65 积分" });
  // Images (no duration) and older servers without the flag stay 按次.
  assert.equal(quoteParts({ units: 400, billingEnabled: true, perSecond: true }, 0).quoteMode, "按次");
  assert.equal(quoteParts({ units: 400, billingEnabled: true }, 5).quoteMode, "按次");
  assert.deepEqual({ ...quoteParts({ units: 0, billingEnabled: false }, 5) }, { quoteMode: "", quoteRate: "", quoteText: "本次不扣积分" });
  // 火山方舟 Seedance: the most a task can cost, settled on usage.
  assert.deepEqual({ ...quoteParts({ units: 5714, billingEnabled: true, perToken: true }, 5) },
    { quoteMode: "按量", quoteRate: "按实际用量扣除，多余退回", quoteText: "最多 57.14 积分" });
  const wxml = fs.readFileSync("pages/create/index.wxml", "utf8");
  assert.match(wxml, /class="quote-mode">\{\{quoteMode\}\}/);
  assert.match(wxml, /class="quote-rate">\{\{quoteRate\}\}/);
});

// 火山方舟 Seedream: 按量 too; the confirmation says it is settled on the pictures made.
test("a 按量 picture is confirmed as the most it can cost, by pictures made", async () => {
  const h = harness();
  await h.api.signIn();
  const asked = [];
  h.wx.showModal = async (o) => (asked.push(o.content), { confirm: true });
  h.wx.request = (o) => o.success({ statusCode: 200, data: { units: 570, billingEnabled: true, sufficient: true, availableUnits: 1000, perToken: true } });
  const { confirmBudget } = h.service("../services/business");
  const input = await confirmBudget({ kind: "image", model: "seedream", prompt: "夜景", resolution: "4k", ratio: "16:9", duration: 0, assets: ["p"] });
  assert.equal(input.expectedCostUnits, 570);
  assert.match(asked[0], /5\.70 积分/);
  assert.match(asked[0], /按量 · 按实际生成张数扣除/);
  assert.match(asked[0], /多余积分退回；失败全部退回/);
  // Not enough for the most it can cost: refused before anything is made.
  h.wx.request = (o) => o.success({ statusCode: 200, data: { units: 570, billingEnabled: true, sufficient: false, availableUnits: 100, perToken: true } });
  await assert.rejects(confirmBudget({ kind: "image", model: "seedream", prompt: "夜景", resolution: "4k", ratio: "16:9", duration: 0, assets: [] }), /可用积分不足，需 5\.70，当前 1$/);
});
