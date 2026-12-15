const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const { later, project, restart, tap } = require("./agent-ux-fixture.cjs");

const ids = ["product", "store", "image", "general"];
const catalog = ids.map(id => ({ id, name: id }));
function setup() {
  const h = harness(), p = h.page("agent"), api = h.service("agent");
  h.service("job-pages").jobPage = async () => ({ items: [], total: 0 });
  h.service("../utils/ui-art").showArt = () => {};
  api.sessions = async () => [];
  api.skills = async () => catalog;
  api.sessionDetail = async id => project(id, []);
  p.loadModels = async () => {};
  p.poll = () => {};
  return { h, p, api };
}

test("a guest choosing a card keeps the typed idea when login returns before project creation", async () => {
  const { h, p, api } = setup();
  await p.loadSession();
  p.setData({ prompt: "帮我设计一个封面" });
  let finish;
  api.createSession = () => new Promise(resolve => { finish = resolve; });
  const creating = p.newProject(tap({ id: "image" }));
  await h.api.signIn();
  api.sessions = async () => [project("old", [])];
  await p.loadSession();
  const opened = p.data.session?.id;
  finish(project("new-image", []));
  await creating;
  assert.equal(p.data.session.id, "new-image");
  assert.equal(p.data.prompt, "帮我设计一个封面");
  assert.equal(opened, undefined);
  assert.deepEqual(Array.from(p.data.projects, s => s.id), ["new-image", "old"]);
  p.onUnload();
});

test("typing while the remembered conversation loads cannot discard the home draft", async () => {
  const { h, p, api } = setup();
  await h.api.signIn();
  api.sessions = async () => [project("old", [])];
  let finish;
  api.sessionDetail = () => new Promise(resolve => { finish = resolve; });
  const loading = p.loadSession();
  await later();
  p.input({ detail: { value: "今天做探店" } });
  finish(project("old", []));
  await loading;
  assert.equal(p.data.prompt, "今天做探店");
  assert.equal(p.data.session, null);
  assert.deepEqual(Array.from(p.data.starts, s => s.id), ids);
  p.onUnload();
});

test("new returns to cached cards without a loading flash after a failed project refresh", async () => {
  const { h, p, api } = setup();
  await h.api.signIn();
  api.sessions = async () => [project("old", [])];
  p.onShow();
  await later();
  api.sessions = async () => { throw Error("超时"); };
  p.onHide();
  p.onShow();
  await later();
  const changes = [], update = p.setData;
  p.setData = data => { changes.push(data); update.call(p, data); };
  await p.startOver();
  assert.equal(p.data.projectsError, "");
  assert.equal(changes.some(data => data.ready === false), false);
  assert.deepEqual(Array.from(p.data.starts, s => s.id), ids);
  p.onUnload();
});

test("an older failed request cannot replace a successfully reopened home with an error", async () => {
  const { h, p, api } = setup();
  await h.api.signIn();
  let fail;
  api.sessions = () => new Promise((_, reject) => { fail = reject; });
  p.onShow();
  p.onHide();
  api.sessions = async () => [];
  p.onShow();
  await later();
  fail(Error("上次加载超时"));
  await later();
  assert.equal(p.data.projectsError, "");
  assert.deepEqual(Array.from(p.data.starts, s => s.id), ids);
  p.onUnload();
});

test("a new account never sees the previous account's per-turn estimate on the home screen", async () => {
  const { h, p } = setup();
  await h.api.signIn();
  await p.loadSession();
  p.setData({ priceHint: "每轮 9 积分" });
  h.storage.set("douboSession", { ...h.storage.get("douboSession"), userId: "other", token: "next" });
  await p.loadSession();
  assert.equal(p.data.priceHint, "");
  p.onUnload();
});

test("a card tapped during a slow manual switch cannot take the old project's draft", async () => {
  const { h, p, api } = setup();
  await h.api.signIn();
  await p.loadSession();
  p.setData({ prompt: "新项目的描述" });
  let read, create;
  api.sessionDetail = () => new Promise(resolve => { read = resolve; });
  api.createSession = () => new Promise(resolve => { create = resolve; });
  const switching = p.switchProject(tap({ id: "old" }));
  await later();
  const creating = p.newProject(tap({ id: "store" }));
  read(project("old", []));
  await switching;
  create(project("new-store", []));
  await creating;
  assert.equal(p.data.session.id, "new-store");
  assert.equal(p.data.prompt, "新项目的描述");
  p.onUnload();
});

test("a closed project sheet cannot overwrite a newer list after a card was opened", async () => {
  const { h, p, api } = setup();
  await h.api.signIn();
  await p.loadSession();
  let read;
  api.sessions = () => new Promise(resolve => { read = resolve; });
  api.createSession = async () => project("new-store", []);
  p.openProjects();
  p.closeProjects();
  await p.newProject(tap({ id: "store" }));
  const oldRead = read;
  p.openProjects();
  read([project("new-store", [])]);
  await later();
  oldRead([]);
  await later();
  assert.deepEqual(Array.from(p.data.projects, s => s.id), ["new-store"]);
  p.onUnload();
});

