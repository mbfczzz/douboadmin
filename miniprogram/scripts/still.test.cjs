const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const { harness } = require("./harness.cjs");

const plain = (v) => JSON.parse(JSON.stringify(v));
const tap = (dataset = {}) => ({ currentTarget: { dataset } });
const video = { id: "v", data: { type: "video/mp4", duration: 10.05, url: "https://example.test/v.mp4" } };
const still = (n) => ({ id: "still" + n, data: { type: "image/jpeg", width: 1080, height: 1920, url: "https://example.test/s.jpg" } });

async function open(query = {}, file = video) {
  const h = harness(), p = h.page("mix", "still.ts"), asked = [], picked = [], back = [];
  await h.api.signIn();
  h.wx.navigateBack = () => back.push(1);
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    if (path === "/assets/v") return o.success({ statusCode: 200, data: file });
    if (path === "/mix/config") return o.success({ statusCode: 200, data: query.old ? { enabled: true } : { enabled: false, stills: true } });
    if (path === "/assets/v/frame") return asked.push(plain(o.data)), o.success({ statusCode: 201, data: still(asked.length) });
    o.success({ statusCode: 200, data: {} });
  };
  p.getOpenerEventChannel = () => ({ emit: (name, rows) => picked.push([name, plain(rows.map((r) => r.id))]) });
  p.id = "v";
  p.data.pick = !!query.pick;
  await p.load();
  return { h, p, asked, picked, back };
}

test("opens at the end, steps stay inside the video, and the picture starts a new video in its shape", async () => {
  const { h, p, asked, picked } = await open();
  assert.deepEqual([p.data.at, p.data.last, p.data.loadError], [10, 10, ""]);
  p.step(tap({ by: "0.1" }));
  assert.equal(p.data.at, 10);
  p.step(tap({ to: "start" })); p.step(tap({ by: "-0.1" }));
  assert.equal(p.data.at, 0);
  p.scrub({ detail: { at: 3.2 } }); p.step(tap({ by: "0.1" }));
  assert.equal(p.data.at, 3.3);
  await Promise.all([p.use(), p.use()]);
  assert.deepEqual(asked, [{ at: 3.3, save: true }]);
  const draft = h.storage.get("edit-draft");
  assert.deepEqual([draft.kind, draft.ratio, plain(draft.assets)], ["video", "1080:1920", ["still1"]]);
  assert.match(draft.prompt, /^以@图片1为首帧，.*接着往下演。\n$/); // what happens next is written on
  assert.equal(h.nav.at(-1).url, "/pages/create/index?kind=video");
  assert.deepEqual(picked, []);
});

test("saving and then using the same moment takes one picture; another moment another", async () => {
  const { h, p, asked } = await open();
  const album = [];
  h.wx.downloadFile = (o) => o.success({ statusCode: 200, tempFilePath: "tmp.jpg" });
  h.wx.saveImageToPhotosAlbum = async (o) => album.push(o.filePath);
  await p.save();
  await p.use();
  assert.deepEqual([asked.length, album], [1, ["tmp.jpg"]]);
  p.step(tap({ to: "start" }));
  await p.save();
  assert.deepEqual(asked.map((a) => a.at), [10, 0]);
});

test("for the Agent the picture goes back to the message, or nothing when left", async () => {
  const a = await open({ pick: true });
  await a.p.use();
  a.p.onUnload();
  assert.deepEqual([a.picked, a.back.length, a.h.nav.length], [[["picked", ["still1"]]], 1, 0]);
  const b = await open({ pick: true });
  b.p.onUnload();
  assert.deepEqual(b.picked, [["picked", []]]);
});

test("left while the picture is taken, nothing opens over where the user went; back again, the same picture is used", async () => {
  const { h, p, asked } = await open();
  p.onHide();
  await p.use();
  assert.deepEqual([h.nav.length, p.data.busy, asked.length], [0, "", 1]);
  p.onShow();
  await p.use();
  assert.deepEqual([h.nav.at(-1).url, asked.length], ["/pages/create/index?kind=video", 1]);
  p.play(); // already on its way to another page
  assert.equal(h.nav.length, 1);
  p.onShow();
  p.play();
  assert.equal(h.nav.at(-1).url, "/package-video/pages/player/index");
});

test("a picture that cannot be taken or saved says why, and the buttons work again", async () => {
  const { h, p } = await open(), said = [], asks = [], settings = [];
  h.wx.showToast = ({ title }) => said.push(title);
  h.wx.showModal = async (o) => (asks.push(o.title), { confirm: true });
  h.wx.openSetting = () => settings.push(1);
  const answer = h.wx.request;
  h.wx.request = (o) => (o.url.endsWith("/frame") ? o.success({ statusCode: 422, data: { error: "这一秒的画面没读到" } }) : answer(o));
  await p.use();
  await p.save();
  assert.deepEqual([said, p.data.busy, h.nav.length], [["这一秒的画面没读到", "这一秒的画面没读到"], "", 0]);
  h.wx.request = answer;
  h.wx.downloadFile = (o) => o.success({ statusCode: 200, tempFilePath: "tmp.jpg" });
  for (const [errMsg, asked] of [["saveImageToPhotosAlbum:fail cancel", 0], ["saveImageToPhotosAlbum:fail auth deny", 1]]) {
    h.wx.saveImageToPhotosAlbum = async () => { throw { errMsg }; };
    await p.save();
    await new Promise(setImmediate);
    assert.deepEqual([asks.length, settings.length, p.data.busy], [asked, asked, ""], errMsg);
  }
  assert.deepEqual(asks, ["需要相册权限"]);
  p.setData({ busy: "save", at: 4 }); // while one is taken the moment stays
  p.step(tap({ to: "start" })); p.scrub({ detail: { at: 1 } });
  await p.use(); await p.save();
  assert.deepEqual([p.data.at, p.data.busy, h.nav.length], [4, "save", 0]);
});

