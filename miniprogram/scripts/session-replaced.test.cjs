const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// One device per account: signed in on another phone, this one is told so
// in the server's words, its session cleared (the next action signs in).
test("a session ended by a sign-in elsewhere says so and is cleared", async () => {
  const h = harness();
  await h.api.signIn();
  const normal = h.wx.request, answer = (data) => (o) => (o.url.includes("/auth/") ? normal(o) : o.success({ statusCode: 401, data }));
  h.wx.request = answer({ code: "SESSION_REPLACED", error: "账号已在其他设备登录，请重新登录" });
  await assert.rejects(h.api.request("/me"), (e) => e.message === "账号已在其他设备登录，请重新登录" && e instanceof h.api.SessionExpiredError);
  assert.equal(h.api.sessionToken(), "");
  h.wx.request = answer({ error: "请先登录" });
  await h.api.signIn();
  await assert.rejects(h.api.request("/me"), (e) => e.message === "登录已过期，请重新登录");
});

// Back from the background, the access check finds the session replaced:
// it says so too (then the login page, as for any ended session).
test("the access check on return says the account signed in elsewhere", async () => {
  const h = harness();
  await h.api.signIn();
  const toasts = [];
  h.wx.showToast = (o) => toasts.push(o.title);
  h.wx.request = (o) => o.success({ statusCode: 401, data: { code: "SESSION_REPLACED", error: "账号已在其他设备登录，请重新登录" } });
  const status = await h.service("access").accessStatus();
  assert.equal(status.status, "login");
  assert.deepEqual(toasts, ["账号已在其他设备登录，请重新登录"]);
  assert.equal(h.api.sessionToken(), "");
});

// Pages that only load data drop the error: the notice comes from the
// request itself, once however many requests learn it.
test("the notice is shown once, whichever requests learn it", async () => {
  const h = harness();
  await h.api.signIn();
  const toasts = [], normal = h.wx.request;
  const answer = (data) => (o) => (o.url.includes("/auth/") ? normal(o) : o.success({ statusCode: 401, data }));
  h.wx.showToast = (o) => toasts.push(o.title);
  h.wx.request = answer({ code: "SESSION_REPLACED", error: "账号已在其他设备登录，请重新登录" });
  await Promise.allSettled([h.api.request("/works"), h.api.request("/wallet"), h.service("access").accessStatus()]);
  assert.deepEqual(toasts, ["账号已在其他设备登录，请重新登录"]);
  h.wx.request = answer({ error: "请先登录" });
  await h.api.signIn();
  toasts.length = 0;
  await Promise.allSettled([h.api.request("/works")]);
  assert.deepEqual(toasts, [], "an expired session is not said to be elsewhere");
});