test("hiding during a slow project detail cannot erase the separate home draft", async () => {
  const { h, p, api } = setup();
  await h.api.signIn();
  const key = h.service("../pages/agent/remember").draftKey("new");
  h.storage.set(key, { current: { prompt: "后面再写", files: [] } });
  api.sessions = async () => [project("old", [])];
  let finish;
  api.sessionDetail = () => new Promise(resolve => { finish = resolve; });
  const reading = p.loadSession();
  await later();
  p.onHide();
  finish(project("old", []));
  await reading;
  assert.equal(p.data.session.id, "old");
  await p.startOver();
  assert.equal(p.data.prompt, "后面再写");
  p.onUnload();
});

test("erasing a restored idea while the home list refreshes does not bring it back", async () => {
  const { h, p, api } = setup();
  await h.api.signIn();
  await p.loadSession();
  p.input({ detail: { value: "要删除的想法" } });
  p.onHide();
  let finish;
  api.sessions = () => new Promise(resolve => { finish = resolve; });
  p.onShow();
  p.input({ detail: { value: "" } });
  finish([]);
  await later();
  assert.equal(p.data.prompt, "");
  p.onUnload();
  assert.equal(h.storage.has(h.service("../pages/agent/remember").draftKey("new")), false);
});

test("a project created after hiding owns the unsent home draft before another visit", async () => {
  const { h, p, api } = setup();
  await h.api.signIn();
  await p.loadSession();
  p.input({ detail: { value: "给产品加一段旁白" } });
  let finish, calls = 0;
  api.createSession = () => new Promise(resolve => { calls++; finish = resolve; });
  const creating = p.newProject(tap({ id: "product" }));
  await p.newProject(tap({ id: "store" }));
  p.onHide();
  finish(project("created", []));
  await creating;
  assert.equal(calls, 1);
  const { draftKey } = h.service("../pages/agent/remember");
  assert.equal(h.storage.get(draftKey("created"))?.current.prompt, "给产品加一段旁白");
  assert.equal(h.storage.has(draftKey("new")), false);
  const reopened = restart(h);
  await reopened.showSession("created");
  assert.equal(reopened.data.prompt, "给产品加一段旁白");
  reopened.onUnload();
  p.onUnload();
});

test("cancelled login leaves the home idea editable and subsequent taps can open a card", async () => {
  const { h, p, api } = setup();
  await p.loadSession();
  p.input({ detail: { value: "做个咖啡店招牌" } });
  const pending = p.newProject(tap({ id: "image" }));
  assert.equal(h.nav.length, 1);
  h.service("session").cancelLogin();
  await pending;
  assert.equal(p.data.session, null);
  assert.equal(p.data.starting, false);
  assert.equal(p.data.prompt, "做个咖啡店招牌");
  await h.api.signIn();
  await p.loadSession();
  api.createSession = async () => project("retry", []);
  await p.newProject(tap({ id: "image" }));
  assert.equal(p.data.session.id, "retry");
  assert.equal(p.data.prompt, "做个咖啡店招牌");
  p.onUnload();
});

test("starting as a guest does not consume a different home draft saved before login", async () => {
  const { h, p, api } = setup();
  await p.loadSession();
  let finish;
  api.createSession = () => new Promise(resolve => { finish = resolve; });
  const creating = p.newProject(tap({ id: "general" }));
  await h.api.signIn();
  const key = h.service("../pages/agent/remember").draftKey("new");
  h.storage.set(key, { current: { prompt: "之前账号的草稿", files: [] } });
  await p.loadSession();
  finish(project("guest-card", []));
  await creating;
  assert.equal(p.data.prompt, "");
  await p.startOver();
  assert.equal(p.data.prompt, "之前账号的草稿");
  p.onUnload();
});

test("storage full during creation keeps the saved idea recoverable without creating twice", async () => {
  const { h, p, api } = setup();
  await h.api.signIn();
  await p.loadSession();
  p.input({ detail: { value: "保留这个开场" } });
  p.onHide();
  const { draftKey } = h.service("../pages/agent/remember");
  const write = h.wx.setStorageSync;
  h.wx.setStorageSync = (key, value) => {
    if (key === draftKey("created")) throw Error("quota");
    write(key, value);
  };
  let calls = 0;
  api.createSession = async () => { calls++; return project("created", []); };
  p.visible = true;
  await p.newProject(tap({ id: "general" }));
  assert.equal(p.data.session.id, "created");
  assert.equal(calls, 1);
  const reopened = restart(h);
  await reopened.showSession("");
  assert.equal(reopened.data.prompt, "保留这个开场");
  reopened.onUnload();
  p.onUnload();
});

test("a guest's first successful send clears the migrated draft even before onShow", async () => {
  const { h, p, api } = setup();
  await p.loadSession();
  p.setData({ prompt: "一句广告词", model: "chat" });
  h.service("chat-model").chatModel = async () => {
    await h.api.signIn();
    return { id: "chat" };
  };
  api.createSession = async () => project("first", []);
  h.api.submitInput = async input => ({ id: "j", input, status: "queued" });
  await p.send();
  assert.equal(p.data.prompt, "");
  const reopened = restart(h);
  await reopened.showSession("first");
  assert.equal(reopened.data.prompt, "");
  reopened.onUnload();
  p.onUnload();
});
