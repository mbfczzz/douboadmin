const test = require("node:test");
const assert = require("node:assert/strict");
const vm = require("node:vm");
const { wxmlToJs } = require("miniprogram-compiler");
const { prepare, chooseSpec, tick } = require("./remake-fixture.cjs");

const page = "pages/task-detail/index.wxml";
const picker = "components/model-picker/index.wxml";
const compiled = wxmlToJs(process.cwd(), { wxmlList: [page, picker], wxsList: ["utils/mentions.wxs"] });
const ctx = vm.createContext({ window: { __webview_engine_version__: 0.02 } });
const render = vm.runInContext("(function(){" + compiled + "})()", ctx);
const tree = (file, data) => render(file)(vm.runInContext("(" + JSON.stringify(data) + ")", ctx));
const flat = n => [n, ...Array.from(n.children || []).flatMap(flat)];
const tap = key => ({ currentTarget: { dataset: { key } } });

test("the remake picker opens outside the content and highlights the selected method", async () => {
  const { task, models, h } = await prepare();
  require("./remake-fixture.cjs").splitModels(models);
  h.service("../utils/config-cache").loadConfig = async () => ({ models, remakeVideoEdit: true });
  h.service("hot-import").editOptions = async () => ({ seconds: 10, models: { video: 2 } });
  h.service("hot-import").remakeBrief = async (...args) => ({ prompt: args[6] ? "编辑视频1" : "参考@视频1", edit: args[6] });
  await task.loadRemakeModels();
  task.setData({ loading: false });
  const root = tree(page, task.data);
  const trigger = flat(root).find(n => n.attr?.["data-key"] === "method");
  assert.ok(trigger);
  assert.ok(!flat(root).some(n => n.tag === "wx-picker"));
  const child = h.component("components/model-picker");
  task.selectComponent = selector => {
    assert.equal(selector, "#remake-options");
    const sheet = flat(tree(page, task.data)).find(n => n.attr?.id === "remake-options");
    assert.equal(sheet.attr.variant, "options");
    assert.equal(sheet.attr.title, "复刻方式");
    assert.equal(sheet.attr["bind:change"], "changeRemakeSpec");
    const current = sheet.attr.models.find(m => m.id === sheet.attr.value);
    child.setData({ ...sheet.attr, current });
    return child;
  };
  task[trigger.attr.bindtap](tap("method"));
  assert.equal(child.data.open, true);
  const nodes = flat(tree(picker, child.data));
  assert.equal(nodes.filter(n => n.attr?.ariaChecked).length, 1);
  assert.equal(nodes.find(n => n.attr?.ariaChecked).attr["data-id"], "omni_ref");
  assert.deepEqual(Array.from(task.data.specMenu.items, item => item.id), ["video_edit", "omni_ref"]);
  assert.ok(nodes.includes("参考复刻") && nodes.includes("视频编辑"));
  assert.ok(nodes.some(n => n.attr?.name === "movie-clapper"));
  assert.ok(!nodes.some(n => n.attr?.bindtap === "show"));
  child.hide();
  assert.equal(task.draftPlan.mode, "omni_ref");
});

test("fixed specs do not open and an outdated or repeated choice is ignored", async () => {
  const { task } = await prepare();
  let opens = 0;
  task.selectComponent = () => ({ show() { opens++; } });
  task.openRemakeSpec(tap("ratio"));
  assert.equal(opens, 0);
  task.openRemakeSpec(tap("duration"));
  assert.equal(opens, 1);
  const pick = id => task.changeRemakeSpec({ detail: { id } });
  task.setData({ remakeModel: "another" });
  await pick("5");
  assert.equal(task.prefs, undefined);
  task.setData({ remakeModel: "video" });
  task.openRemakeSpec(tap("duration"));
  await pick("5");
  await pick("10");
  assert.equal(task.prefs.duration, 5);
});

test("a delayed sheet cannot reopen after leaving and returning to the same task", async () => {
  const { task } = await prepare();
  const original = task.setData.bind(task);
  let show, opened = 0;
  task.selectComponent = () => ({ show() { opened++; } });
  task.setData = (data, done) => {
    original(data);
    show = done;
  };
  task.openRemakeSpec(tap("duration"));
  task.onHide();
  task.visible = true;
  show();
  assert.equal(opened, 0);
});

test("an old confirmation cannot replace a draft on returning to the task", async () => {
  const { task, dialogs } = await prepare();
  task.editRemakePrompt({ detail: { value: "我的手写稿" } });
  const pending = chooseSpec(task, "duration", 0);
  await tick();
  task.onHide();
  task.visible = true;
  dialogs[0].resolve(true);
  await pending;
  assert.equal(task.data.remakePrompt, "我的手写稿");
  assert.equal(task.draftPlan.seconds, 10);
});

test("a selected resolution removed before submission cannot silently turn into another tier", async () => {
  const { task, models, videos } = await prepare();
  models[0].resolutions = ["720p", "1080p"];
  await task.loadRemakeModels();
  await chooseSpec(task, "resolution", 1);
  assert.equal(task.data.remakeSpecs.find(s => s.key === "resolution").text, "1080p");
  models[0].resolutions = ["720p"];
  await task.generateRemake();
  assert.equal(videos.length, 0);
  assert.ok(task.data.draftError);
});

test("the reviewed landscape ratio survives a second brief with missing dimensions", async () => {
  const { task, models, videos, h } = await prepare();
  models[0].ratios = ["9:16", "16:9"];
  h.service("hot-import").remakeBrief = async () => ({ prompt: "参考@视频1", width: 1280, height: 720 });
  await task.refreshRemake(true);
  assert.equal(task.data.remakeSpecs.find(s => s.key === "ratio").text, "16:9");
  h.service("hot-import").remakeBrief = async () => ({ prompt: "参考@视频1" });
  await task.generateRemake();
  assert.equal(videos[0].ratio, "16:9");
});

test("a resolution change cannot wipe a manual draft after duration settings change", async () => {
  const { task, models } = await prepare();
  task.editRemakePrompt({ detail: { value: "不要丢掉这句话" } });
  models[0].durations = [5, 8];
  models[0].resolutions = ["720p", "1080p"];
  await task.loadRemakeModels();
  assert.ok(task.data.draftError);
  await chooseSpec(task, "resolution", 1);
  assert.equal(task.data.remakePrompt, "不要丢掉这句话");
  assert.ok(task.data.draftError);
});
