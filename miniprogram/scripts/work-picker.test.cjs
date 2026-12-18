const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const json = (v) => JSON.parse(JSON.stringify(v));
const pic = (id, extra = {}) => ({ id, data: { type: "image/png", url: "https://cdn.test/" + id, thumbnailUrl: "https://cdn.test/s/" + id, name: "作品" + id, ...extra } });
const clip = (id, duration) => ({ id, data: { type: "video/mp4", url: "https://cdn.test/" + id, thumbnailUrl: "https://cdn.test/c/" + id, duration, name: "视频" + id } });
const nums = (page) => Object.fromEntries(page.data.items.filter((t) => t.n).map((t) => [t.id, t.n]));
const settle = async () => { for (let i = 0; i < 10; i++) await new Promise(setImmediate); };
// The picker answers the opener: navigateTo with events, its "picked" called.
const answer = (h, rows) => (h.wx.navigateTo = (o) => (h.opened = o.url, setImmediate(() => o.events.picked(rows))));

// 我的作品 picker: both kinds as tabs (a tab keeps the picks), covers and
// lengths, picks numbered in order up to the most allowed, 添加 hands them
// back in that order; left without 添加: none.
test("the picker lists works, numbers picks in order and hands them back", async () => {
  const h = harness();
  await h.api.signIn();
  const asked = [], emitted = [];
  h.api.request = async (path) => (asked.push(path), { items: path.includes("kind=video") ? [clip("v1", 72)] : [pic("p1"), pic("p2"), clip("v1", 72)], more: false });
  const page = h.page("work-picker");
  page.getOpenerEventChannel = () => ({ emit: (name, rows) => emitted.push([name, json(rows)]) });
  h.wx.navigateBack = () => {};
  page.onLoad({ kinds: "image,video", max: "2" });
  await settle();
  assert.equal(page.data.tabs.length, 3);
  assert.deepEqual(json(page.data.items.map((t) => [t.id, t.length])), [["p1", ""], ["p2", ""], ["v1", "1:12"]]);
  const tap = (id) => page.toggle({ currentTarget: { dataset: { id } } });
  tap("v1"), tap("p1"), tap("p2"); // the third is past the most
  assert.deepEqual(json([nums(page), page.data.count]), [{ v1: 1, p1: 2 }, 2]);
  page.choose({ currentTarget: { dataset: { value: "video" } } });
  await settle();
  assert.ok(String(asked[1]).includes("kind=video"), String(asked));
  assert.equal(page.data.count, 2, "a tab keeps the picks");
  assert.deepEqual(nums(page), { v1: 1 }, "numbered on another tab too");
  tap("v1"); // unpicked: the rest move up
  assert.deepEqual(nums(page), {});
  page.choose({ currentTarget: { dataset: { value: "all" } } }); // kept: shown at once, not asked again
  assert.deepEqual(json([asked.length, page.data.loading, page.data.items.map((t) => t.id), nums(page)]), [2, false, ["p1", "p2", "v1"], { p1: 1 }]);
  page.confirm();
  page.onUnload();
  assert.deepEqual(emitted.map((e) => [e[0], e[1].map((r) => r.id)]), [["picked", ["p1"]]], "once, in order");
  const h2 = harness();
  await h2.api.signIn();
  h2.api.request = async () => ({ items: [pic("p1")], more: false });
  const left = h2.page("work-picker"), none = [];
  left.getOpenerEventChannel = () => ({ emit: (n, rows) => none.push(rows) });
  left.onLoad({ kinds: "image", max: "3" });
  await settle();
  assert.equal(left.data.tabs.length, 0, "one kind: no tabs");
  left.onUnload();
  assert.deepEqual(json(none), [[]]);
});

// More works load on scrolling (page 2, 3 …), a page with few tiles (works
// taken down left out) brings the next by itself; a second 添加 does not go
// back twice.
test("the picker loads more and goes back once", async () => {
  const h = harness();
  await h.api.signIn();
  const asked = [];
  h.api.request = async (path) => {
    asked.push(path);
    const page = Number(/page=(\d+)/.exec(path)[1]);
    return page === 1 ? { items: [pic("p1")], more: true } : page === 2 ? { items: Array.from({ length: 12 }, (_, i) => pic("q" + i)), more: true } : { items: [pic("z")], more: false };
  };
  const page = h.page("work-picker");
  let backs = 0;
  h.wx.navigateBack = () => backs++;
  page.getOpenerEventChannel = () => ({ emit() {} });
  page.onLoad({ kinds: "image", max: "3" });
  await settle();
  assert.equal(page.data.items.length, 13, "page 1 had one: page 2 followed by itself");
  assert.ok(asked.every((p) => p.includes("size=12")), "a screen or so a page");
  page.onReachBottom();
  await settle();
  assert.deepEqual(asked.map((p) => /page=(\d+)/.exec(p)[1]), ["1", "2", "3"]);
  page.onReachBottom();
  await settle();
  assert.equal(asked.length, 3, "no more after the last");
  page.toggle({ currentTarget: { dataset: { id: "z" } } });
  page.confirm();
  page.confirm();
  assert.equal(backs, 1);
});

