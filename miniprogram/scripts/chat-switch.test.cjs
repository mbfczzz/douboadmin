const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const tick = () => new Promise(setImmediate);
const pick = id => ({ detail: { id } });
const chat = (id, name, key, limit, image) => ({
  id, name, key, kind: "chat", referenceTypes: image ? ["image"] : [],
  settings: { maxPromptChars: limit },
});
const catalog = [
  chat("lite", "豆包", "ark:doubao-seed-2-1-lite", 4000, true),
  chat("flash", "DeepSeek", "deepseek:deepseek-flash", 5000, true),
  chat("pro", "DeepSeek Pro", "deepseek:deepseek-v4-pro", 6000, false),
  chat("seed", "豆包", "ark:doubao-seed-2-0-pro", 7000, true),
  { id: "movie", kind: "video", name: "视频", key: "arkvideo:seedance" },
];

async function agent() {
  const h = harness();
  await h.api.signIn();
  const sent = [], quoted = [];
  h.wx.request = o => {
    const path = o.url.split("/api")[1];
    const ok = data => o.success({ statusCode: 200, data });
    if (path === "/config") return ok({ models: catalog });
    if (path === "/jobs/quote") {
      quoted.push(o.data.model);
      return ok({ units: 10 + catalog.findIndex(m => m.id === o.data.model),
        availableUnits: 9000, billingEnabled: true, perToken: true, sufficient: true });
    }
    if (path === "/jobs" && o.method === "POST") {
      sent.push(o.data);
      return ok({ id: "job", input: o.data, status: "succeeded", result: "好" });
    }
    return ok({ items: [], total: 0 });
  };
  const page = h.page("agent");
  page.setData({ session: { id: "project", version: 1, data: { title: "商品", skill: "general", assets: [] }, assets: [] } });
  await page.loadModels();
  return { page, h, sent, quoted };
}

test("opening immediately after typing keeps all prices when the input debounce fires", async () => {
  const { page, h } = await agent();
  const quotes = [];
  h.service("request").request = () => new Promise(done => quotes.push(done));
  await page.refreshChatPrice(5);
  page.openModels();
  await new Promise(done => setTimeout(done, 25));
  for (const done of quotes) done({ units: 45, billingEnabled: true });
  await tick();
  assert.equal(Object.keys(page.data.modelPrices).length, 4);
  page.onUnload();
});

test("a closed sheet's delayed quotes do not overwrite prices on reopening", async () => {
  const { page, h } = await agent();
  const quotes = [];
  h.service("request").request = () => new Promise(done => quotes.push(done));
  page.openModels();
  const old = quotes.splice(0);
  page.closeModels();
  page.openModels();
  for (const done of quotes) done({ units: 33, billingEnabled: true });
  await tick();
  for (const done of old) done({ units: 66, billingEnabled: true });
  await tick();
  assert.equal(page.data.modelPrices.seed, "每轮 0.33 积分");
  page.onUnload();
});

test("retrying the same turn after trying another variant retains its original key", async () => {
  const { h, page } = await agent();
  const posts = [];
  h.service("request").request = async (path, _, input, key) => {
    if (path === "/jobs/quote") return { units: 10, billingEnabled: true, sufficient: true, availableUnits: 90 };
    posts.push({ model: input.model, key });
    throw new Error("断网");
  };
  page.setData({ prompt: "给我一版脚本" });
  for (const id of ["seed", "lite", "seed"]) {
    await page.pickModel(pick(id));
    await page.send();
  }
  assert.deepEqual(posts.map(p => p.model), ["seed", "lite", "seed"]);
  assert.notEqual(posts[0].key, posts[1].key);
  assert.equal(posts[0].key, posts[2].key);
  page.onUnload();
});

test("leaving extraction during upload cannot start a paid chat afterwards", async () => {
  const { h, sent, page } = await agent();
  const extract = h.page("extract");
  extract.onLoad();
  await tick();
  let finish;
  h.api.chooseMediaFile = async () => ({ path: "img.jpg" });
  h.api.upload = () => new Promise(done => { finish = done; });
  h.wx.showModal = async () => ({ confirm: true });
  const pending = extract.extractImage();
  await tick();
  extract.onUnload();
  finish({ id: "p", data: { type: "image/jpeg" } });
  await pending;
  assert.equal(sent.length, 0);
  page.onUnload();
});

test("a sole remaining endpoint has a readable label even after filtering", () => {
  const { chatItems } = harness().service("chat-model");
  const endpoint = chat("seed", "豆包 ep-2026-id", "ark:ep-2026-id", 1000, true);
  assert.equal(chatItems([endpoint])[0].label, "豆包");
  const items = chatItems([endpoint, { ...endpoint, id: "lite", key: "ark:ep-b", name: "豆包" }]);
  assert.equal(new Set(items.map(m => m.label)).size, 2);
  assert.ok(items.every(m => !m.label.includes("ep-")));
});

for (const reason of ["leave the page", "change account"]) {
  test("pending chat confirmation expires when users " + reason, async () => {
    const { h, page, sent } = await agent();
    page.setData({ prompt: "别丢掉草稿" });
    page.chatCeiling = 0;
    let answer;
    h.wx.showModal = () => new Promise(done => { answer = done; });
    const turn = page.send();
    await tick();
    assert.equal(typeof answer, "function");
    if (reason === "leave the page") page.onHide();
    else h.storage.set("douboSession", { token: "b", userId: "b", expiresAt: Date.now()+60000 });
    answer({ confirm: true });
    await turn;
    assert.equal(sent.length, 0);
    assert.equal(page.data.prompt, "别丢掉草稿");
    page.onUnload();
  });
}

