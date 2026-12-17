const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");

// The Android app (微信多端应用) runs the same code; services/platform tells
// it apart. The mini-program (and these tests by default) never takes the
// app's branches.
// The app as it reports itself (wx.getAppBaseInfo().host.env), before any module loads.
function app() {
  const h = harness();
  h.wx.getAppBaseInfo = () => ({ host: { env: "SAAASDK" } });
  h.wx.previewMedia = (o) => (h.previewed = o);
  return h;
}

test("the mini-program is never taken for the app", () => {
  const { inApp, clientSource } = harness().service("platform");
  assert.equal(inApp(), false);
  assert.equal(clientSource(), "miniprogram");
});

test("the app signs in with a phone code or password, never wx.login", async () => {
  const h = app();
  const sent = [];
  h.wx.login = () => { throw new Error("wx.login in the app"); };
  h.service("transport").publicRequest = async (path, method, body) => {
    sent.push([path, body]);
    return path === "/auth/phone/code" ? { challenge: "c".repeat(32), resendIn: 60 } : { token: "t".repeat(20), userId: "u1", expiresIn: 86400, provider: "phone" };
  };
  const session = h.service("session");
  await session.sendPhoneCode("13800000000");
  await session.signIn("phone", undefined, { phone: "13800000000", code: "123456", challenge: "c".repeat(32) }).catch(() => undefined);
  assert.equal(sent[0][1].source, "app");
  assert.equal(sent[1][0], "/auth/phone/login");
  assert.equal(sent[1][1].source, "app");
  assert.equal(sent[1][1].wechatCode, undefined);
  await assert.rejects(session.signIn("wechat"), /手机验证码或密码/);
});

test("the app picks files from the phone and refuses other kinds", async () => {
  const h = app();
  // As documented: success / fail callbacks.
  h.wx.miniapp = { chooseFile: (o) => o.success({ tempFiles: [{ path: "wxfile://a.mp3", name: "录音.MP3", size: 10 }] }) };
  const { chooseFile } = h.service("platform");
  assert.equal((await chooseFile({ extension: ["mp3", "wav"] })).tempFiles[0].name, "录音.MP3");
  await assert.rejects(chooseFile({ extension: ["jpg"] }), /请选择 JPG 文件/);
  const mp = harness();
  mp.wx.chooseMessageFile = async (o) => (assert.equal(o.type, "file"), { tempFiles: [{ path: "p", name: "x.jpg", size: 1 }] });
  assert.equal((await mp.service("platform").chooseFile({ extension: ["jpg"] })).tempFiles[0].path, "p");
});

test("the app does not offer recharge or the mini-program's video plugin page", () => {
  const h = app();
  const info = { paymentReady: true, pricing: { ready: true }, paymentChannel: "wechat_virtual", settings: { rechargeEnabled: true }, iosPayment: true };
  h.wx.getDeviceInfo = () => ({ platform: "android" });
  h.wx.requestVirtualPayment = () => {};
  assert.equal(h.service("payment").canRecharge(info), false);
  const mp = harness();
  mp.wx.getDeviceInfo = () => ({ platform: "android" });
  mp.wx.requestVirtualPayment = () => {};
  assert.equal(mp.service("payment").canRecharge(info), true, "the mini-program recharges as before");
  const opened = [];
  h.wx.navigateTo = (o) => opened.push(o.url);
  assert.equal(h.service("../utils/play-video").playVideo({}, "https://cdn/v.mp4"), true);
  assert.deepEqual(opened, [], "no plugin page in the app");
  assert.equal(h.previewed.sources[0].type, "video");
});

