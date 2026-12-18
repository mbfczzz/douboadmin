const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// Only current attachments can be mentioned. They keep their project numbers.
const plain = (v) => JSON.parse(JSON.stringify(v));
const files = [
  { id: "p1", isImage: true, data: { type: "image/png", url: "/m/1.png" } },
  { id: "v1", isImage: false, data: { type: "video/mp4", url: "/m/v.mp4", thumbnailUrl: "/m/v.jpg" } },
  { id: "p2", isImage: true, data: { type: "image/jpeg", url: "/m/2.jpg" } },
];

function setup(sees = true) {
  const h = harness();
  const page = h.page("agent");
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  const materials = h.service("../pages/agent/materials").materialLabels(files);
  page.setData({ materials, attached: [materials[2], materials[1]], sees, prompt: "这个" });
  const type = (value, cursor = value.length) => page.input({ detail: { value, cursor } });
  const pick = (index) => page.pickMention({ currentTarget: { dataset: { id: materials[index].id } } });
  return { page, toasts, type, pick };
}

test("typing @ lists only current attachments and keeps their existing numbers", () => {
  const { page, type, pick } = setup();
  let closed = 0;
  page.selectComponent = (id) => (id === "#composer" ? { close: () => closed++ } : null);
  type("这个@");
  assert.equal(page.data.mentionOpen, true);
  assert.equal(closed, 1, "the keyboard closes before the list is tapped");
  pick(2);
  assert.equal(page.data.prompt, "这个@图片2 ", "the composer shows it as the picture");
  assert.equal(page.data.mentionOpen, false);
  assert.deepEqual(plain(page.data.attached.map((a) => a.id)), ["p2", "v1"]);
  // In the middle, with a full-width ＠: the rest stays, the @ is standard; no second copy attached.
  page.setData({ prompt: "参考和背景" });
  type("参考＠和背景", 3);
  pick(2);
  assert.equal(page.data.prompt, "参考@图片2 和背景");
  assert.equal(page.data.attached.length, 2);
  // Both types retain their own numbering.
  type(page.data.prompt + "@");
  pick(1);
  assert.match(page.data.prompt, /@视频1 $/);
  assert.equal(page.data.attached.length, 2);
});

test("a stale history pick cannot add a file and a new turn starts empty", () => {
  const { page, type, pick, toasts } = setup();
  type("这个@");
  pick(0);
  assert.equal(page.data.prompt, "这个@");
  assert.deepEqual(plain(page.data.attached.map((a) => a.id)), ["p2", "v1"]);
  page.setData({ attached: [], prompt: "" });
  type("@");
  assert.equal(page.data.mentionOpen, false);
  assert.equal(toasts.pop(), "请先添加素材");
});

test("no list for a pasted or kept @, none without materials, and a stale pick changes nothing", () => {
  const { page, toasts, type, pick } = setup();
  type("这个@图片");
  assert.equal(page.data.mentionOpen, false, "pasted along with other text");
  type("这个@图");
  assert.equal(page.data.mentionOpen, false, "deleting back to an @");
  page.setData({ prompt: "这个后面" });
  type("这个@后面", 3);
  page.closeMention({});
  assert.equal(page.data.mentionOpen, false);
  assert.equal(page.data.prompt, "这个@后面", "the @ stays as typed");
  page.setData({ prompt: "这个" });
  type("这个@");
  page.closeMention({});
  pick(2);
  assert.equal(page.data.prompt, "这个@", "closed: the @ stays as typed");
  type("这个@@");
  page.setData({ prompt: "改了" });
  pick(2);
  assert.equal(page.data.prompt, "改了", "typed on meanwhile");
  page.setData({ prompt: "x", limit: 4 });
  type("x@");
  pick(2);
  assert.equal(page.data.prompt, "x@");
  assert.equal(toasts.pop(), "引用后超出字数限制");
  page.setData({ materials: [], attached: [], prompt: "" });
  type("@");
  assert.equal(page.data.mentionOpen, false);
  assert.equal(toasts.pop(), "请先添加素材");
});

test("a model that cannot read a current picture cannot submit it by name alone", async () => {
  const h = harness();
  await h.api.signIn();
  const chat = h.page("agent");
  const sent = [];
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data, statusCode = 200) => o.success({ statusCode, data });
    if (path === "/config") return ok({ models: [{ id: "ds", name: "DeepSeek", kind: "chat", referenceTypes: [] }] });
    if (path === "/jobs/quote") return ok({ units: 5, billingEnabled: true, sufficient: true, availableUnits: 100, perToken: true });
    if (path === "/jobs" && o.method === "POST") return sent.push(o.data), ok({ id: "c1", status: "succeeded", result: "好", input: o.data }, 202);
    return ok({ items: [], total: 0 });
  };
  const labelled = h.service("../pages/agent/materials").materialLabels(files);
  chat.setData({ session: { id: "s1", version: 1, data: { title: "店", skill: "store", assets: [] }, assets: [] }, materials: labelled, model: "ds", prompt: "按@图片1 写", attached: [labelled[0]] });
  await chat.send();
  assert.equal(sent.length, 0);
  assert.equal(chat.data.prompt, "按@图片1 写");
  chat.onUnload();
});

test("removing a picture uploaded for the draft moves the later @ up a number", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  h.wx.request = (o) => {
    if (o.method === "PUT") return o.success({ statusCode: 200, data: { id: "s1", version: 2, data: { title: "店", skill: "store", assets: o.data.assets } } });
    o.success({ statusCode: 200, data: { items: [], total: 0 } });
  };
  const pic = (id) => ({ id, isImage: true, data: { type: "image/png", url: "/m/" + id + ".png" } });
  const labelled = h.service("../pages/agent/materials").materialLabels([pic("a"), pic("b"), pic("c"), files[1]]);
  page.setData({ session: { id: "s1", version: 1, data: { title: "店", skill: "store", assets: ["a", "b", "c", "v1"] }, assets: [] }, materials: labelled });
  page.setData({ attached: labelled.slice(1, 3).map((m) => ({ ...m, fresh: true })), prompt: "@图片3 换成@图片2 的背景，配@图片10 和@视频1" });
  await page.detach({ currentTarget: { dataset: { id: "b" } } });
  assert.equal(page.data.prompt, "@图片1 换成 的背景，配@图片10 和@视频1"); // Only one picture remains in this message.
  assert.deepEqual(plain(page.data.attached.map((m) => [m.id, m.label])), [["c", "图片1"]]);
  page.onUnload();
});
