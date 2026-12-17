const test = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const settings = {
  enabled: true, autoFilm: true, storyboard: true, distinctBatch: true, maxVariants: 5,
  model: { id: "ai-mix", durations: [15, 30], resolutions: ["720p"], ratios: ["9:16"] },
  voiceModels: [{ id: "tts", voices: ["清亮", "低沉"], name: "配音" }],
};
const tap = (i, action) => ({ currentTarget: { dataset: { i, action } } });
const field = (i, field, value) => ({ currentTarget: { dataset: { i, field } }, detail: { value } });
const settle = () => new Promise(setImmediate);
const quote = units => ({ units, availableUnits: 10000, sufficient: true, billingEnabled: true, perSecond: true });
function plans() {
  return { versions: ["亮点先行", "细节特写"].map((name, i) => ({
    name, voice: "清亮",
    board: { scenes: [
      { asset: i + 1, start: 0, seconds: 3, text: i ? "窗边" : "门口" },
      { asset: 2 - i, start: 0, seconds: 2, text: "一杯茶" },
    ] },
  })) };
}
async function ready() {
  const h = harness(), page = h.page("mix"), errors = [], previews = [];
  await h.api.signIn();
  const assets = [
    { id: "a", isImage: false, data: { type: "video/mp4", name: "门口", duration: 20, url: "/v" } },
    { id: "b", isImage: true, data: { type: "image/png", name: "窗边", url: "/b" } },
    { id: "c", isImage: true, data: { type: "image/png", name: "桌面", url: "/c" } },
  ];
  h.api.error = e => errors.push(e.message);
  h.api.request = async (path, method, data) => {
    if (path === "/mix/config") return { ...settings };
    if (path.startsWith("/assets/")) return assets.find(a => path.endsWith("/" + a.id));
    assert.equal(path, "/mix/boards");
    previews.push(data);
    return plans();
  };
  await page.load();
  page.setData({ assets, choosing: true, planCount: 3, preset: 1 });
  return { h, page, errors, previews };
}

test("preview only, change a clip and line, lock it, select and restore the exact approved board", async () => {
  const { h, page, previews, errors } = await ready();
  const sent = [];
  h.api.submitInput = async input => (sent.push(input), { id: "confirmed" });
  page.group({ currentTarget: { dataset: { id: "a" } }, detail: { value: "1" } });
  await Promise.all([page.previewPlans(), page.previewPlans()]);
  assert.deepEqual([previews.length, previews[0].count, sent.length, page.data.picked], [1, 3, 0, 2]);
  assert.deepEqual([...previews[0].groups], [1, 0, 0]);
  assert.match(previews[0].input.prompt, /探店/);
  page.sceneField(field(0, "asset", "2"));
  page.sceneField(field(0, "text", "桌上"));
  page.sceneAction(tap(0, "down"));
  page.sceneAction(tap(1, "lock"));
  page.sceneAction(tap(0, "down"));
  page.sceneField(field(1, "text", "改不动"));
  page.sceneField(field(0, "seconds", "4"));
  assert.deepEqual([...page.data.spans], ["0–4 秒", "4–7 秒"]);
  page.planVoice(field(0, "", "2"));
  page.planTab(tap(1));
  page.pickPlan();
  await page.generate();
  assert.deepEqual(errors, []);
  assert.equal(sent.length, 1);
  const input = sent[0], scene = input.mix.board.scenes[1];
  assert.deepEqual([input.voice, scene.asset, scene.text, scene.locked], ["低沉", 3, "桌上", true]);
  const fresh = await ready(), next = fresh.page;
  fresh.h.storage.set("mix-draft", input);
  next.onShow();
  await settle();
  assert.deepEqual([next.data.auto, next.data.planTotal, next.data.planNames[2]], [true, 7, "3 · 桌面"]);
  assert.equal(next.data.plans[0].board.scenes[1].text, "桌上");
  next.revise(field(0, "", "先介绍门头"));
  await next.generate();
  assert.match(fresh.errors[0], /应用修改/);
  await next.previewPlans();
  assert.match(fresh.previews[0].input.prompt, /先介绍门头/);
  assert.equal(fresh.previews[0].input.mix.board.scenes[1].locked, true);
});

test("a targeted revision preserves the other version and the chosen voice", async () => {
  const { h, page, previews } = await ready();
  await page.previewPlans();
  const first = JSON.stringify(page.data.plans[0]);
  page.planTab(tap(1));
  page.planVoice(field(0, "", "0"));
  page.revise(field(0, "", "把开头换成门头"));
  await page.previewPlans();
  assert.equal(previews[1].count, 1);
  assert.equal(JSON.stringify(page.data.plans[0]), first);
  assert.deepEqual([page.data.plan, page.data.plans[1].voice, page.data.picked], [1, "", 2]);
  h.storage.set("douboSession", { userId: "other" });
  page.onShow();
  await settle();
  assert.deepEqual([page.data.plans.length, page.data.assets.length], [0, 0]);
});

test("a late preview cannot overwrite new assets, a hidden page or another account", async () => {
  for (const after of ["file", "leave", "user"]) {
    const { h, page } = await ready();
    let respond;
    h.api.request = () => new Promise(ok => { respond = ok; });
    const work = page.previewPlans();
    if (after === "leave") page.onHide();
    if (after === "file") page.setData({ "assets[0].id": "changed" });
    if (after === "user") h.storage.set("douboSession", { userId: "another" });
    respond(plans());
    await work;
    assert.deepEqual([page.data.planning, page.data.plans.length], [false, 0]);
  }
});

