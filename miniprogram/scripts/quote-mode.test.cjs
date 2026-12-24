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
    { quoteMode: "按秒", quoteRate: "生成 35 + 参考 30 积分", quoteText: "本次 65 积分" });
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

// A server that still charged a mix by its seconds: what it said then is still said.
test("an older server's per-second mix is confirmed with how it is held and settled", async () => {
  const h = harness(), asked = [];
  await h.api.signIn();
  h.wx.showModal = async (o) => (asked.push(o), { confirm: true });
  h.wx.request = (o) => o.success({ statusCode: 200, data: { units: 650, billingEnabled: true, sufficient: true, availableUnits: 1000, perSecond: true } });
  const { confirmBudget } = h.service("../services/business");
  const kept = "按时长档位预扣，按实际成片秒数结算，多余积分退回。原视频保留。";
  for (const [mix, footer, button] of [
    [{ style: "auto" }, "按时长上限预扣，按实际成片秒数向上取整结算，多余积分退回，失败全退。", "确认生成"],
    [{ style: "sound", sound: { action: "music" } }, kept, "确认生成"],
    [{ style: "subtitles", subtitles: {} }, kept, "确认生成"],
    [{ style: "remove-subtitles", removeSubtitles: {} }, kept, "确认生成"],
    [{ style: "fast" }, "提交后扣除，生成失败自动退回", "确认生成"],
  ]) {
    const sent = await confirmBudget({ kind: "mix", model: "ai-mix", prompt: "", resolution: "", ratio: "", duration: 13, assets: ["v"], mix });
    const { title, content, confirmText } = asked.pop();
    assert.deepEqual([sent.expectedCostUnits, title, confirmText, content.split("\n").pop()], [650, "本次将使用", button, footer], mix.style);
    assert.match(content, /6\.50 积分\n计费方式 按秒 · 每秒 0\.50 × 13 秒\n当前可用 10 积分\n确认后剩余 3\.50 积分/);
  }
});

// Now a mix costs only what its models use: the most it can cost is confirmed, 后期 too.
test("后期 with a paid sound is confirmed as the most it can cost, settled on what was made", async () => {
  const h = harness(), asked = [];
  await h.api.signIn();
  h.wx.showModal = async (o) => (asked.push(o), { confirm: true });
  h.wx.request = (o) => o.success({ statusCode: 200, data: { units: 80, billingEnabled: true, sufficient: true, availableUnits: 1000, perToken: true } });
  const { confirmBudget } = h.service("../services/business");
  const input = { kind: "mix", model: "ai-mix", prompt: "", resolution: "", ratio: "", duration: 0, assets: ["v"], mix: { style: "post", aiMusic: true, post: { clips: [{ asset: 0 }] } } };
  const sent = await confirmBudget(input);
  assert.deepEqual([sent.expectedCostUnits, asked[0].title, asked[0].confirmText], [80, "本次最多使用", "确认"]);
  assert.equal(asked[0].content, "0.80 积分\n计费方式 按量 · 按实际用量扣除\n当前可用 10 积分\n按实际用量结算，多余积分退回，失败全部退回");
  h.wx.request = (o) => o.success({ statusCode: 200, data: { units: 0, billingEnabled: true, sufficient: true, availableUnits: 1000, perToken: true } });
  assert.deepEqual([(await confirmBudget(input)).expectedCostUnits, asked.length], [0, 1], "free work is not asked about");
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
  assert.match(asked[0], /多余积分退回，失败全部退回/);
  // Not enough for the most it can cost: refused before anything is made.
  h.wx.request = (o) => o.success({ statusCode: 200, data: { units: 570, billingEnabled: true, sufficient: false, availableUnits: 100, perToken: true } });
  await assert.rejects(confirmBudget({ kind: "image", model: "seedream", prompt: "夜景", resolution: "4k", ratio: "16:9", duration: 0, assets: [] }), /可用积分不足，需 5\.70，当前 1$/);
});
