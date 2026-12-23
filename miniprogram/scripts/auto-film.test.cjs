const test = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const config = {
  enabled: true, autoFilm: true, maxVariants: 5,
  model: { id: "ai-mix", durations: [10, 30], resolutions: ["720p"], ratios: ["9:16"] },
  voiceModels: [{ id: "voice", voices: ["清亮", "低沉"], name: "配音" }],
};
const assets = [{ id: "a", data: { type: "video/mp4" } }, { id: "b", data: { type: "image/png" } }];
const settle = () => new Promise(setImmediate);

async function ready(settings = config) {
  const h = harness(), page = h.page("mix"), sent = [];
  h.api.request = async () => settings;
  h.api.submitInput = async (input, channel) => {
    sent.push({ input, channel });
    return { id: "done" };
  };
  h.api.submitBatch = async () => assert.fail("one click must only create one job");
  await page.load();
  page.setData({ assets });
  return { h, page, sent };
}

test("upload only: quote the same mix, confirm once, use the same asset IDs without a script", async () => {
  const { h, page } = await ready();
  assert.equal(page.data.auto, true);
  await h.api.signIn();
  const calls = [], dialogs = [];
  h.api.submitInput = h.service("jobs").submitInput;
  h.wx.showModal = async o => (dialogs.push(o.content), { confirm: true });
  h.wx.request = o => {
    calls.push(o);
    if (o.url.endsWith("/jobs/quote")) return o.success({ statusCode: 200, data: {
      perSecond: true, units: 3000, billingEnabled: true, sufficient: true, availableUnits: 5000,
    } });
    o.success({ statusCode: 202, data: { id: "job" } });
  };
  await Promise.all([page.generate(), page.generate()]);
  assert.equal(dialogs.length, 1);
  assert.match(dialogs[0], /多余积分退回/);
  assert.deepEqual(calls.map(o => o.url.split("/api/")[1]), ["jobs/quote", "jobs"]);
  const body = calls[1].data;
  assert.equal(body.expectedCostUnits, 3000);
  assert.equal(body.prompt, "");
  assert.equal(body.model, "ai-mix");
  assert.equal(body.duration, 30);
  assert.deepEqual([...body.assets], ["a", "b"]);
  assert.equal(body.mix.style, "auto");
  assert.equal(body.mix.ttsModel, "voice");
  assert.equal(body.mix.captions, true);
});

test("automatic requirements are distinct from a manual script and ignore hidden batch settings", async () => {
  const { page, sent } = await ready();
  const toggle = (field, value) => page.toggle({ currentTarget: { dataset: { field } }, detail: { value } });
  page.input({ detail: { value: "开头用第二段" } });
  toggle("auto", false);
  page.input({ detail: { value: "原稿" } });
  page.setData({ count: 3 });
  await page.load();
  assert.equal(page.data.auto, false);
  toggle("auto", true);
  toggle("autoVoice", false);
  toggle("autoCaptions", false);
  await page.generate();
  assert.equal(sent[0].input.prompt, "开头用第二段");
  assert.equal(sent[0].input.mix.narration, false);
  assert.equal(sent[0].input.mix.captions, false);
  assert.equal(page.data.script, "原稿");
  assert.equal(sent[0].channel, "mix");
});

test("older server, unavailable director and historical manual jobs retain their mode", async () => {
  const { page, sent } = await ready({ ...config, autoFilm: undefined });
  assert.equal(page.data.auto, false);
  await page.generate();
  assert.equal(sent[0].input.mix.style, "clean");
  const manual = harness();
  const fresh = manual.page("mix");
  manual.api.request = async path => path === "/mix/config" ? config : assets.find(a => path.endsWith("/" + a.id));
  manual.storage.set("mix-draft", sent[0].input);
  fresh.onShow();
  await settle();
  assert.equal(fresh.data.auto, false);
  const again = harness();
  const restored = again.page("mix");
  again.api.request = async () => config;
  const old = sent[0].input;
  again.storage.set("mix-draft", { ...old, assets: [], prompt: "看产品", mix: { ...old.mix, style: "auto" } });
  restored.onShow();
  await settle();
  assert.equal(restored.data.brief, "看产品");
  assert.equal(restored.data.auto, true);
  again.api.request = async () => ({ ...config, autoFilm: false });
  const errors = [];
  again.api.error = e => errors.push(e.message);
  again.api.submitInput = () => assert.fail("no manual fallback");
  await restored.load();
  restored.setData({ assets });
  await restored.generate();
  assert.match(errors[0], /AI 自动混剪暂不可用/);
});

