const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const MB = 1024 * 1024;
const json = (v) => JSON.parse(JSON.stringify(v));
const pic = (id, size = MB) => ({ id, data: { type: "image/png", url: "https://cdn.test/" + id, thumbnailUrl: "https://cdn.test/s/" + id, size, name: "作品" + id } });
const clip = (id, duration, size = MB) => ({ id, data: { type: "video/mp4", url: "https://cdn.test/" + id, thumbnailUrl: "https://cdn.test/c/" + id, duration, size, name: "视频" + id } });
const settle = async () => { for (let i = 0; i < 10; i++) await new Promise(setImmediate); };
const editor = (model, assets) => ({ assetRevision: 0, data: { assets, maxReferences: 9, availableModels: [model], model: model.id, uploading: false, restoring: false, busy: false, modelsLoading: false, modelError: "" }, setData(v) { Object.assign(this.data, v); }, refreshParameters() {} });

// 创作 opens the picker with what the model still takes of each type (the
// 后台 count and size, a video's length); a type it takes no more of is not
// offered, and none at all is said without opening it.
test("创作 hands the picker the model's limits for each type", async () => {
  const h = harness();
  const { addWorkReferences } = h.service("creation/work-references");
  const model = { id: "m", name: "模型", kind: "video", modes: ["omni_ref"], referenceTypes: ["image", "video"], referenceRules: { omni_ref: { video: { maxSeconds: 15 } } }, settings: { refLimits: { "omniRef.imageCount": 2, "omniRef.imageSizeMB": 10, "omniRef.videoCount": 1, "omniRef.videoSizeMB": 30 } } };
  let opened = "";
  h.wx.navigateTo = (o) => { opened = o.url; setImmediate(() => o.events.picked([])); };
  await addWorkReferences(editor(model, [pic("p0")]));
  assert.ok(opened.includes("kinds=image,video") && opened.includes("max=2&") && opened.includes("&image=1,10,0,2") && opened.includes("&video=1,30,15,1"), opened);
  await addWorkReferences(editor(model, [pic("p0"), pic("p1")]));
  assert.ok(opened.includes("kinds=video&") && !opened.includes("&image="), "no more pictures: videos only");
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  opened = "";
  await addWorkReferences(editor(model, [pic("p0"), pic("p1"), clip("v0", 5)]));
  assert.equal(opened, "");
  assert.deepEqual(errors, ["此模型最多支持 2 个参考图片"]);
});

// The picker greys works too large or too long for the model (the reason on
// them, said whole on a tap) and takes no more of a type than the model does.
test("the picker refuses works past the model's size, length and count", async () => {
  const h = harness();
  await h.api.signIn();
  h.api.request = async () => ({ items: [pic("p1"), pic("big", 12 * MB), pic("p2"), clip("long", 40), clip("v1", 8)], more: false });
  const page = h.page("work-picker"), toasts = [];
  page.getOpenerEventChannel = () => ({ emit() {} });
  h.wx.showToast = (o) => toasts.push(o.title);
  page.onLoad({ kinds: "image,video", max: "9", image: "1,10,0,2", video: "1,30,15,1" });
  await settle();
  assert.deepEqual(json(page.data.items.map((t) => [t.id, t.off])), [["p1", ""], ["big", "超过 10MB"], ["p2", ""], ["long", "超过 15 秒"], ["v1", ""]]);
  const tap = (id) => page.toggle({ currentTarget: { dataset: { id } } });
  tap("big"), tap("long");
  assert.equal(page.data.count, 0);
  tap("p1"), tap("p2"); // one picture is all the model takes
  assert.deepEqual(json([page.data.count, page.data.fullImage, page.data.fullVideo]), [1, true, false]);
  tap("v1");
  assert.deepEqual(json([page.data.count, page.data.fullVideo]), [2, true]);
  assert.deepEqual(toasts, ["当前模型的参考图片不能超过 10 MB", "当前模型最长只能参考 15 秒的视频", "超过上限：图片最多 2 张，已有 1 张"]);
  tap("p1"); // unpicked: pictures can be picked again
  assert.equal(page.data.fullImage, false);
});

