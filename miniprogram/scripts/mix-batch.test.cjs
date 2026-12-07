const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const input = {
  kind: "mix", model: "ai-mix", prompt: "春天来了。", assets: ["v1", "p1"], ratio: "9:16", resolution: "720p", duration: 30, voice: "",
  mix: { style: "clean", keepOriginalAudio: true, narration: false, captions: false, musicVolume: 0 },
};

// 批量多版本: one price for all versions (confirmed once, checked against
// the balance), then one job per version with its batch and place; a retry
// after a failed send goes on from the version that failed, under its key.
test("several versions are priced once and sent as one job each", async () => {
  const h = harness();
  await h.api.signIn();
  const asked = [], sent = [];
  let available = 1000, fail = true;
  h.wx.showModal = async (o) => (asked.push(o), { confirm: true });
  h.wx.request = (o) => {
    if (o.url.endsWith("/jobs/quote")) return o.success({ statusCode: 200, data: { units: 300, billingEnabled: true, sufficient: true, availableUnits: available } });
    if (o.url.endsWith("/jobs")) {
      if (sent.length === 1 && fail) return (fail = false), o.fail();
      sent.push([o.header["Idempotency-Key"], o.data.mix.batch, o.data.mix.variant, o.data.expectedCostUnits]);
      return o.success({ statusCode: 202, data: { id: "job-" + sent.length } });
    }
  };
  await assert.rejects(h.api.submitBatch(input, 3, "mix"));
  const jobs = await h.api.submitBatch(input, 3, "mix");
  assert.deepEqual(JSON.parse(JSON.stringify(jobs.map((j) => j.id))), ["job-2", "job-3"]);
  assert.equal(asked.length, 1, "confirmed once, not again on the retry");
  assert.match(asked[0].content, /^9 积分[\s\S]*生成数量 3 条 · 每条 3 积分/);
  const [first] = sent, batch = first[1];
  assert.deepEqual(JSON.parse(JSON.stringify(sent.map((s) => s.slice(1)))), [[batch, 0, 300], [batch, 1, 300], [batch, 2, 300]]);
  assert.deepEqual(JSON.parse(JSON.stringify(sent.map((s) => s[0]))), [batch + "-0", batch + "-1", batch + "-2"]);
  available = 500;
  await assert.rejects(h.api.submitBatch({ ...input, prompt: "换一个" }, 3, "mix"), /可用积分不足，需 9/);
});

// The page offers the counts the server allows; more than one opens 任务.
test("the mix page sends its versions together and opens 任务", async () => {
  const h = harness(), page = h.page("mix"), opened = [];
  const open = { enabled: true, maxVariants: 5, model: { id: "ai-mix", durations: [30], resolutions: ["720p"], ratios: ["9:16"] }, voiceModels: [] };
  let batch;
  h.api.request = async () => open;
  h.api.submitBatch = async (input, count, channel) => ((batch = [input.mix.style, count, channel]), [{ id: "a" }, { id: "b" }, { id: "c" }]);
  h.api.submitInput = async () => assert.fail("one job sent for 3");
  h.wx.navigateTo = (o) => opened.push(o.url);
  await page.load();
  page.option({ currentTarget: { dataset: { field: "count", value: 3 } } });
  page.setData({ assets: [{ id: "v1", data: { type: "video/mp4" } }] });
  await page.generate();
  assert.deepEqual(batch, ["clean", 3, "mix"]);
  assert.deepEqual(opened, ["/pages/tasks/index"]);
});

// A new price after some versions went: those stay; only the rest are
// confirmed again and sent, under the same batch.
test("a price change mid-batch confirms and sends only the versions left", async () => {
  const h = harness();
  await h.api.signIn();
  const asked = [], sent = [];
  let units = 300;
  h.wx.showModal = async (o) => (asked.push(o.content), { confirm: true });
  h.wx.request = (o) => {
    if (o.url.endsWith("/jobs/quote")) return o.success({ statusCode: 200, data: { units, billingEnabled: true, sufficient: true, availableUnits: 10000 } });
    if (o.url.endsWith("/jobs")) {
      if (o.data.mix.variant === 1 && o.data.expectedCostUnits === 300) return (units = 400), o.success({ statusCode: 409, data: { error: "积分价格已更新，请重新确认" } });
      sent.push([o.data.mix.batch, o.data.mix.variant, o.data.expectedCostUnits]);
      return o.success({ statusCode: 202, data: { id: "job-" + sent.length } });
    }
  };
  await assert.rejects(h.api.submitBatch(input, 3, "mix"), /积分价格/);
  await h.api.submitBatch(input, 3, "mix");
  const batch = sent[0][0];
  assert.deepEqual(JSON.parse(JSON.stringify(sent)), [[batch, 0, 300], [batch, 1, 400], [batch, 2, 400]]);
  assert.match(asked[1], /^8 积分[\s\S]*生成数量 2 条/);
});