test("no fallback to an unedited job when batch support disappears", async () => {
  const { h, page, errors } = await ready();
  await page.previewPlans();
  page.setData({ "config.distinctBatch": false });
  h.api.submitBatch = () => assert.fail("lost the board");
  await page.generate();
  assert.match(errors[0], /仅可选择一个版本/);
});

test("direct auto and the interrupted legacy batch keep their original submit paths", async () => {
  const { h, page, previews, errors } = await ready();
  const calls = [];
  h.api.submitInput = async input => (calls.push(input), { id: "direct" });
  page.setData({ choosing: false });
  await page.generate();
  assert.equal(calls[0].mix.style, "auto");
  assert.equal(calls[0].mix.board, undefined);
  assert.equal(calls[0].mix.unique, undefined);
  assert.equal(previews.length, 0);
  const old = await ready();
  old.page.setData({ auto: false, count: 3 });
  const input = old.h.service("../pages/mix/submit").mixInput(old.page.data);
  const fingerprint = JSON.stringify([input, 3]);
  old.h.storage.set("pending-mix", { key: "original-key", sent: 2, fingerprint, input });
  const paths = [];
  old.h.wx.request = o => {
    paths.push([o.url.split("/api/")[1], o.header["Idempotency-Key"], o.data.mix?.unique]);
    o.success({ statusCode: 202, data: { id: "last" } });
  };
  await old.page.generate();
  assert.deepEqual(paths, [["jobs", "original-key-2", undefined]]);
  assert.equal(old.h.nav[0]?.url, "/pages/tasks/index");
  assert.deepEqual([...errors, ...old.errors], []);
});

test("during a rollback, never resubmit a partial batch as a new legacy batch", async () => {
  const { h, page, errors } = await ready();
  page.setData({ auto: false, count: 3 });
  const keys = [];
  h.wx.showModal = async () => ({ confirm: true });
  h.wx.request = o => {
    if (o.url.endsWith("/mix/variants")) return o.success({ statusCode: 200, data: { lanes: [0, 1, 2] } });
    if (o.url.endsWith("/quote")) return o.success({ statusCode: 200, data: quote(300) });
    keys.push(o.header["Idempotency-Key"]);
    if (keys.length === 2) return o.fail();
    o.success({ statusCode: 202, data: { id: "job" } });
  };
  await page.generate();
  assert.equal(keys.length, 2);
  page.setData({ "config.distinctBatch": false });
  await page.generate();
  assert.equal(keys.length, 2);
  assert.match(errors.at(-1), /批次/);
  page.setData({ "config.distinctBatch": true });
  await page.generate();
  assert.deepEqual(keys, [keys[0], keys[1], keys[1], keys[0].slice(0,-1)+"2"]);
});

test("changing account while confirming a batch prevents submission", async () => {
  const { h, page } = await ready();
  await page.previewPlans();
  let submits = 0;
  h.wx.request = o => {
    if (o.url.endsWith("/jobs")) submits++;
    o.success({ statusCode: 200, data: o.url.endsWith("/quote") ? quote(300) : { lanes: [0, 1] } });
  };
  h.wx.showModal = async () => {
    h.storage.set("douboSession", { userId: "other" });
    return { confirm: true };
  };
  await page.generate();
  assert.equal(submits, 0);
  assert.equal(h.storage.has("mix-versions:wx-user"), false);
});

test("manual duplicate warning is cancellable and only the remaining unique lanes are priced", async () => {
  const { h, page } = await ready();
  page.setData({ auto: false, count: 5 });
  const sent = [], dialogs = [];
  let accept = false;
  h.wx.showModal = async o => (dialogs.push(o.content), { confirm: accept });
  h.wx.request = o => {
    sent.push(o);
    const data = o.url.endsWith("/mix/variants") ? { lanes: [0, 2] } : o.url.endsWith("/quote") ? quote(300) : { id: "done" };
    o.success({ statusCode: 200, data });
  };
  await page.generate();
  assert.equal(sent.length, 1);
  accept = true;
  await page.generate();
  assert.match(dialogs[2], /^6 积分[\s\S]*2 条/);
  assert.deepEqual(sent.slice(3).map(o => [o.data.mix.variant, o.data.mix.unique]), [[0, true], [2, true]]);
});

test("interrupted version batch re-quotes only outstanding jobs under their original keys", async () => {
  const { h, page } = await ready();
  await page.previewPlans();
  const submitted = [], prompts = [];
  let checks = 0, price = 300;
  h.wx.showModal = async o => (prompts.push(o.content), { confirm: true });
  h.wx.request = o => {
    if (o.url.endsWith("/mix/variants")) {
      checks++;
      assert.equal(o.data.versions.length, 2);
      return o.success({ statusCode: 200, data: { lanes: [0, 1] } });
    }
    if (o.url.endsWith("/quote")) return o.success({ statusCode: 200, data: quote(price) });
    submitted.push([o.header["Idempotency-Key"], o.data.mix.board.scenes[0].text, o.data.expectedCostUnits]);
    if (submitted.length === 2) return o.fail();
    o.success({ statusCode: 202, data: { id: "ok" } });
  };
  await page.generate();
  price = 400;
  await page.generate();
  const key = submitted[0][0].slice(0, -2);
  assert.equal(checks, 1);
  assert.deepEqual(submitted, [[key+"-0","门口",300],[key+"-1","窗边",300],[key+"-1","窗边",400]]);
  assert.match(prompts[0], /^6 积分/);
  assert.match(prompts[1], /^4 积分/);
  assert.equal(h.storage.has("mix-versions:wx-user"), false);
});
