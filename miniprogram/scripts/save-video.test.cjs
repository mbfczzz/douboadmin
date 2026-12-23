const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const valid = { duration: 10, size: 3000, width: 480, height: 854 };

function setup() {
  const h = harness();
  const downloads = [], saved = [];
  h.wx.downloadFile = ({ success, url }) =>
    success({ statusCode: 200, tempFilePath: downloads.push(url) + ".mp4" });
  h.wx.saveVideoToPhotosAlbum = async ({ filePath }) => saved.push(filePath);
  const { saveToAlbum } = h.service("../utils/save-video");
  return { saveToAlbum, wx: h.wx, saved, downloads };
}

test("HTTP 200 with unreadable or empty video never reaches the album", async () => {
  for (const field of Object.keys(valid)) {
    const { saveToAlbum, wx, saved, downloads } = setup();
    wx.getVideoInfo = async () => ({ ...valid, [field]: 0 });
    await assert.rejects(saveToAlbum("url"), /视频无法读取/);
    assert.equal(downloads.length, 2);
    assert.deepEqual(saved, []);
  }
});

test("only the readable second download is saved", async () => {
  const { saveToAlbum, wx, saved } = setup();
  wx.getVideoInfo = async ({ src }) => {
    if (src === "1.mp4") throw Error("invalid");
    return valid;
  };
  await saveToAlbum("url");
  assert.deepEqual(saved, ["2.mp4"]);
});

test("album rejection is never retried", async () => {
  const { saveToAlbum, wx, downloads } = setup();
  wx.getVideoInfo = async () => valid;
  wx.saveVideoToPhotosAlbum = async () => { throw Error("auth deny"); };
  await assert.rejects(saveToAlbum("url"), /auth deny/);
  assert.equal(downloads.length, 1);
});

function android(sizes) {
  const downloads = [], saved = [], removed = [], timers = [], logs = [];
  const h = harness({ setTimeout: fn => timers.push(fn) });
  const wx = h.wx;
  let refreshes = 0;
  h.api.request = async path => {
    assert.equal(path, "/assets/asset");
    return { data: { url: "https://cdn.test/" + ++refreshes + ".mp4", type: "video/mp4", size: 1000 } };
  };
  wx.getDeviceInfo = () => ({ platform: "android" });
  wx.getRealtimeLogManager = () => ({ info: (...args) => logs.push(args) });
  wx.env = { USER_DATA_PATH: "wxfile://usr" };
  wx.getFileSystemManager = () => ({
    readdir: o => o.success({ files: ["unrelated.mp4"] }),
    statSync: () => ({ size: sizes.shift() }),
    unlink: o => removed.push(o.filePath),
  });
  wx.getVideoInfo = async () => valid;
  wx.downloadFile = o => {
    downloads.push(o);
    o.success({ statusCode: 200, filePath: o.filePath });
  };
  wx.saveVideoToPhotosAlbum = async o => saved.push(o.filePath);
  const { saveToAlbum } = h.service("../utils/save-video");
  const save = active => saveToAlbum("old", false, active, "asset");
  return { wx, save, downloads, saved, removed, timers, logs, saveToAlbum };
}

test("Android rejects partial MP4 even when metadata is valid and refreshes the URL", async () => {
  const a = android([200, 200]);
  await assert.rejects(a.save(), /不完整/);
  assert.deepEqual(a.downloads.map(o => o.url), ["https://cdn.test/1.mp4", "https://cdn.test/2.mp4"]);
  assert.deepEqual(a.saved, []);
  assert.deepEqual(a.removed, a.downloads.map(o => o.filePath));
  assert.equal(a.logs[0][1], "size");
});

test("Android keeps a verified MP4 until after the album callback", async () => {
  const a = android([0, 1000]);
  await a.save();
  assert.equal(a.saved.length, 1);
  assert.match(a.saved[0], /^wxfile:\/\/usr\/doubo-video-.*\.mp4$/);
  assert.notEqual(a.downloads[0].filePath, a.saved[0]);
  assert.equal(a.removed.length, 1);
  a.timers[0]();
  assert.equal(a.removed[1], a.saved[0]);
});

test("Android retries a storage quota error with a verified temporary video", async () => {
  const a = android([1000]);
  a.wx.downloadFile = o => {
    if (o.filePath) o.fail({ errMsg: "quota" });
    else o.success({ statusCode: 200, tempFilePath: "tmp.mp4" });
  };
  await a.save();
  assert.deepEqual(a.saved, ["tmp.mp4"]);
  assert.equal(a.removed.length, 1);
});

