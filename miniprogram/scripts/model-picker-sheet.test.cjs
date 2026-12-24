const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const ts = require("typescript");
const { wxmlToJs } = require("miniprogram-compiler");
const { harness } = require("./harness.cjs");

const base = "components/model-picker/index";
const parts = "pages/agent/parts/";
const code = wxmlToJs(process.cwd(), {
  wxmlList: [base + ".wxml", "pages/agent/index.wxml", "utils/plan-review.wxml", "utils/prompt-text.wxml",
    ...fs.readdirSync(parts).filter(n => n.endsWith(".wxml")).map(n => parts + n)],
  wxsList: ["utils/mentions.wxs", "pages/agent/skill-suggestions.wxs", "pages/agent/composer.wxs", "pages/agent/gen-card.wxs"],
});
const ctx = vm.createContext({ window: { __webview_engine_version__: 0.02 } });
const render = vm.runInContext("(function(){" + code + "})()", ctx);
const tree = (file, data) => render(file + ".wxml")(vm.runInContext("(" + JSON.stringify(data) + ")", ctx));
const flat = n => [n, ...Array.from(n.children || []).flatMap(flat)];
const tap = id => ({ currentTarget: { dataset: { id } } });
const models = [
  { id: "one", label: "GPT Image 2(低价1)", iconURL: "/one.png" },
  { id: "two", label: "GPT Image 2 (低价2)", description: "适合海报" },
];

let spec;
const js = ts.transpile(fs.readFileSync(base + ".ts", "utf8"), { target: ts.ScriptTarget.ES2020 });
vm.runInNewContext(js, { Component(definition) { spec = definition; } });
function picker(variant, list = models, value = "one") {
  const events = [];
  const p = {
    ...spec.methods, events,
    data: { ...spec.data, variant, models: list, value, disabled: false },
    setData(change) { Object.assign(this.data, change); },
    triggerEvent(type, detail) { events.push([type, detail?.id]); },
  };
  spec.observers["models, value"].call(p, list, value);
  return p;
}

test("Agent mounts the generation sheet outside the chat scroll view and opens it from the plan", () => {
  const h = harness(), p = h.page("agent");
  const plan = { title: "产品海报", kind: "image", prompt: "参考@图片1", shots: [] };
  p.setData({ ready: true, messages: [{ id: "plan", role: "assistant", latest: true, plan }],
    planModels: models, planModel: "two", planPrice: { id: "plan" } });
  const page = tree("pages/agent/index", p.data);
  const pickers = flat(page).filter(n => n.tag === "wx-model-picker");
  assert.deepEqual(pickers.map(n => n.attr.variant), ["trigger", "sheet"]);
  const scroll = flat(page).find(n => n.tag === "wx-scroll-view" && flat(n).includes(pickers[0]));
  assert.ok(scroll && !flat(scroll).includes(pickers[1]));
  assert.equal(pickers[1].attr.scope, "plan");
  assert.equal(pickers[1].attr["bind:change"], "choosePlanModel");
  const sheet = picker("sheet", models, "two");
  p.selectComponent = id => id === "#" + pickers[1].attr.id ? sheet : null;
  p[pickers[0].attr["bind:open"]]();
  assert.equal(sheet.data.open, true);
  p.onUnload();
});

test("the trigger renders no local popup, and a single or disabled model cannot open one", () => {
  const p = picker("trigger");
  p.show();
  assert.deepEqual(p.events, [["open", undefined]]);
  assert.ok(!flat(tree(base, p.data)).some(n => n.tag === "wx-t-popup"));
  for (const list of [[], models.slice(0, 1), models]) {
    const testPicker = picker("both", list);
    testPicker.data.disabled = list.length > 1;
    testPicker.show();
    assert.equal(testPicker.data.open, false);
  }
});