test("leaving the film page or changing a file invalidates the pending quote", async () => {
  for (const hide of [true, false]) {
    const { h, page } = await ready();
    await h.api.signIn();
    page.setData({ assets: assets.map(a => ({ ...a })) });
    h.api.submitInput = h.service("jobs").submitInput;
    let quoted, submits = 0, dialogs = 0;
    h.wx.showModal = async () => {
      dialogs++;
      return { confirm: true };
    };
    h.wx.request = o => {
      if (o.url.endsWith("/jobs/quote")) quoted = o.success;
      else {
        submits++;
        o.success({ statusCode: 202, data: { id: "j" } });
      }
    };
    const pending = page.generate();
    await settle();
    if (hide) page.onHide();
    else page.setData({ "assets[0].id": "replacement" });
    quoted({ statusCode: 200, data: { units: 3000, billingEnabled: true, sufficient: true, availableUnits: 5000 } });
    await pending;
    assert.deepEqual([dialogs, submits, page.data.busy], [0, 0, false]);
  }
});

test("lost responses on two films: each retry rechecks cost and keeps its own job key", async () => {
  const { h, page } = await ready();
  await h.api.signIn();
  const keys = [], prompts = [];
  let quotes = 0;
  h.api.submitInput = h.service("jobs").submitInput;
  h.api.error = () => {};
  h.wx.showModal = async () => ({ confirm: true });
  h.wx.request = o => {
    if (o.url.endsWith("/jobs/quote")) {
      quotes++;
      o.success({ statusCode: 200, data: { units: 3000, billingEnabled: true, sufficient: true, availableUnits: 5000 } });
    } else {
      keys.push(o.header["Idempotency-Key"]);
      prompts.push(o.data.prompt);
      o.fail();
    }
  };
  for (const brief of ["先看商品", "先看细节", "先看商品", "先看商品", "先看细节"]) {
    page.setData({ brief });
    await page.generate();
  }
  assert.equal(new Set(keys).size, 2);
  assert.equal(quotes, 5);
  for (let i = 0; i < keys.length; i++) assert.equal(keys[i], keys[prompts.indexOf(prompts[i])]);
});

test("cancelled new price does not lose the interrupted film or auto-submit a retry", async () => {
  const { h, page } = await ready();
  await h.api.signIn();
  const submit = h.service("jobs").submitInput;
  const input = h.service("../pages/mix/submit").mixInput(page.data);
  const calls = [];
  let price = 3000, accept = true;
  h.wx.showModal = async () => ({ confirm: accept });
  h.wx.request = o => {
    if (o.url.endsWith("/jobs/quote")) {
      return o.success({ statusCode: 200, data: {
        units: price, billingEnabled: true, sufficient: true, availableUnits: 5000,
      } });
    }
    calls.push([o.header["Idempotency-Key"], o.data.expectedCostUnits]);
    if (calls.length === 1) o.fail();
    else o.success({ statusCode: 200, data: { id: "ok" } });
  };
  await assert.rejects(submit(input, "mix"), /连接失败/);
  price = 3500;
  accept = false;
  await assert.rejects(submit(input, "mix"));
  assert.equal(calls.length, 1);
  accept = true;
  await submit(input, "mix");
  assert.deepEqual(calls[1], [calls[0][0], 3500]);
  await submit(input, "mix");
  assert.notEqual(calls[1][0], calls[2][0]);
});
