const test = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const tick = () => new Promise(setImmediate);

async function pendingFilm() {
  const h = harness();
  const page = h.page("mix");
  await h.api.signIn();
  h.api.request = async () => ({
    enabled: true, autoFilm: true,
    model: { id: "ai-mix", durations: [30], resolutions: ["720p"], ratios: ["9:16"] },
  });
  await page.load();
  page.setData({ assets: [{ id: "video", data: { type: "video/mp4" } }] });
  const opened = [], errors = [];
  h.api.openTask = id => opened.push(id);
  h.api.error = e => errors.push(e.message);
  h.wx.showModal = async () => ({ confirm: true });
  let accept;
  h.wx.request = o => {
    if (o.url.endsWith("/jobs/quote")) {
      return o.success({ statusCode: 200, data: {
        units: 3000, billingEnabled: true, sufficient: true, availableUnits: 8000,
      } });
    }
    accept = () => o.success({ statusCode: 202, data: { id: "made" } });
  };
  const running = page.generate();
  await tick();
  assert.equal(typeof accept, "function");
  return { h, page, opened, errors, accept, running };
}

test("a late film receipt cannot navigate away from a new draft after a return", async () => {
  const { page, opened, accept, running } = await pendingFilm();
  page.onHide();
  page.onShow();
  await tick();
  page.input({ detail: { value: "新创意" } });
  accept();
  await running;
  assert.deepEqual(opened, []);
  assert.equal(page.data.brief, "新创意");
  assert.equal(page.data.busy, false);
});

test("a storage failure after acceptance cannot turn an accepted film into a failure", async () => {
  const { h, opened, errors, accept, running } = await pendingFilm();
  h.wx.setStorageSync = () => { throw Error("storage unavailable"); };
  h.wx.removeStorageSync = h.wx.setStorageSync;
  accept();
  await running;
  assert.deepEqual(errors, []);
  assert.deepEqual(opened, ["made"]);
});

test("a restored film must match the original soundtrack before starting", async () => {
  const h = harness(), page = h.page("mix"), posts = [];
  let finish;
  h.api.request = async path => path === "/mix/config"
    ? { enabled: true, autoFilm: true, model: { id: "ai-mix" } }
    : new Promise(done => { finish = done; });
  h.api.submitInput = async input => { posts.push(input); return { id: "made" }; };
  h.api.openTask = () => {};
  page.setData({ musicId: "asset:song", assets: [{ id: "clip" }] });
  await page.load();
  await page.generate();
  finish({ id: "other", data: { name: "其他项目.mp3", type: "audio/mpeg" } });
  await tick();
  assert.notEqual(page.data.musicLabel, "其他项目.mp3");
  await page.generate();
  assert.equal(posts.length, 0);
  await page.load();
  finish({ id: "song", data: { name: "原曲.mp3", type: "audio/mpeg" } });
  await tick();
  await page.generate();
  assert.equal(posts[0].mix.music, "asset:song");
  assert.equal(page.data.musicLabel, "原曲.mp3");
});
