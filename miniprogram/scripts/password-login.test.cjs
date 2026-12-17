const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");

// 密码登录 is one of 其他登录方式; 手机号授权 / 验证码 stay the default.
test("password login sends the phone and password with the WeChat code", async () => {
  const h = harness();
  const requests = [];
  h.wx.login = async () => ({ code: "wx-code" });
  h.wx.request = (o) => {
    requests.push([new URL(o.url).pathname, o.data]);
    o.success({ statusCode: 200, data: { token: "t", userId: "user-a", expiresIn: 86400, provider: "password" } });
  };
  const page = h.page("login");
  page.setData({ legalAgreed: true });
  page.finish = async () => { page.finished = true; };
  assert.equal(page.data.passwordOpen, false, "not the default");
  page.otherPhone();
  page.openPassword();
  assert.deepEqual([page.data.passwordOpen, page.data.smsOpen], [true, false], "one form at a time");
  page.smsPhoneInput({ detail: { value: "13800138000" } });
  page.passwordInput({ detail: { value: "Abc12345" } });
  await page.passwordLogin();
  assert.deepEqual(requests.map(([p, d]) => [p, { ...d }]), [["/api/auth/password/login", { phone: "13800138000", password: "Abc12345", source: "miniprogram", wechatCode: "wx-code" }]]);
  assert.equal(h.storage.get("douboSession").userId, "user-a");
  assert.equal(page.data.password, "", "not kept on the page");
  assert.equal(page.finished, true);
  page.closeSms();
  assert.deepEqual([page.data.passwordOpen, page.data.smsOpen], [false, false]);
});

test("password login checks consent and input, and shows the server's answer", async () => {
  const h = harness();
  const toasts = [], requests = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  h.wx.login = async () => ({ code: "wx-code" });
  h.wx.request = (o) => (requests.push(o.data), o.success({ statusCode: 401, data: { error: "手机号或密码不正确" } }));
  const page = h.page("login");
  page.openPassword();
  page.smsPhoneInput({ detail: { value: "13800138000" } });
  page.passwordInput({ detail: { value: "Abc12345" } });
  await page.passwordLogin();
  assert.equal(requests.length, 0, "not before agreeing to the terms");
  page.setData({ legalAgreed: true });
  page.smsPhoneInput({ detail: { value: "123" } });
  await page.passwordLogin();
  page.smsPhoneInput({ detail: { value: "13800138000" } });
  page.passwordInput({ detail: { value: "" } });
  await page.passwordLogin();
  page.passwordInput({ detail: { value: "Abc12345" } });
  await page.passwordLogin();
  assert.equal(requests.length, 1);
  assert.deepEqual(toasts.slice(-3), ["请输入正确的手机号", "请输入密码", "手机号或密码不正确"]);
  assert.equal(h.storage.get("douboSession"), undefined);
  const wxml = fs.readFileSync("pages/login/index.wxml", "utf8");
  assert.match(wxml, /bindtap="openPassword"><view class="method-icon"><t-icon name="lock-on" size="22" \/><\/view><text>密码登录<\/text><\/button>/);
  assert.match(wxml, /<input class="sms-input" password maxlength="32"/);
});

// 设置 › 登录密码: set once signed in; 修改 also takes a code to the verified phone.
async function settings(set) {
  const h = harness({ setInterval: () => 1, clearInterval() {} }), sent = [], codes = [];
  await h.api.signIn();
  h.api.request = async (path, method, data) => {
    if (path === "/me/password/code") return codes.push(method), { resendIn: 60 };
    if (path === "/me/password" && set === "old server") throw new Error("请求失败");
    if (path === "/me/password") return method === "PUT" ? (sent.push({ ...data }), { ok: true }) : { set, phone: "138****8000" };
    if (path === "/preferences") return { id: "u", version: 1, data: { inAppNotifications: true, autoplay: true, analytics: false } };
    return {};
  };
  const page = h.page("preferences");
  await page.load();
  return { h, page, sent, codes };
}

test("设置 sets the first password with the session alone", async () => {
  const { page, sent, codes } = await settings(false);
  assert.equal(page.data.passwordSet, false);
  page.togglePassword();
  assert.equal(page.data.passwordOpen, true);
  page.newPasswordInput({ detail: { value: "Abc12345" } });
  page.passwordAgainInput({ detail: { value: "Abc12345" } });
  await page.savePassword();
  assert.deepEqual(sent, [{ password: "Abc12345" }]);
  assert.equal(codes.length, 0);
  assert.deepEqual([page.data.passwordSet, page.data.passwordOpen, page.data.newPassword, page.data.passwordAgain], [true, false, "", ""]);
  const wxml = fs.readFileSync("pages/preferences/index.wxml", "utf8");
  assert.match(wxml, /<view wx:if="\{\{passwordSet\}\}" class="password-code"/, "the code row only for 修改");
});

test("修改密码 asks for the code texted to the verified phone", async () => {
  const { h, page, sent, codes } = await settings(true);
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  assert.deepEqual([page.data.passwordSet, page.data.passwordPhone], [true, "138****8000"]);
  page.togglePassword();
  page.newPasswordInput({ detail: { value: "Newpas99" } });
  page.passwordAgainInput({ detail: { value: "Newpas99" } });
  await page.savePassword();
  assert.equal(sent.length, 0);
  assert.equal(toasts.at(-1), "请输入 6 位验证码");
  await page.sendPasswordCode();
  assert.deepEqual(codes, ["POST"]);
  assert.equal(page.data.smsWait, 60);
  await page.sendPasswordCode();
  assert.equal(codes.length, 1, "not again during the countdown");
  page.passwordCodeInput({ detail: { value: " 123456 " } });
  await page.savePassword();
  assert.deepEqual(sent, [{ password: "Newpas99", code: "123456" }]);
  assert.equal(toasts.at(-1), "密码已修改");
  assert.deepEqual([page.data.passwordOpen, page.data.passwordCode], [false, ""]);
});