test("leaving the page cancels the write and releases the staging file", async () => {
  const a = android([1000]);
  let active = true;
  a.wx.getVideoInfo = async () => { active = false; return valid; };
  assert.equal(await a.save(() => active), false);
  assert.equal(a.saved.length, 0);
  assert.equal(a.removed.length, 1);
});

test("Android legacy URLs require a matching Content-Length", async () => {
  const a = android([200, 1000]);
  a.wx.downloadFile = o => ({
    onHeadersReceived(fn) {
      fn({ header: { "Content-Length": "1000" } });
      o.success({ statusCode: 200, filePath: o.filePath });
    },
  });
  await a.saveToAlbum("https://cdn.test/video.mp4");
  assert.equal(a.saved.length, 1);
  assert.equal(a.removed.length, 1);
});

test("iOS keeps WeChat temporary paths without Android staging", async () => {
  const a = setup();
  a.wx.getDeviceInfo = () => ({ platform: "ios" });
  a.wx.getVideoInfo = async () => valid;
  await a.saveToAlbum("video.mp4", false, undefined, "asset");
  assert.deepEqual(a.saved, ["1.mp4"]);
});

test("cancelling an Android download releases its file without retrying", async () => {
  const a = android([]);
  a.wx.downloadFile = o => o.fail({ errMsg: "downloadFile:fail cancel" });
  assert.equal(await a.save(), false);
  assert.equal(a.removed.length, 1);
  assert.equal(a.saved.length, 0);
});

test("legacy MP4 checks the expected bytes from progress when headers are absent", async () => {
  const a = android([200, 1000]);
  a.wx.downloadFile = o => ({
    onProgressUpdate(fn) {
      fn({ totalBytesExpectedToWrite: 1000, totalBytesWritten: 200 });
      o.success({ statusCode: 200, filePath: o.filePath });
    },
  });
  await a.saveToAlbum("https://cdn.test/legacy.mp4");
  assert.equal(a.removed.length, 1);
  assert.equal(a.saved.length, 1);
});

test("Android refuses unverifiable downloads and does not retry album rejection", async () => {
  const a = android([1000, 1000, 1000]);
  await assert.rejects(a.saveToAlbum("https://cdn.test/unknown.mp4"), /不完整/);
  assert.equal(a.saved.length, 0);
  a.wx.saveVideoToPhotosAlbum = async () => { throw Error("permission denied"); };
  await assert.rejects(a.save(), /permission denied/);
  assert.equal(a.downloads.length, 3);
  assert.equal(a.removed.length, 3);
});

test("a whole video is saved even when the phone cannot read its details", async () => {
  for (const info of [async () => { throw Error("getVideoInfo:fail"); }, async () => ({ ...valid, width: 0 })]) {
    const a = android([1000]);
    a.wx.getVideoInfo = info;
    assert.equal(await a.save(), true);
    assert.deepEqual([a.saved.length, a.downloads.length], [1, 1]);
    assert.equal(a.logs[0][1], "unreadable");
  }
  const b = setup();
  b.wx.getDeviceInfo = () => ({ platform: "ios" });
  b.wx.getVideoInfo = async () => { throw Error("getVideoInfo:fail"); };
  b.wx.getFileSystemManager = () => ({ statSync: () => ({ size: 1000 }) });
  b.wx.downloadFile = o => ({ onHeadersReceived(fn) {
    fn({ header: { "Content-Length": "1000" } });
    o.success({ statusCode: 200, tempFilePath: "tmp.mp4" });
  } });
  assert.equal(await b.saveToAlbum("video.mp4"), true);
  assert.deepEqual(b.saved, ["tmp.mp4"]);
});

test("an album that fails on the staged file is given WeChat's own copy once", async () => {
  const a = android([1000, 1000]), tried = [];
  a.wx.downloadFile = o => o.success({ statusCode: 200, filePath: o.filePath, tempFilePath: "tmp.mp4" });
  a.wx.saveVideoToPhotosAlbum = async o => {
    tried.push(o.filePath);
    if (tried.length === 1) throw { errMsg: "saveVideoToPhotosAlbum:fail invalid file" };
  };
  assert.equal(await a.save(), true);
  assert.equal(tried.length, 2);
  assert.equal(tried[1], "tmp.mp4");
});