test("WeChat-only buttons are shown only outside the app", () => {
  const read = (p) => fs.readFileSync(p, "utf8");
  assert.match(read("pages/login/index.wxml"), /wx:if="\{\{!app\}\}" class="legal-link divided" bindtap="privacy"/);
  assert.match(read("pages/share/index.wxml"), /wx:if="\{\{!app\}\}" class="biz-action" open-type="share"/);
  assert.match(read("pages/library/index.wxml"), /wx:if="\{\{!app\}\}" class="support-wechat" open-type="contact"/);
  assert.match(read("pages/profile/index.wxml"), /open-type="\{\{app\?'':'chooseAvatar'\}\}"/);
  assert.match(read("pages/preferences/index.wxml"), /wx:if="\{\{!app\}\}" class="biz-card"/);
  // The app's video preview stays inside an app-only block.
  assert.match(read("utils/play-video.ts"), /\/\/ #if NATIVE\n\s*wx\.previewMedia/);
});

test("the app's way into activation is the phone-code login, after the agreement", async () => {
  const h = app();
  const page = h.page("activate");
  assert.equal(page.data.app, true);
  const opened = [];
  h.wx.navigateTo = (o) => opened.push(o.url);
  page.setData({ legalAgreed: false });
  page.phoneEntry();
  assert.deepEqual(opened, [], "the agreement first");
  page.setData({ legalAgreed: true });
  page.phoneEntry();
  assert.deepEqual(opened, ["/pages/login/index?sms=1"]);
  const wxml = fs.readFileSync("pages/activate/index.wxml", "utf8");
  assert.match(wxml, /wx:if="\{\{app&&legalAgreed\}\}" class="biz-action" disabled="\{\{busy\|\|loading\}\}" bindtap="phoneEntry"/);
  assert.match(wxml, /wx:if="\{\{!app\}\}" class="legal-link divided" bindtap="privacy"/);
});

test("the app records without WeChat's microphone scope (Android asks itself)", async () => {
  const h = app();
  h.wx.getSetting = () => { throw new Error("scope check in the app"); };
  h.wx.authorize = () => { throw new Error("authorize in the app"); };
  const mic = h.service("microphone");
  mic.primeMicrophone();
  assert.equal(await mic.microphoneAllowed(), "yes");
});

test("the app pays only its own orders and never counts its visits as the mini-program's", async () => {
  const orders = fs.readFileSync("pages/orders/index.wxml", "utf8");
  // The app pays only its own (APP 支付) orders; a mini-program order points back to the mini-program.
  assert.match(orders, /wx:if="\{\{item\.data\.status==='created'&&app!==\(item\.data\.channel==='wechat_app'\)\}\}" class="biz-note">\{\{app\?'这笔订单在微信小程序/);
  assert.match(orders, /wx:elif="\{\{item\.awaiting&&\(!app\|\|item\.data\.channel==='wechat_app'\)\}\}"/);
  for (const [h, client] of [[app(), "app"], [harness(), undefined]]) {
    const sent = [];
    h.wx.request = (o) => sent.push(o.data);
    h.wx.getDeviceInfo = () => ({ platform: "android" });
    h.storage.set("analytics-consent", true);
    h.service("analytics").resumeVisit(1001);
    h.service("analytics").trackVisit({ route: "pages/mine/index" });
    assert.equal(sent[0]?.client, client);
  }
});

test("the app names the phone's files where the mini-program names WeChat chats", () => {
  const { wording } = app().service("platform");
  assert.equal(wording("从微信聊天中选择", "从手机文件中选择"), "从手机文件中选择");
  assert.equal(harness().service("platform").wording("从微信聊天中选择", "从手机文件中选择"), "从微信聊天中选择");
});

// Every WeChat-only button capability in the markup is off in the app: shown
// only when !app, or behind a flag the app sets false (phoneReady), or an
// open-type that is empty in the app.
test("no WeChat-only button capability is reachable in the app", () => {
  const files = [];
  const walk = (d) => {
    for (const e of fs.readdirSync(d, { withFileTypes: true })) {
      if (["node_modules", "miniprogram_npm", "scripts"].includes(e.name)) continue;
      const p = d + "/" + e.name;
      if (e.isDirectory()) walk(p);
      else if (p.endsWith(".wxml")) files.push(p);
    }
  };
  walk(".");
  const wechatOnly = /open-type="(getPhoneNumber|share|contact|chooseAvatar|launchApp|openSetting|feedback|getRealtimePhoneNumber|agreePrivacyAuthorization)"/;
  const bad = [];
  for (const f of files) {
    const text = fs.readFileSync(f, "utf8");
    for (const m of text.matchAll(/<button\b[^>]*>/g)) {
      const tag = m[0];
      if (!wechatOnly.test(tag)) continue;
      const guarded = /wx:(?:el)?if="\{\{[^}]*(!app|phoneReady)[^}]*\}\}"/.test(tag);
      if (!guarded) bad.push(f + ": " + tag.slice(0, 90));
    }
  }
  assert.deepEqual(bad, []);
});