test("old pending turns retain the key but cannot reuse the previous price approval", async () => {
  const { h, page } = await agent();
  const input = { kind: "chat", model: "seed", sessionId: "project", prompt: "原文" };
  h.storage.set("pending-agent", { fingerprint: JSON.stringify(input), input, key: "original-key" });
  const keys = [];
  let quotes = 0;
  h.service("request").request = async (path, _, value, key) => {
    if (path === "/jobs/quote") {
      quotes++;
      return { units: 80, billingEnabled: true, sufficient: true, availableUnits: 90 };
    }
    keys.push(key);
    assert.equal(value.expectedCostUnits, 80);
    return { id: "j" };
  };
  const send = () => h.api.submitInput(input, "agent", true, { chatCeiling: 30 });
  await assert.rejects(send());
  assert.equal(keys.length, 0);
  h.wx.showModal = async () => ({ confirm: true });
  await send();
  assert.equal(quotes, 2);
  assert.deepEqual(keys, ["original-key"]);
  assert.equal(h.storage.has("pending-agent"), false);
  page.onUnload();
});

test("same-provider switches: visible name, quote, submit and saved model agree", async () => {
  for (const [from, to, label] of [
    ["lite", "seed", "豆包 Seed 2.0 Pro"], ["seed", "lite", "豆包 Seed 2.1 Lite"],
    ["flash", "pro", "DeepSeek Pro"], ["pro", "flash", "DeepSeek Flash"],
  ]) {
    const { page, sent, quoted, h } = await agent();
    page.setData({ prompt: "调整上一版" });
    await page.pickModel(pick(from));
    await page.pickModel(pick(to));
    const target = catalog.find(m => m.id === to);
    assert.equal(page.data.models.length, 4);
    assert.equal(page.data.current.label, label);
    assert.equal(page.data.limit, target.settings.maxPromptChars);
    assert.equal(page.data.sees, !!target.referenceTypes.length);
    assert.equal(quoted.at(-1), to);
    await page.send();
    assert.equal(sent.length, 1);
    assert.equal(sent[0].model, to);
    assert.equal(sent[0].sessionId, "project");
    assert.equal(sent[0].expectedCostUnits, 10 + catalog.indexOf(target));
    assert.equal(h.storage.get("agent-model"), to);
    await page.loadModels();
    assert.equal(page.data.model, to);
    page.onUnload();
  }
});

test("slow quote, invalid id and pending send cannot replace the current selection", async () => {
  const { page, h } = await agent();
  let resolve;
  h.service("request").request = (_, __, input) => input.model === "lite"
    ? new Promise(done => { resolve = done; })
    : Promise.resolve({ units: 25, perToken: true, billingEnabled: true });
  const slow = page.pickModel(pick("lite"));
  await page.pickModel(pick("seed"));
  resolve({ units: 99, perToken: true, billingEnabled: true });
  await slow;
  await page.pickModel(pick("movie"));
  page.setData({ busy: true });
  await page.pickModel(pick("flash"));
  assert.equal(page.data.model, "seed");
  assert.equal(page.data.priceHint, "每轮最多约 0.25 积分");
  assert.equal(page.chatCeiling, 25);
  page.onUnload();
});

test("a withdrawn choice is never silently sent to the remaining chat model", async () => {
  const { h, page, sent } = await agent();
  await page.pickModel(pick("seed"));
  h.service("../utils/config-cache").loadConfig = async () => ({ models: [catalog[1]] });
  const errors = [];
  h.api.error = e => errors.push(e.message);
  page.setData({ prompt: "保留我的草稿" });
  await page.send();
  assert.equal(sent.length, 0);
  assert.equal(page.data.prompt, "保留我的草稿");
  assert.match(errors[0], /重新选择/);
  page.onUnload();
});

test("a different choice while the files are saving never submits the earlier tap", async () => {
  const { page, sent } = await agent();
  page.setData({ prompt: "等图片传完" });
  let finish;
  page.saving = new Promise(resolve => { finish = resolve; });
  const send = page.send();
  await tick();
  await page.pickModel(pick("pro"));
  page.saving = undefined;
  finish();
  await send;
  page.onUnload();
  assert.equal(sent.length, 0);
  assert.equal(page.data.prompt, "等图片传完");
});

test("prompt optimization, writing and extraction submit the selected chat ID", async () => {
  const h = harness(), sent = [];
  h.service("../utils/config-cache").loadConfig = async () => ({ models: catalog });
  h.service("jobs").submitInput = async input => {
    sent.push(input.model);
    return { id: "j", status: "succeeded", result: "新文案" };
  };
  const page = h.page("create");
  await page.loadModels();
  assert.equal(page.data.scriptModels.length, 4);
  page.chooseScriptModel(pick("seed"));
  page.setData({ prompt: "拍个产品短片" });
  await page.optimizePrompt();
  page.setData({ feature: "ad" });
  page.chooseScriptModel(pick("pro"));
  await page.aiScript();
  const extract = h.page("extract");
  extract.onLoad();
  await tick();
  assert.deepEqual([...extract.data.readModels.map(m => m.id)], ["flash", "lite", "seed"]);
  extract.chooseReadModel(pick("lite"));
  h.api.chooseMediaFile = async () => ({ path: "p.jpg" });
  h.api.upload = async () => ({ id: "p", data: { type: "image/jpeg" } });
  extract.extractImage();
  await tick();
  assert.deepEqual(sent, ["seed", "pro", "lite"]);
  page.onUnload();
  extract.onUnload();
});
