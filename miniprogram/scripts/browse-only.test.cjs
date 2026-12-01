const { test } = require("node:test");
const assert = require("node:assert/strict");
const app = require("../app.json");
const { harness } = require("./harness.cjs");

const preview = {
  active: false,
  canBrowse: true,
  status: "review",
  message: "账号待管理员开通，暂不可使用该功能",
};
const denial = {
  statusCode: 403,
  data: {
    code: "ACTIVATION_REQUIRED",
    error: preview.message,
    access: preview,
  },
};

test("first launch opens the public template catalog without login", async () => {
  assert.equal(app.pages[0], "pages/templates/index");
  const h = harness(), moves = [];
  h.wx.reLaunch = (o) => moves.push(o.url);
  await h.service("access").enforceAccess("pages/templates/index");
  assert.deepEqual(moves, []);
  assert.equal(h.api.hasSession(), false);
});

for (const path of ["templates", "studio", "agent", "mine"]) {
  test(`a retained unapproved session can browse the ${path} tab`, async () => {
    const h = harness(), moves = [];
    await h.api.signIn();
    h.wx.reLaunch = (o) => moves.push(o.url);
    h.wx.request = (o) => o.success({ statusCode: 200, data: { active: false, canBrowse: false, status: "pending" } });
    await h.service("access").enforceAccess(`pages/${path}/index`);
    assert.deepEqual(moves, []);
  });
}

test("the App cold-start path never opens login or activation", async () => {
  const h = harness(), moves = [];
  h.wx.reLaunch = (o) => moves.push(o.url);
  h.app().onShow({ path: "pages/templates/index", query: {}, scene: 1001 });
  await Promise.resolve();
  assert.deepEqual(moves, []);
  assert.deepEqual(h.nav, []);
});

test("App resume corrects a restored signed-out activation page", () => {
  const h = harness(), moves = [];
  h.wx.reLaunch = (o) => moves.push(o.url);
  h.app().onShow({ path: "pages/activate/index", query: {}, scene: 1001 });
  assert.deepEqual(moves, ["/pages/templates/index"]);
});

test("an invite launch keeps the signed-out activation flow", () => {
  const h = harness(), moves = [];
  h.wx.reLaunch = (o) => moves.push(o.url);
  h.app().onShow({ path: "pages/activate/index", query: { scene: "ABCD2345" }, scene: 1011 });
  assert.deepEqual(moves, []);
});

test("App resume leaves a stale signed-out login page for the catalog", () => {
  const h = harness(), moves = [];
  h.wx.reLaunch = (o) => moves.push(o.url);
  h.app().onShow({ path: "pages/login/index", query: {}, scene: 1001 });
  assert.deepEqual(moves, ["/pages/templates/index"]);
});

test("an active user-initiated login flow is never redirected", async () => {
  const h = harness(), moves = [];
  h.wx.reLaunch = (o) => moves.push(o.url);
  const login = h.api.login("generate");
  h.app().onShow({ path: "pages/login/index", query: { purpose: "generate" }, scene: 1001 });
  assert.deepEqual(moves, []);
  h.api.cancelLogin();
  await assert.rejects(login, h.api.AuthCancelledError);
});

test("explicit SMS login and deleted-account registration stay available", () => {
  for (const setup of [
    (h) => ({ path: "pages/login/index", query: { sms: "1" }, scene: 1001 }),
    (h) => (h.storage.set("account-deleted", true), { path: "pages/activate/index", query: {}, scene: 1001 }),
  ]) {
    const h = harness(), moves = [];
    h.wx.reLaunch = (o) => moves.push(o.url);
    h.app().onShow(setup(h));
    assert.deepEqual(moves, []);
  }
});

test("template first paint uses only public requests and leaves login user-initiated", async () => {
  const h = harness(), paths = [];
  h.wx.request = (o) => {
    const path = new URL(o.url).pathname;
    paths.push(path);
    o.success({ statusCode: 200, data: path === "/api/config" ? { categories: ["推荐"], models: [] } : { items: [], total: 0 } });
  };
  const page = h.page("templates");
  page.onLoad();
  page.onShow();
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.deepEqual(h.nav, []);
  assert.ok(paths.includes("/api/config"));
  assert.ok(paths.includes("/api/templates"));
  assert.ok(paths.every((path) => !path.includes("/auth/")));
});

for (const statusCode of [401, 403]) {
  test(`a public read returning ${statusCode} never redirects to authorization`, async () => {
    const h = harness(), moves = [];
    await h.api.signIn();
    h.wx.reLaunch = (o) => moves.push(o.url);
    h.wx.request = (o) => o.success({ statusCode, data: { code: "ACTIVATION_REQUIRED", error: "请先开通", access: { active: false } } });
    await assert.rejects(h.api.request("/hot/discovery?words=0", "GET", undefined, undefined, false));
    assert.deepEqual(moves, []);
    assert.equal(h.api.hasSession(), true);
  });
}