test("a video that cannot be read says so and is read again by a tap; one whose length is not known cannot be cut", async () => {
  const h = harness(), p = h.page("mix", "still.ts");
  await h.api.signIn();
  let fails = true;
  h.wx.request = (o) => (fails ? o.success({ statusCode: 500, data: { error: "服务暂时不可用" } }) : o.success({ statusCode: 200, data: o.url.endsWith("/mix/config") ? { stills: true } : video }));
  p.onLoad({ asset: "v", pick: "1" });
  for (let i = 0; i < 12; i++) await new Promise(setImmediate);
  assert.deepEqual([p.data.pick, p.data.loading, p.data.loadError, p.data.source], [true, false, "服务暂时不可用", null]);
  fails = false;
  await p.load();
  assert.deepEqual([p.data.loadError, p.data.source.id, p.data.at], ["", "v", 10]);
  const gone = harness().page("mix", "still.ts"); // closed before the video was read: nothing is set on it
  gone.onLoad({});
  gone.onUnload();
  for (let i = 0; i < 12; i++) await new Promise(setImmediate);
  assert.deepEqual([gone.id, gone.data.loading, gone.data.loadError, gone.data.pick], ["", true, "", false]);
});

test("a server from before 截帧 says it is not open, and nothing is asked of it", async () => {
  const { p, asked } = await open({ old: true });
  assert.deepEqual([p.data.loadError, p.data.source, asked], ["截帧暂未开放，请稍后再试", null, []]);
});

test("a video whose length is not known says so", async () => {
  const { p } = await open({}, { id: "v", data: { type: "video/mp4", url: "" } });
  assert.match(p.data.loadError, /时长/);
});

test("the Agent's video card adds the picture to the message being written, once at a time", async () => {
  const h = harness(), p = h.page("agent"), saved = [];
  h.service("agent").updateSession = async (_id, _v, change) => (saved.push(plain(change.assets)), { id: "p", version: 2, data: { skills: [], assets: change.assets } });
  p.setData({ session: { id: "p", version: 1, data: { skills: [], assets: [] } }, prompt: "接着拍" });
  p.refreshChatPrice = async () => {};
  const first = p.captureFrame(tap({ asset: "v" }));
  await p.captureFrame(tap({ asset: "v" }));
  assert.deepEqual(h.nav.map((n) => n.url), ["/pages/mix/still?pick=1&asset=v"]);
  h.nav[0].events.picked([still(1)]);
  await first;
  assert.deepEqual(saved, [["still1"]]);
  assert.deepEqual([plain(p.data.attached.map((m) => m.label)), p.data.prompt, p.data.uploading], [["图片1"], "接着拍", false]);
});

test("a picture taken out of a video offers first to go on from it; tapping it only writes the words", async () => {
  const h = harness(), p = h.page("agent"), wxs = { exports: {} };
  vm.runInNewContext(fs.readFileSync("pages/agent/skill-suggestions.wxs", "utf8"), { module: wxs, getRegExp: (text, flags) => new RegExp(text, flags) });
  const all = ["portrait", "poster", "product", "remake", "teardown", "remix", "subtitles"].map((id) => ({ id, name: id }));
  const actions = h.service("../pages/agent/skill-actions").skillActions(all, []);
  const offered = (files, prompt = "") => plain(wxs.exports.choose(actions, files, prompt, [], "douyin"));
  const cut = { id: "s", label: "图片1", isImage: true, data: { frameOf: "v" } }, photo = { id: "i", isImage: true, data: {} };
  const ids = (...args) => offered(...args).map((a) => a.id);
  assert.deepEqual([ids([cut]), ids([photo])], [["frame", "portrait", "poster"], ["portrait", "poster", "product"]]);
  assert.deepEqual([ids([cut], "她转身离开"), ids([cut, { id: "v", isVideo: true, data: {} }]).includes("frame")], [[], false]);
  const [frame] = offered([cut]);
  p.setData({ session: { id: "p", version: 1, data: { skills: [], assets: [] }, assets: [] }, attached: [cut] });
  p.refreshChatPrice = async () => {};
  await p.useSkillAction(tap({ id: frame.id, value: frame.value }));
  assert.deepEqual([p.data.prompt, h.sent.length, h.nav.length], ["从这张图接着往下拍一段", 0, 0]);
});
