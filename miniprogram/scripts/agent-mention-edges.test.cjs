const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// @ in the Agent composer where devices and drafts differ: no caret from the
// textarea, text replaced by a starter, a full attachment row, and materials
// removed or replaced while the draft names them.
const plain = (v) => JSON.parse(JSON.stringify(v));
const pic = (id) => ({ id, isImage: true, data: { type: "image/png", url: "/m/" + id + ".png" } });

function setup(list = [pic("p1"), pic("p2")]) {
  const h = harness();
  const page = h.page("agent");
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  const materials = h.service("../pages/agent/materials").materialLabels(list);
  page.setData({ materials, attached: [], sees: true, prompt: "" });
  const type = (value, cursor) => page.input({ detail: { value, cursor } });
  const pick = (index) => page.pickMention({ currentTarget: { dataset: { index } } });
  return { h, page, toasts, type, pick, materials };
}

test("the @ is found without a caret from the textarea, or with a wrong one", () => {
  const { page, type, pick } = setup();
  page.setData({ prompt: "参考和背景" });
  type("参考@和背景"); // no caret reported
  assert.equal(page.data.mentionOpen, true);
  assert.equal(page.data.cursor, -1, "reset, so the pick's caret always applies");
  pick(1);
  assert.equal(page.data.prompt, "参考@图片2 和背景");
  assert.equal(page.data.cursor, "参考@图片2 ".length);
  page.setData({ prompt: "a@b" });
  type("a@@b", 4); // a caret that does not fit: where the text changed
  pick(0);
  assert.equal(page.data.prompt, "a@@图片1 b");
  page.setData({ prompt: "ab" });
  type("a@b", 2);
  pick(0);
  assert.equal(page.data.prompt, "a@图片1 b");
  page.setData({ prompt: "ab", mentionOpen: false });
  type("a@xb");
  assert.equal(page.data.mentionOpen, false, "two characters at once are not a typed @");
});

test("text replaced by a starter or a retry, or sent without its @, leaves the picture behind", async () => {
  const { page, type, pick } = setup();
  type("@", 1);
  pick(0);
  assert.equal(page.data.attached.length, 1);
  page.quick({ currentTarget: { dataset: { value: "缩短到 10 秒" } } });
  assert.deepEqual(plain(page.data.attached), [], "the starter does not name it");
  page.setData({ prompt: "@图片1 和" });
  type("@图片1 和@", 7);
  pick(1);
  assert.deepEqual(plain(page.data.attached.map((a) => a.id)), ["p2"]);
  page.retry({ currentTarget: { dataset: { id: "gone", prompt: "按@图片2 改" } } });
  assert.deepEqual(plain(page.data.attached.map((a) => a.id)), ["p2"], "still named: it stays");
});

test("sending never carries an @-brought picture its text no longer names", async () => {
  const { h, page, materials } = setup();
  await h.api.signIn();
  const sent = [];
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data, statusCode = 200) => o.success({ statusCode, data });
    if (path === "/config") return ok({ models: [{ id: "db", name: "豆包", kind: "chat", referenceTypes: ["image"] }] });
    if (path === "/jobs/quote") return ok({ units: 5, billingEnabled: true, sufficient: true, availableUnits: 100, perToken: true });
    if (path === "/jobs" && o.method === "POST") return sent.push(o.data), ok({ id: "c" + sent.length, status: "succeeded", result: "好", input: o.data }, 202);
    return ok({ items: [], total: 0 });
  };
  page.setData({ session: { id: "s1", version: 1, data: { title: "店", skill: "store", assets: [] }, assets: [] }, model: "db" });
  page.setData({ prompt: "换个背景", attached: [{ ...materials[0], mentioned: true }, materials[1]] });
  await page.send();
  assert.deepEqual(plain(sent[0].assets), ["p2"], "the one attached by hand goes; the unnamed @ one does not");
  page.onUnload();
});

test("a full attachment row says the picture goes by name only", () => {
  const list = Array.from({ length: 10 }, (_, i) => pic("p" + i));
  const { page, toasts, type, pick, materials } = setup(list);
  page.setData({ attached: materials.slice(0, 9) });
  page.setData({ prompt: "" });
  type("@", 1);
  pick(9);
  assert.equal(page.data.prompt, "@图片10 ");
  assert.equal(page.data.attached.length, 9);
  assert.equal(toasts.pop(), "附件已满 9 个，图片10只引用名字");
});

test("removing or replacing a material keeps the draft's @ right and closes a stale list", async () => {
  const { h, page, type } = setup();
  await h.api.signIn();
  h.wx.request = (o) => o.success({ statusCode: 200, data: o.method === "PUT" ? { id: "s1", version: 2, data: { title: "店", skill: "store", assets: o.data.assets } } : { items: [], total: 0 } });
  const all = h.service("../pages/agent/materials").materialLabels([pic("p1"), pic("p2"), pic("p3")]);
  page.setData({ session: { id: "s1", version: 1, data: { title: "店", skill: "store", assets: ["p1", "p2", "p3"] }, assets: [] }, materials: all });
  page.setData({ attached: [all[0], { ...all[1], fresh: true }, { ...all[2], fresh: true }], prompt: "@图片3 配" });
  type("@图片3 配@", 7);
  assert.equal(page.data.mentionOpen, true);
  await page.detach({ currentTarget: { dataset: { id: "p2" } } });
  assert.equal(page.data.prompt, "@图片2 配@");
  assert.equal(page.data.mentionOpen, false, "the list was for the old text");

  // 替换 an attachment from an earlier message: the new file is the next number, and the @ follows it.
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 1 });
  h.wx.chooseMedia = async () => ({ tempFiles: [{ tempFilePath: "n.jpg", size: 1 }] });
  h.api.upload = async () => ({ id: "n1", data: { type: "image/jpeg", url: "/m/n1.jpg" } });
  page.setData({ prompt: "把@图片1 换成夜景，@图片10 不动" });
  page.attachAction({ currentTarget: { dataset: { id: "p1" } } });
  for (let i = 0; i < 10; i++) await new Promise(setImmediate);
  assert.deepEqual(plain(page.data.materials.map((m) => m.label)), ["图片1", "图片2", "图片3"]);
  assert.equal(page.data.prompt, "把@图片3 换成夜景，@图片10 不动");
  page.onUnload();
});