test("pending visitors are sent directly to featured works", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("activate"),
    moves = [];
  h.wx.reLaunch = (o) => moves.push(o.url);
  h.wx.request = (o) => o.success({ statusCode: 200, data: preview });
  await page.load();
  assert.equal(page.data.status.canBrowse, true);
  assert.equal(page.data.status.active, false);
  assert.deepEqual(moves, ["/pages/templates/index"]);
});

test("a newly scanned pending identity receives its browse permission immediately", async () => {
  const h = harness(),
    page = h.page("activate");
  await h.api.signIn();
  page.owner = h.api.sessionUserId();
  page.setData({ logged: true });
  const moves = [];
  h.wx.reLaunch = (o) => moves.push(o.url);
  h.api.request = async () => preview;
  await page.join("KMNP2345", "scan");
  assert.equal(page.data.status.canBrowse, true);
  assert.equal(page.data.status.active, false);
  assert.deepEqual(moves, ["/pages/templates/index"]);
});

for (const status of [preview, { active: true, canBrowse: true, status: "active" }]) {
  test(`${status.status} access is enforced on resume`, async () => {
    const h = harness();
    await h.api.signIn();
    const moves = [];
    h.wx.reLaunch = (o) => moves.push(o.url);
    h.wx.request = (o) => o.success({ statusCode: 200, data: status });
    await h.service("access").enforceAccess("pages/create/index");
    assert.deepEqual(moves, []);
  });
}

for (const status of [
  { active: false, canBrowse: false, status: "pending" },
  { active: false, canBrowse: false, status: "disabled" },
  { active: false, status: "review" },
]) {
  test(`${status.status} without explicit browse permission still returns to activation`, async () => {
    const h = harness();
    await h.api.signIn();
    const moves = [];
    h.wx.reLaunch = (o) => moves.push(o.url);
    h.wx.request = (o) => o.success({ statusCode: 200, data: status });
    await h.service("access").enforceAccess("pages/create/index");
    assert.deepEqual(moves, ["/pages/activate/index"]);
  });
}

test("login can return a pending browser to the requested page", async () => {
  const h = harness();
  await h.api.signIn();
  h.storage.set("activation-required", true);
  const page = h.page("login"),
    moves = [],
    returns = [];
  h.wx.reLaunch = (o) => moves.push(o.url);
  h.wx.request = (o) => o.success({ statusCode: 200, data: preview });
  h.api.returnAfterTransition = async (url) => returns.push(url);
  await page.finish();
  assert.equal(page.completed, true);
  assert.deepEqual(moves, []);
  assert.deepEqual(returns, ["/pages/mine/index"]);
});

for (const mode of ["request", "upload"]) {
  test(`pending ${mode} denial stays on the current page with a readable message`, async () => {
    const h = harness();
    await h.api.signIn();
    const moves = [];
    h.wx.reLaunch = (o) => moves.push(o.url);
    h.wx.request = (o) => o.success(denial);
    h.wx.uploadFile = (o) =>
      o.success({ ...denial, data: JSON.stringify(denial.data) });
    const action =
      mode === "request"
        ? h.api.request("/jobs", "POST", {})
        : h.api.upload("test.jpg");
    await assert.rejects(
      action,
      (e) =>
        e instanceof h.api.RequestError &&
        e.status === 403 &&
        e.message.includes("账号待管理员开通"),
    );
    assert.deepEqual(moves, []);
    assert.equal(h.api.hasSession(), true);
  });
}

test("generation stops before confirmation while pending and works after approval", async () => {
  const h = harness();
  await h.api.signIn();
  let active = false,
    modals = 0;
  const calls = [];
  h.wx.showModal = async () => {
    modals++;
    return { confirm: true };
  };
  h.wx.request = (o) => {
    const path = new URL(o.url).pathname;
    calls.push(path);
    o.success(
      !active
        ? denial
        : {
            statusCode: 200,
            data: path.endsWith("/quote")
              ? { units: 0, billingEnabled: false }
              : { id: "approved-job", status: "queued" },
          },
    );
  };
  const input = { kind: "image", model: "model", prompt: "test" };
  await assert.rejects(h.api.submitInput(input, "preview"), /账号待管理员开通/);
  assert.equal(modals, 0);
  assert.deepEqual(calls, ["/api/jobs/quote"]);
  active = true;
  const job = await h.api.submitInput(input, "preview");
  assert.equal(job.id, "approved-job");
  assert.ok(calls.includes("/api/jobs"));
});
