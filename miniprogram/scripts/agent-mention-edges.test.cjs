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
  page.setData({ materials, attached: materials, sees: true, prompt: "" });
  const type = (value, cursor) => page.input({ detail: { value, cursor } });
  const pick = (index) => page.pickMention({ currentTarget: { dataset: { id: materials[index].id } } });
  return { h, page, toasts, type, pick, materials };
}

test("the @ is found without a caret from the composer, or with a wrong one", () => {
  const { page, type, pick } = setup();
  page.setData({ prompt: "参考和背景" });
  type("参考@和背景"); // no caret reported
  assert.equal(page.data.mentionOpen, true);
  pick(1);
  assert.equal(page.data.prompt, "参考@图片2 和背景");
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

test("changes to draft text do not add or remove uploaded files", () => {
  const { page, type, pick } = setup();
  type("@", 1);
  pick(0);
  page.quick({ currentTarget: { dataset: { value: "缩短到 10 秒" } } });
  assert.deepEqual(plain(page.data.attached.map((a) => a.id)), ["p1", "p2"]);
  page.retry({ currentTarget: { dataset: { id: "gone", prompt: "按@图片2 改" } } });
  assert.deepEqual(plain(page.data.attached.map((a) => a.id)), ["p1", "p2"]);
});

test("only this turn's attachments go to chat, including when references are pasted", async () => {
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
  for (const prompt of ["用@图片1", "用＠图片 1", "用@图片20", "用@图片１", "用@图片一", "用@图1"]) {
    page.setData({ prompt, attached: [materials[1]] });
    await page.send();
    assert.equal(sent.length, 0);
    assert.equal(page.data.prompt, prompt);
  }
  page.setData({ prompt: "用@图片2 换个背景" });
  await page.send();
  assert.deepEqual(plain(sent[0].assets), ["p2"]);
  assert.equal(page.data.attached.length, 0);
  page.onUnload();
});

test("a full attachment row still cannot include a historical tenth file", () => {
  const list = Array.from({ length: 10 }, (_, i) => pic("p" + i));
  const { page, type, pick, materials } = setup(list);
  page.setData({ attached: materials.slice(0, 9) });
  page.setData({ prompt: "" });
  type("@", 1);
  pick(9);
  assert.equal(page.data.prompt, "@");
  assert.equal(page.data.attached.length, 9);
  type("@@", 2);
  pick(8);
  assert.equal(page.data.prompt, "@@图片9 ");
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

  // 替换 an attachment from an earlier message: the project appends the new file but its draft slot stays the same.
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 1 });
  h.wx.chooseMedia = async () => ({ tempFiles: [{ tempFilePath: "n.jpg", size: 1 }] });
  h.api.upload = async () => ({ id: "n1", data: { type: "image/jpeg", url: "/m/n1.jpg" } });
  page.setData({ prompt: "把@图片1 换成夜景，@图片10 不动" });
  page.attachAction({ currentTarget: { dataset: { id: "p1" } } });
  for (let i = 0; i < 10; i++) await new Promise(setImmediate);
  assert.deepEqual(plain(page.data.materials.map((m) => m.label)), ["图片1", "图片2", "图片3"]);
  assert.equal(page.data.prompt, "把@图片1 换成夜景，@图片10 不动");
  assert.equal(page.data.attached[0].projectLabel,"图片3");
  page.onUnload();
});

test("the picker, count and inline thumbnails all use the same current attachment list", () => {
  const wxml = require("node:fs").readFileSync("pages/agent/index.wxml", "utf8");
  assert.ok(wxml.includes('src="../../utils/mention-picker.wxml"'));
  const picker = require("node:fs").readFileSync("utils/mention-picker.wxml", "utf8");
  assert.match(picker, /\{\{mentionItems.length\}\}/);
  assert.match(picker, /wx:for="\{\{mentionItems\}\}"[^>]+data-id="\{\{item.id\}\}"[^>]+bindtap="pickMention"/);
  const { h, page, materials, type, pick } = setup(Array.from({ length: 60 }, (_, i) => pic("p" + (i + 1))));
  const attached = [materials[59]];
  page.setData({ attached });
  type("@");
  assert.deepEqual(plain(page.data.mentionItems), [{id:"p60",label:"图片60",url:"/m/p60.png"}]);
  pick(59);
  assert.equal(page.data.prompt, "@图片60 ");
  const delta = h.service("../utils/prompt-delta");
  const ops = delta.toDelta(page.data.prompt + "@图片1", attached);
  assert.equal(ops[0].insert.image, "/m/p60.png");
  assert.equal(ops[1].insert, " @图片1\n");
  assert.equal(delta.fromDelta(ops, attached), "@图片60 @图片1");
});

test("video and audio mentions use only the current attachments", () => {
  const { page, type, pick, materials } = setup([
    { id: "old", isVideo: true }, { id: "v", isVideo: true }, { id: "a", isAudio: true },
  ]);
  page.setData({ attached: materials.slice(1) });
  type("@"); pick(1);
  type(page.data.prompt + "＠"); pick(2);
  assert.equal(page.data.prompt, "@视频2 @音频1 ");
  type(page.data.prompt + "@");
  page.setData({ attached: [materials[2]] });
  pick(1);
  assert.equal(page.data.prompt, "@视频2 @音频1 @");
});