// 创作: picked works join the references as uploads do; one the model
// refuses (a video too long for it) is said, the others join; none twice.
test("创作 adds picked works as references, each checked", async () => {
  const h = harness();
  const { addWorkReferences } = h.service("creation/work-references");
  const model = { id: "m", name: "模型", kind: "video", modes: ["omni_ref"], referenceTypes: ["image", "video"], referenceRules: { omni_ref: { video: { maxSeconds: 15 } } }, settings: {} };
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  const page = { assetRevision: 0, data: { assets: [pic("p0")], maxReferences: 5, availableModels: [model], model: "m", uploading: false, restoring: false, busy: false, modelsLoading: false, modelError: "" }, setData(v) { Object.assign(this.data, v); }, refreshParameters() {} };
  answer(h, [pic("p0"), pic("p1"), clip("long", 40)]);
  await addWorkReferences(page);
  assert.ok(h.opened.includes("kinds=image,video") && h.opened.includes("max=4"));
  assert.deepEqual(json(page.data.assets.map((a) => a.id)), ["p0", "p1"]);
  assert.equal(errors.length, 1);
});

// AI混剪: 从我的作品选择 in WeChat's sheet; works join the materials (up to 10, none twice).
test("AI混剪 takes works from 我的作品", async () => {
  const h = harness(), page = h.page("mix");
  page.setData({ config: { enabled: true }, assets: [{ ...pic("p0"), isImage: true }] });
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 1 });
  answer(h, [pic("p0"), clip("v1", 12)]);
  await page.add();
  await settle();
  assert.ok(h.opened.includes("max=9"));
  assert.deepEqual(json(page.data.assets.map((a) => [a.id, a.isImage])), [["p0", true], ["v1", false]]);
});

// Agent: works join the project and the message being written, nothing
// uploaded; one the project has already is not added twice.
test("Agent takes works from 我的作品 into the project", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const saved = [];
  let uploads = 0;
  h.wx.uploadFile = () => uploads++;
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1].split("?")[0];
    if (path === "/agent/sessions/s1" && o.method === "PUT") {
      saved.push(o.data.assets);
      return o.success({ statusCode: 200, data: { id: "s1", version: 2, data: { title: "项目", skill: "general", assets: o.data.assets } } });
    }
    o.success({ statusCode: 200, data: { items: [], total: 0 } });
  };
  page.setData({ session: { id: "s1", version: 1, data: { title: "项目", skill: "general", assets: ["p0"] }, assets: [] }, materials: [{ ...pic("p0"), isImage: true, label: "图片1" }], attached: [] });
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 1 });
  answer(h, [pic("p0"), pic("p1")]);
  await page.addMaterial({ currentTarget: { dataset: { kind: "image" } } });
  await settle();
  assert.ok(h.opened.includes("kinds=image"));
  assert.deepEqual(json(saved), [["p0", "p1"]]);
  assert.deepEqual(json(page.data.attached.map((a) => a.id)), ["p0", "p1"]);
  page.setData({ prompt: "用@图片1和@图片2" });
  await page.detach({ currentTarget: { dataset: { id: "p0" } } });
  assert.equal(page.data.prompt, "用和@图片1");
  assert.equal(page.data.attached[0].projectLabel,"图片2");
  assert.deepEqual(json(page.data.materials.map((a) => a.id)), ["p0", "p1"]);
  assert.equal(uploads, 0);
  page.onUnload();
});

// Pages that show next to nothing (works taken down) are followed at most
// three times by themselves; the rest wait for a scroll.
test("the picker follows thin pages at most three times", async () => {
  const h = harness();
  await h.api.signIn();
  const asked = [];
  h.api.request = async (path) => (asked.push(path), { items: [], more: true });
  const page = h.page("work-picker");
  page.getOpenerEventChannel = () => ({ emit() {} });
  page.onLoad({ kinds: "image", max: "3" });
  await settle();
  assert.equal(asked.length, 4);
  assert.equal(page.data.loading, false);
});

// A long press shows the work whole first (a picture large, a video in the
// player); the list says when it has no more.
test("the picker previews a work on a long press and says the end", async () => {
  const h = harness();
  await h.api.signIn();
  h.api.request = async () => ({ items: [pic("p1"), clip("v1", 8)], more: false });
  const page = h.page("work-picker"), shown = [];
  page.getOpenerEventChannel = () => ({ emit() {} });
  h.wx.previewImage = (o) => shown.push(["image", o.current]);
  h.wx.navigateTo = (o) => shown.push(["video", o.url]);
  page.onLoad({ kinds: "image,video", max: "3" });
  await settle();
  assert.equal(page.data.hasMore, false);
  page.preview({ currentTarget: { dataset: { id: "p1" } } });
  page.preview({ currentTarget: { dataset: { id: "v1" } } });
  assert.deepEqual(shown.map((s) => s[0]), ["image", "video"]);
  assert.equal(shown[0][1], "https://cdn.test/p1", "the original, not the cover");
  assert.equal(page.data.count, 0, "a preview picks nothing");
});