test("设置 checks the password rule and the repeat before saving", async () => {
  const { h, page, sent } = await settings(false);
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  h.wx.showModal = async (o) => (toasts.push(o.content), { confirm: true }); // a long one, read whole
  const save = async (a, b) => {
    page.newPasswordInput({ detail: { value: a } });
    page.passwordAgainInput({ detail: { value: b } });
    await page.savePassword();
  };
  for (const weak of ["Abc1234", "abc12345", "ABC12345", "Abc 1234", "Abc1234!", "Abc123456", "密码Abc12"]) await save(weak, weak);
  await save("Abc12345", "Abc12346");
  assert.equal(sent.length, 0);
  assert.equal(toasts.filter((t) => t === "密码必须为8位，仅限英文字母和数字，且同时包含大写和小写字母").length, 7);
  assert.equal(toasts.at(-1), "两次输入的密码不一致");
});

test("设置 still loads when the password state cannot be read", async () => {
  const { page } = await settings("old server");
  assert.ok(page.data.row, "the rest of 设置 is there");
  assert.equal(page.data.loadError, "");
  assert.equal(page.data.passwordReady, false, "the row is hidden");
  assert.equal((await settings(false)).page.data.passwordReady, true);
});

test("设置 showing 未设置 from an older read learns a password exists and asks for the code", async () => {
  const { h, page } = await settings(false);
  const { RequestError } = h.service("errors");
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  h.api.request = async () => { throw new RequestError(428, "修改密码需要验证手机号，请先获取验证码"); };
  page.togglePassword();
  page.newPasswordInput({ detail: { value: "Abc12345" } });
  page.passwordAgainInput({ detail: { value: "Abc12345" } });
  await page.savePassword();
  assert.equal(page.data.passwordSet, true, "the code field shows");
  assert.equal(toasts.at(-1), "修改密码需要验证手机号，请先获取验证码");
  // A save moves the page on: a read started before it cannot undo 已设置.
  const fresh = await settings(false);
  const before = fresh.page.revision;
  fresh.page.togglePassword();
  fresh.page.newPasswordInput({ detail: { value: "Abc12345" } });
  fresh.page.passwordAgainInput({ detail: { value: "Abc12345" } });
  await fresh.page.savePassword();
  assert.ok(fresh.page.revision > before);
});

// 其他登录方式 offers the two ways in that are not on screen (密码登录 needs
// no WeChat login); the heading says which way in is on screen.
test("其他登录方式 shows the other two ways in, 密码登录 even without WeChat login", () => {
  const wxml = fs.readFileSync("pages/login/index.wxml", "utf8");
  const other = wxml.slice(wxml.indexOf('class="login-other"'), wxml.indexOf('class="login-foot"'));
  const method = (when, tap, icon, label) => new RegExp(`<button wx:if="\\{\\{${when}\\}\\}" class="login-method"[^>]*bindtap="${tap}"><view class="method-icon"><t-icon name="${icon}" size="22" /></view><text>${label}</text></button>`);
  assert.match(wxml, /<view wx:if="\{\{wechatReady\|\|app\|\|!passwordOpen\}\}" class="login-other">/); // app: the Android app (phone code / password)
  assert.match(other, method("wechatReady&&\\(smsOpen\\|\\|passwordOpen\\)", "closeSms", "logo-wechat-stroke", "\\{\\{phoneReady\\?'手机号授权':'微信登录'\\}\\}"));
  assert.match(other, method("\\(wechatReady\\|\\|app\\)&&!smsOpen", "otherPhone", "mobile", "验证码登录"));
  assert.match(other, method("!passwordOpen", "openPassword", "lock-on", "密码登录"));
  assert.match(wxml, /\{\{smsOpen\?'验证码登录':passwordOpen\?'密码登录':heading\}\}/);
  // It works only after 手机号授权 / 验证码 and a password set in 设置: the page says so.
  assert.match(wxml, /<view wx:if="\{\{passwordOpen\}\}" class="login-description"><text>先用手机号授权或验证码登录<\/text><text>在「我的 › 设置」中设置密码后可用<\/text><\/view>/);
  assert.match(fs.readFileSync("pages/preferences/index.wxml", "utf8"), /在登录页的「其他登录方式」里选「密码登录」/);
  // The agreement and its links stay together at the foot.
  const foot = wxml.slice(wxml.indexOf('class="login-foot"'));
  assert.match(foot, /<legal-consent class="foot-consent" checked="\{\{legalAgreed\}\}" bindchange="legalConsent" \/>/);
  assert.match(foot, /mode=terms[\s\S]*mode=privacy[\s\S]*微信隐私指引/);
  // An unticked agreement no longer greys the buttons out: tapping asks for it.
  assert.doesNotMatch(wxml.slice(wxml.indexOf('class="login-form"'), wxml.indexOf('<block wx:else>')), /!legalAgreed/);
});
