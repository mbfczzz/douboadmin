const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const plain = (v) => JSON.parse(JSON.stringify(v));

test("编辑 brings a sent question back; sending asks again and revises it", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const sent = [];
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data, statusCode = 200) => o.success({ statusCode, data });
    if (path === "/config") return ok({ models: [{ id: "db", kind: "chat", referenceTypes: ["image"] }] });
    if (path === "/jobs" && o.method === "POST") return sent.push(o.data), ok({ id: "c2", status: "succeeded", result: "好", input: o.data }, 202);
    return ok({ items: [], total: 0 });
  };
  const { materialLabels } = h.service("../pages/agent/materials");
  const materials = materialLabels([{ id: "p1", isImage: true, data: { url: "/1.png" } }, { id: "p2", isImage: true, data: { url: "/2.png" } }, { id: "v1", isImage: false, data: { url: "/v.mp4", thumbnailUrl: "/v.jpg" } }]);
  page.setData({ session: { id: "s1", version: 1, data: { title: "店", skill: "general", assets: [] }, assets: [] }, materials, model: "db" });
  page.history = [{ id: "c1", status: "succeeded", result: "旧回答", input: { kind: "chat", prompt: "分析这张图片", assets: ["p2", "v1"], sessionId: "s1" } }];
  page.editMessage({ currentTarget: { dataset: { id: "c1u" } } });
  assert.equal(page.data.prompt, "分析这张图片");
  // An old question reopens with project labels.
  assert.deepEqual(plain(page.data.attached.map((m) => [m.id, m.label])), [["p2", "图片2"], ["v1", "视频1"]]);
  assert.equal(page.data.editing, "c1");
  page.setData({ prompt: "分析这张图片的配色" });
  await page.send();
  assert.equal(sent[0].revises, "c1");
  assert.deepEqual(plain(sent[0].assets), ["p2", "v1"]);
  assert.equal(page.data.editing, "");
  // A plain message afterwards revises nothing; 取消 clears an edit.
  page.setData({ prompt: "再来一版" });
  await page.send();
  assert.equal(sent[1].revises, undefined);
  // A file since removed from the project is said, not silently dropped.
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  page.history = [{ id: "c1", status: "succeeded", result: "旧回答", input: { kind: "chat", prompt: "分析这张图片", assets: ["p2", "gone"], sessionId: "s1" } }];
  page.editMessage({ currentTarget: { dataset: { id: "c1u" } } });
  assert.deepEqual(plain(page.data.attached.map((m) => m.id)), ["p2"]);
  assert.match(toasts.join(), /有 1 个附件已从项目移除/);
  page.cancelEdit();
  assert.equal(page.data.editing, "");
  assert.equal(page.data.prompt, "");
  page.onUnload();
});

test("sending waits for attachments still uploading", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const toasts = [], posts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  h.wx.request = (o) => (o.method === "POST" && posts.push(o.url), o.success({ statusCode: 200, data: { models: [] } }));
  page.setData({ session: { id: "s1", version: 1, data: { title: "店", skill: "general", assets: [] }, assets: [] }, prompt: "哪张好", uploading: true });
  await page.send();
  assert.equal(posts.length, 0);
  assert.match(toasts.join(), /素材还在上传/);
  page.onUnload();
});

test("× on an attachment 编辑 brought back keeps it in the project; a fresh one leaves", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const puts = [];
  h.wx.request = (o) => (o.method === "PUT" && puts.push(o.data.assets), o.success({ statusCode: 200, data: { id: "s1", version: 2, data: { assets: (o.data || {}).assets || [] } } }));
  const { materialLabels } = h.service("../pages/agent/materials");
  const materials = materialLabels([{ id: "p1", isImage: true, data: { url: "/1.png" } }, { id: "p2", isImage: true, data: { url: "/2.png" } }]);
  page.setData({ session: { id: "s1", version: 1, data: { title: "店", skill: "general", assets: ["p1", "p2"] }, assets: [] }, materials });
  page.setData({ attached: [materials[0], { ...materials[1], fresh: true }] });
  await page.detach({ currentTarget: { dataset: { id: "p1" } } });
  assert.equal(puts.length, 0, "a plan may name 图片1: the project keeps it");
  assert.deepEqual(plain(page.data.attached.map((m) => m.id)), ["p2"]);
  await page.detach({ currentTarget: { dataset: { id: "p2" } } });
  assert.deepEqual(plain(puts), [["p1"]], "uploaded for this draft: it leaves the project");
  page.onUnload();
});

test("a project reload keeps the draft's attachments and which ones are fresh; a switch drops the draft", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const rows = { s1: ["p1", "p2"], s2: [] };
  h.wx.request = (o) => {
    const id = o.url.split("/agent/sessions/")[1];
    o.success({ statusCode: 200, data: { id, version: 3, data: { title: id, skill: "general", assets: rows[id] }, assets: rows[id].map((a) => ({ id: a, data: { type: "image/png", url: "/" + a + ".png" } })) } });
  };
  page.setData({ session: { id: "s1", version: 1, data: { assets: ["p1", "p2"] }, assets: [] }, attached: [{ id: "p2", fresh: true }, { id: "p1" }], editing: "c9" });
  await page.showSession("s1");
  assert.deepEqual(plain(page.data.attached.map((m) => [m.id, !!m.fresh, m.label])), [["p2", true, "图片2"], ["p1", false, "图片1"]]);
  assert.equal(page.data.editing, "c9");
  await page.showSession("s2");
  assert.equal(page.data.attached.length, 0);
  assert.equal(page.data.editing, "");
  page.onUnload();
});