test("the sheet locates the current model and keeps the complete name, description and fallback icon", () => {
  const list = Array.from({ length: 22 }, (_, i) => ({ ...models[i % 2], id: "id-" + i }));
  const p = picker("sheet", list, "id-21");
  p.show();
  const nodes = flat(tree(base, p.data));
  const selected = nodes.filter(n => n.attr?.ariaChecked);
  assert.equal(selected.length, 1);
  assert.equal(selected[0].attr["data-id"], "id-21");
  assert.equal(nodes.find(n => n.tag === "wx-scroll-view").attr.scrollIntoView, selected[0].attr.id);
  assert.ok(flat(selected[0]).includes(list[21].label));
  assert.ok(flat(selected[0]).includes(list[21].description));
  assert.ok(flat(selected[0]).some(n => n.attr?.name === "app"));
  assert.ok(!nodes.some(n => n.attr?.bindtap === "show"));
});

test("a model tap changes once, a repeat or stale selection never changes the plan", () => {
  for (const variant of ["sheet", "both"]) {
    const p = picker(variant);
    p.show();
    p.pick(tap("one"));
    assert.equal(p.data.open, false);
    p.show();
    p.pick(tap("gone"));
    assert.deepEqual(p.events, []);
    p.show();
    p.pick(tap("two"));
    p.pick(tap("two"));
    assert.deepEqual(p.events, [["change", "two"]]);
  }
});

test("a plan change, leaving the page, or options disappearing close the picker", () => {
  const p = picker("sheet");
  for (const close of [spec.observers["scope, disabled"], spec.pageLifetimes.hide,
    () => spec.observers["models, value"].call(p, [], "")]) {
    p.show();
    close.call(p);
    p.pick(tap("two"));
    assert.equal(p.data.open, false);
    assert.deepEqual(p.events, []);
  }
});

test("chat tabs show only the selected family and emit the concrete model ID", () => {
  const list = [
    { id: "lite", group: "豆包", label: "豆包 Seed 2.1 Lite", sees: true },
    { id: "flash", group: "DeepSeek", label: "DeepSeek Flash", sees: true },
    { id: "pro", group: "DeepSeek", label: "DeepSeek Pro", sees: false },
    { id: "seed", group: "豆包", label: "豆包 Seed" },
    { id: "other", group: "其他", label: "第三款" },
  ];
  const p = picker("chat", list, "flash");
  p.data.prices = { pro: "每轮最多约 0.45 积分" };
  spec.lifetimes.attached.call(p);
  const rows = () => flat(tree(base, p.data)).filter(n => n.attr?.["data-id"]);
  const select = group => p.filter({ currentTarget: { dataset: { group } } });
  assert.equal(p.data.open, true);
  assert.deepEqual(rows().map(n => n.attr["data-id"]), ["flash", "pro"]);
  assert.ok(flat(rows()[1]).includes(p.data.prices.pro));
  assert.ok(flat(rows()[1]).includes("仅文字"));
  assert.ok(rows()[0].attr.ariaChecked);
  select("其他");
  assert.deepEqual(rows().map(n => n.attr["data-id"]), ["other"]);
  select("豆包");
  assert.deepEqual(rows().map(n => n.attr["data-id"]), ["lite", "seed"]);
  assert.equal(p.events.length, 0);
  p.pick(tap("seed"));
  assert.deepEqual(p.events, [["change", "seed"], ["close", undefined]]);
  p.show();
  assert.equal(p.data.group, "DeepSeek");
  p.pick(tap("lite"));
  assert.equal(p.events.filter(e => e[0] === "change").length, 1);
});

test("a single provider or one choice per provider needs no tabs", () => {
  for (const second of ["DeepSeek","豆包"]) {
    const p = picker("both", [{ ...models[0],group:"DeepSeek" },{ ...models[1],group:second }]);
    p.show();
    assert.equal(p.data.groups.length, 0);
    assert.equal(flat(tree(base,p.data)).filter(n => n.attr?.["data-id"]).length, 2);
    p.pick(tap("two"));
    assert.deepEqual(p.events, [["change", "two"]]);
  }
});