// The user's case: 4 pictures in, the model takes 16: 12 more can be picked,
// the 13th is refused saying the limit, how many are in and how many more.
test("a model taking 16 pictures with 4 in leaves 12 to pick", async () => {
  const h = harness();
  const { addWorkReferences } = h.service("creation/work-references");
  const model = { id: "m", name: "模型", kind: "image", modes: ["i2i"], referenceTypes: ["image"], settings: { maxRefImages: 16 } };
  let opened = "";
  h.wx.navigateTo = (o) => { opened = o.url; setImmediate(() => o.events.picked([])); };
  const four = [1, 2, 3, 4].map((i) => pic("have" + i));
  const page = editor(model, four);
  page.data.maxReferences = 16;
  await addWorkReferences(page);
  assert.ok(opened.includes("max=12&") && opened.includes("&image=12,"), opened);
  const h2 = harness();
  await h2.api.signIn();
  h2.api.request = async () => ({ items: Array.from({ length: 13 }, (_, i) => pic("w" + i)), more: false });
  const picker = h2.page("work-picker"), toasts = [];
  picker.getOpenerEventChannel = () => ({ emit() {} });
  h2.wx.showToast = (o) => toasts.push(o.title);
  picker.onLoad({ kinds: "image", max: "12", image: "12,50,0,16" });
  await settle();
  for (let i = 0; i < 13; i++) picker.toggle({ currentTarget: { dataset: { id: "w" + i } } });
  assert.equal(picker.data.count, 12);
  assert.deepEqual(toasts, ["超过上限：图片最多 16 张，已有 4 张"]);
});

// Videos counted together (火山方舟 Seedance's own, or the 后台「参考视频总时长」):
// the picker is told the seconds left, greys a video longer than that, and
// refuses one that would pass it beside those picked; a total used up is
// said without opening; 创作 refuses the same total afterwards.
test("the videos' total length is kept in the picker", async () => {
  const h = harness();
  const { addWorkReferences } = h.service("creation/work-references");
  const { referenceError } = h.service("creation/references");
  const set = { id: "m", name: "模型", kind: "video", modes: ["omni_ref"], referenceTypes: ["video"], settings: { referenceVideoTotalEnabled: true, referenceVideoTotalSeconds: 20 } };
  const ark = { ...set, key: "arkvideo:seedance", settings: {}, referenceRules: { omni_ref: { video: { maxSeconds: 15 } } } };
  let opened = "";
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  h.wx.navigateTo = (o) => { opened = o.url; setImmediate(() => o.events.picked([])); };
  await addWorkReferences(editor(set, [clip("v0", 12)]));
  assert.ok(opened.includes("&video=") && opened.endsWith(",20,8"), opened);
  await addWorkReferences(editor(ark, [clip("v0", 10)]));
  assert.ok(opened.endsWith(",15,5"), opened);
  opened = "";
  await addWorkReferences(editor(set, [clip("v0", 20)]));
  assert.equal(opened, "");
  assert.deepEqual(errors, ["参考视频合计已达此模型的 20 秒上限"]);
  assert.equal(referenceError(set, [clip("a", 12), clip("b", 9)]), "参考视频合计 21 秒，超过此模型的 20 秒上限");
  assert.equal(referenceError(set, [clip("a", 12), clip("b", 8)]), "");

  const h2 = harness();
  await h2.api.signIn();
  h2.api.request = async () => ({ items: [clip("v9", 9), clip("v5", 5), clip("v4", 4)], more: false });
  const picker = h2.page("work-picker"), toasts = [];
  picker.getOpenerEventChannel = () => ({ emit() {} });
  h2.wx.showToast = (o) => toasts.push(o.title);
  picker.onLoad({ kinds: "video", max: "5", video: "5,50,0,5,20,8" });
  await settle();
  assert.deepEqual(json(picker.data.items.map((t) => [t.id, t.off])), [["v9", "超出总时长"], ["v5", ""], ["v4", ""]]);
  const tap = (id) => picker.toggle({ currentTarget: { dataset: { id } } });
  tap("v9"), tap("v5"), tap("v4");
  assert.equal(picker.data.count, 1);
  assert.deepEqual(toasts, ["超过上限：视频合计最多 20 秒，还能加 8 秒", "超过上限：视频合计最多 20 秒，还能加 3 秒"]);
});

