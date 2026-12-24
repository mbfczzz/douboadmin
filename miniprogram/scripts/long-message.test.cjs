const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// A toast shows two short lines and cuts the rest with "…" (「…Sd 2.0 fast
// 特价2 最长只能…」): a longer message is shown whole in a dialog.
const LONG = "参考视频3 时长 16.7 秒，Sd 2.0 fast 特价2 最长只能参考 15 秒，请剪短后再提交";

function said(h) {
  const out = { toasts: [], modals: [] };
  h.wx.showToast = (o) => out.toasts.push(o.title);
  h.wx.showModal = async (o) => (out.modals.push(o), { confirm: true });
  return out;
}

const settle = () => new Promise((r) => setTimeout(r, 5)); // the dialog read and closed

test("a short message is a toast; a long one is read whole in a dialog", async () => {
  const h = harness(), seen = said(h);
  h.api.error(new Error("请先选择可用模型"));
  h.api.error(new Error("此模型最多支持 3 个参考视频"));
  assert.deepEqual(seen.toasts, ["请先选择可用模型", "此模型最多支持 3 个参考视频"]);
  h.api.error(new Error(LONG));
  await settle();
  h.api.error(new Error("密码必须为8位，仅限英文字母和数字，且同时包含大写和小写字母"));
  assert.equal(seen.toasts.length, 2);
  assert.deepEqual(seen.modals.map((m) => [m.title, m.content, m.confirmText, m.showCancel]), [
    ["提示", LONG, "知道了", false],
    ["提示", "密码必须为8位，仅限英文字母和数字，且同时包含大写和小写字母", "知道了", false],
  ]);
});

test("the page's own dialog shows it, but never closes a confirm waiting there", async () => {
  const h = harness(), seen = said(h);
  const dialog = h.component("components/ui-dialog");
  h.pages.push({ selectComponent: (id) => (id === "#ui-dialog" ? dialog : null) });
  h.api.error(new Error(LONG));
  assert.deepEqual([dialog.data.visible, dialog.data.title, dialog.data.content, dialog.data.showCancel], [true, "提示", LONG, false]);
  dialog.opened = 0; // read, then closed
  dialog.confirm();
  await settle();
  let answered;
  void dialog.open({ title: "确认生成视频", confirmText: "确认生成" }).then((ok) => (answered = ok));
  h.api.error(new Error(LONG)); // e.g. a load failing behind the confirm
  assert.equal(dialog.data.title, "确认生成视频", "the confirm stays");
  assert.equal(answered, undefined);
  assert.equal(seen.modals.length, 1, "the system's dialog shows it on top");
});

// The picked video's length is known before it uploads: one the model
// cannot take is refused then, not after the upload.
test("a reference video longer than the model takes is refused before it uploads", async () => {
  const h = harness(), page = h.page("create"), seen = said(h);
  const model = { id: "sd", name: "Sd 2.0 fast 特价2", kind: "video", resolutions: ["720p"], ratios: ["9:16"], durations: [5], modes: ["t2v", "omni_ref"], referenceTypes: ["image", "video"], referenceRules: { omni_ref: { video: { maxCount: 3, maxSizeMB: 50, maxSeconds: 15 } } } };
  page.setData({ kind: "video" });
  h.api.request = async () => ({ models: [model] });
  await page.loadModels();
  let uploads = 0;
  h.api.chooseReferenceFile = async () => ({ path: "long.mp4", size: 1024, duration: 16.7 });
  h.api.upload = async () => (uploads++, { id: "v", data: { type: "video/mp4", size: 1024, duration: 16.7 } });
  await page.addAsset({ currentTarget: { dataset: { kind: "video" } } });
  assert.equal(uploads, 0);
  assert.equal(page.data.assets.length, 0);
  assert.match(seen.modals[0].content, /参考视频1 时长 16\.7 秒，Sd 2\.0 fast 特价2 最长只能参考 15 秒，请剪短后再提交/);
});

// Two at once (or one repeating): one dialog, the next a toast, never a pile.
test("one long message is read at a time; another meanwhile is a toast", async () => {
  const h = harness(), toasts = [], modals = [];
  let close;
  h.wx.showToast = (o) => toasts.push(o.title);
  h.wx.showModal = (o) => (modals.push(o.content), new Promise((done) => (close = () => done({ confirm: true }))));
  h.api.error(new Error(LONG));
  h.api.error(new Error(LONG + "（第二条）"));
  assert.deepEqual([modals.length, toasts.length], [1, 1]);
  close();
  await settle();
  h.api.error(new Error(LONG));
  assert.equal(modals.length, 2, "read: the next one shows whole again");
});

// A tab switch leaves one open on a hidden page: the next page's still shows.
test("a message left open on a page hidden by a tab switch does not hold back the next page's", async () => {
  const h = harness(), seen = said(h);
  const first = h.component("components/ui-dialog");
  h.pages.push({ selectComponent: (id) => (id === "#ui-dialog" ? first : null) });
  h.api.error(new Error(LONG));
  assert.equal(first.data.visible, true);
  const second = harness().component("components/ui-dialog");
  h.pages.push({ selectComponent: (id) => (id === "#ui-dialog" ? second : null) }); // another tab
  h.api.error(new Error(LONG + "（另一页）"));
  assert.deepEqual([second.data.visible, second.data.content, seen.toasts.length], [true, LONG + "（另一页）", 0]);
  h.api.error(new Error(LONG)); // the same page again, its dialog open: a toast
  assert.equal(seen.toasts.length, 1);
  await settle();
});
