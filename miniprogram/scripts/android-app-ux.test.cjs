const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");

function app() {
  const h = harness();
  h.wx.getAppBaseInfo = () => ({ host: { env: "SAAASDK" } });
  return h;
}
const signedIn = (h) => h.storage.set("douboSession", { token: "t".repeat(20), userId: "u1", provider: "phone", expiresAt: Date.now() + 3600000 });

test("the app reminds of notifications newer than the last look, the mini-program never", async () => {
  const h = app();
  signedIn(h);
  let unread = 2;
  const shown = [];
  h.wx.request = (o) => o.success({ statusCode: 200, data: { unread, items: [] }, header: {} });
  h.wx.showModal = (o) => shown.push(o);
  const { remindInApp } = h.service("app-reminders");
  await remindInApp();
  assert.equal(shown.length, 0, "the first look only notes the count");
  await remindInApp();
  assert.equal(shown.length, 0);
  unread = 3;
  await remindInApp();
  assert.equal(shown.length, 1);
  assert.match(shown[0].content, /1 条新消息/);
  const opened = [];
  h.wx.navigateTo = (o) => opened.push(o.url);
  shown[0].success({ confirm: true });
  assert.deepEqual(opened, ["/pages/notifications/index"]);
  // Another account starts from its own count, not this one's.
  h.storage.set("douboSession", { token: "u".repeat(20), userId: "u2", provider: "phone", expiresAt: Date.now() + 3600000 });
  unread = 9;
  await remindInApp();
  assert.equal(shown.length, 1);

  const mp = harness();
  signedIn(mp);
  mp.wx.request = () => assert.fail("the mini-program asked");
  await mp.service("app-reminders").remindInApp();
});

test("the app opens the phone's permission settings", () => {
  const h = app();
  const opened = [];
  h.wx.openAppAuthorizeSetting = () => opened.push("app");
  h.wx.openSetting = () => opened.push("mp");
  h.service("platform").openPermissionSettings();
  const mp = harness();
  mp.wx.openSetting = () => opened.push("mp");
  mp.service("platform").openPermissionSettings();
  assert.deepEqual(opened, ["app", "mp"]);
});

test("the app never blames WeChat's privacy guide for the microphone", () => {
  const h = app();
  const shown = [];
  h.wx.showModal = (o) => shown.push(o);
  assert.notEqual(h.service("microphone").microphoneFailed("privacy agreement scope is not declared"), "privacy");
  assert.equal(shown.some((o) => /隐私保护指引/.test(o.content)), false);
  const mp = harness();
  mp.wx.showModal = () => undefined;
  assert.equal(mp.service("microphone").microphoneFailed("scope is not declared"), "privacy");
});

test("the app's activation opens on the invite code; an unread scan falls back to it", async () => {
  const h = app();
  const page = h.page("activate");
  assert.equal(page.data.codeMode, true);
  page.setData({ logged: true, busy: false, loading: false, codeMode: false });
  h.wx.scanCode = async () => { throw { errMsg: "scanCode:fail" }; };
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  await page.scan();
  assert.equal(page.data.codeMode, true);
  assert.match(toasts[0], /二维码未识别/);
  assert.equal(harness().page("activate").data.codeMode, false);
});

test("the app's share copies the link; the filing row is the mini-program's", () => {
  const share = fs.readFileSync("pages/share/index.wxml", "utf8");
  assert.match(share, /wx:if="\{\{!app\}\}" class="biz-action" open-type="share"/);
  assert.match(share, /wx:elif="\{\{share\.publicDomainConfigured\}\}" class="biz-action" bindtap="copy">复制分享链接/);
  assert.match(fs.readFileSync("pages/preferences/index.wxml", "utf8"), /wx:if="\{\{!app\}\}" class="general-row filing-row"/);
});

test("both privacy policies describe the Android app, and only add to it", () => {
  const go = fs.readFileSync("../server/internal/api/legal.go", "utf8");
  const ts = fs.readFileSync("pages/library/legal-documents.ts", "utf8");
  const pick = (s) => s.match(/section\("Android App", "([^"]+)"\)/)?.[1];
  assert.ok(pick(go));
  assert.equal(pick(go), pick(ts));
});