// Works the page has already show as 已添加 and cannot be picked again (their
// ids handed over as the picker opens); a length rounds to whole seconds.
test("works already added are marked and not picked twice", async () => {
  const h = harness();
  await h.api.signIn();
  const { pickWorks } = h.service("../utils/work-picker");
  h.api.request = async () => ({ items: [pic("p0"), pic("p1"), clip("v", 59.6)], more: false });
  const page = h.page("work-picker"), toasts = [];
  page.getOpenerEventChannel = () => ({ emit() {} });
  h.wx.showToast = (o) => toasts.push(o.title);
  h.wx.navigateTo = () => {};
  void pickWorks({}, ["image", "video"], 5, {}, ["p0"]);
  page.onLoad({ kinds: "image,video", max: "5" });
  await settle();
  assert.deepEqual(json(page.data.items.map((t) => [t.id, t.off, t.length])), [["p0", "已添加", ""], ["p1", "", ""], ["v", "", "1:00"]]);
  page.toggle({ currentTarget: { dataset: { id: "p0" } } });
  assert.deepEqual(json([page.data.count, toasts]), [0, ["这个作品已经添加过了"]]);
});

// A list left while it was filling goes on when shown again, and a list too
// short to scroll loads more from the note under it.
test("the picker does not get stuck short of a screen", async () => {
  const h = harness();
  await h.api.signIn();
  const asked = [];
  let hold = null;
  h.api.request = (path) => {
    asked.push(path);
    if (path.includes("kind=image")) return Promise.resolve({ items: [], more: false });
    const page = Number(/page=(\d+)/.exec(path)[1]);
    if (page === 2 && !hold) return new Promise((r) => (hold = r)); // still on its way when the tab changes
    return Promise.resolve({ items: page === 1 ? [pic("a")] : [pic("b" + page)], more: page < 5 });
  };
  const picker = h.page("work-picker");
  picker.getOpenerEventChannel = () => ({ emit() {} });
  picker.onLoad({ kinds: "image,video", max: "9" });
  await settle();
  const tab = (value) => picker.choose({ currentTarget: { dataset: { value } } });
  tab("image");
  await settle();
  hold({ items: [pic("late")], more: true }); // dropped: its tab was left
  tab("all");
  await settle();
  assert.ok(picker.data.items.length > 1, "went on filling");
  assert.ok(!picker.data.items.some((t) => t.id === "late"));
  const before = asked.length;
  picker.retryMore();
  await settle();
  assert.ok(asked.length > before || !picker.data.hasMore);
});

// Every 后台 limit left at 0 means "not set", as on the server: the defaults
// apply (20 a type, 50 MB, a reference video 15 s, no total); a type the
// relay declares none of (its rule 0) is not offered.
test("limits set to 0 fall back to the defaults", async () => {
  const h = harness();
  const { addWorkReferences } = h.service("creation/work-references");
  const zero = { "omniRef.imageCount": 0, "omniRef.imageSizeMB": 0, "omniRef.videoCount": 0, "omniRef.videoSizeMB": 0, "omniRef.videoSeconds": 0 };
  const rules = { omni_ref: { image: { maxCount: 20, maxSizeMB: 50 }, video: { maxCount: 20, maxSizeMB: 50, maxSeconds: 15 } } };
  const model = { id: "m", name: "模型", kind: "video", modes: ["omni_ref"], referenceTypes: ["image", "video"], referenceRules: rules, settings: { refLimits: zero, referenceVideoTotalEnabled: false, referenceVideoTotalSeconds: 0 } };
  let opened = "";
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  h.wx.navigateTo = (o) => { opened = o.url; setImmediate(() => o.events.picked([])); };
  await addWorkReferences(editor(model, [pic("p0")]));
  assert.ok(opened.includes("&image=19,50,0,20,0,0") && opened.includes("&video=20,50,15,20,0,0"), opened);
  const image = { id: "i", name: "图片模型", kind: "image", modes: ["i2i"], referenceTypes: ["image"], settings: { maxRefImages: 0, maxRefImageSizeMB: 0 } };
  const page = editor(image, []);
  page.data.maxReferences = 20;
  await addWorkReferences(page);
  assert.ok(opened.includes("&image=20,50,0,20,0,0"), opened);
  const none = { ...model, referenceRules: { omni_ref: { image: { maxCount: 0, maxSizeMB: 50 }, video: rules.omni_ref.video } } };
  await addWorkReferences(editor(none, []));
  assert.ok(opened.includes("kinds=video&") && !opened.includes("&image="), opened);
  opened = "";
  await addWorkReferences(editor({ ...none, referenceTypes: ["image"] }, []));
  assert.equal(opened, "");
  assert.deepEqual(errors, ["此模型不支持参考图片，请移除或更换模型"]);
});
