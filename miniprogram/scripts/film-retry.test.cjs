const test = require("node:test");
const assert = require("node:assert/strict");
const { prepare, tick } = require("./remake-fixture.cjs");

async function failedFilm() {
  const { task, h, dialogs } = await prepare();
  const posts = [];
  task.setData({ job: { ...task.data.job, status: "failed", retryable: true, input: {
    kind: "mix", model: "ai-mix", mix: { style: "auto" }, assets: ["original"], duration: 30, prompt: "",
  } } });
  h.service("request").request = async () => ({
    units: 3000, perSecond: true, sufficient: true, availableUnits: 8000, billingEnabled: true,
  });
  h.api.request = async (url, method, input, key) => {
    posts.push({ url, input, key });
    throw Error("断网");
  };
  return { task, h, dialogs, posts };
}

for (const situation of ["hide and return", "switch account", "delete original"]) {
  test("failed one-click film cannot submit a stale retry after " + situation, async () => {
    const { task, h, dialogs, posts } = await failedFilm();
    const operation = task.retry();
    await tick();
    if (situation === "hide and return") {
      task.onHide();
      task.visible = true;
    } else if (situation === "switch account") {
      h.storage.set("douboSession", { userId: "new", token: "new", expiresAt: Date.now()+60000 });
    } else task.data.job.deleted = true;
    dialogs[0].resolve(true);
    await operation;
    assert.equal(posts.length, 0);
    assert.equal(task.data.busy, false);
  });
}

test("failed one-click film retries keep the key and reconfirm every price", async () => {
  const { task, dialogs, posts } = await failedFilm();
  for (const agree of [true, false, true]) {
    const operation = task.retry();
    await tick();
    assert.equal(dialogs.length, 1);
    dialogs.shift().resolve(agree);
    await operation;
  }
  assert.equal(posts.length, 2);
  assert.equal(posts[0].key, posts[1].key);
});

test("a successful film retry opens its task even when storage cleanup fails", async () => {
  const { task, h, dialogs } = await failedFilm();
  const redirects = [], errors = [];
  h.api.request = async () => ({ id: "received" });
  h.wx.redirectTo = options => redirects.push(options.url);
  h.api.error = e => errors.push(e.message);
  h.wx.removeStorageSync = () => { throw Error("storage unavailable"); };
  const pending = task.retry();
  await tick();
  dialogs[0].resolve(true);
  await pending;
  assert.deepEqual(errors, []);
  assert.deepEqual(redirects, ["/pages/task-detail/index?id=received"]);
});
