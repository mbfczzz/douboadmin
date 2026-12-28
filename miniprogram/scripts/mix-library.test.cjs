const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const plain = (v) => JSON.parse(JSON.stringify(v));
const tap = (dataset) => ({ currentTarget: { dataset } });
const later = () => new Promise((resolve) => setTimeout(resolve, 0));
const config = { enabled: true, maxVariants: 10, pieces: [1.5, 2], distinctBatch: true, autoFilm: true, transcribe: true, arrange: true,
  libraries: { pieces: [1, 1.5, 2, 3], files: 30, slices: 300, links: true },
  model: { id: "ai-mix", durations: [15, 30], resolutions: ["720p"], ratios: ["9:16"] }, voiceModels: [] };

// A server with one library: videos of 6 s, sliced as the real one does.
function server(h, assets = ["a", "b"]) {
  const s = { version: 1, title: "山脚火锅", piece: 2, files: assets.map((asset) => ({ asset })), sent: [], refuse: null, gone: false };
  const view = () => {
    const files = s.files.map((f) => ({ asset: { id: f.asset, data: { type: "video/mp4", name: f.asset, url: "/u/" + f.asset, duration: 6 } }, frames: Array(6 / s.piece).fill("/f") }));
    return plain({ id: "L", version: s.version, cover: "", files,
      data: { title: s.title, piece: s.piece, files: s.files, slices: files.reduce((n, f, i) => n + f.frames.length - (s.files[i].off?.length || 0), 0) } });
  };
  h.api.request = async (path, method = "GET", body) => {
    if (path === "/mix/config") return s.config || config;
    if (path === "/hot/link") return { id: body.text.slice(-1), imagePost: body.text.endsWith("9") };
    if (path.endsWith("/import")) return { id: "j", status: "succeeded", resultAssetId: "link" + path.split("/")[3] };
    if (path !== "/mix/libraries/L") return {};
    if (method === "GET") return view();
    s.sent.push(plain(body));
    const refused = s.refuse?.(body);
    if (refused) throw refused;
    if (body.version !== s.version) throw new (h.service("errors").RequestError)(409, "conflict");
    s.version++;
    if (body.piece) { s.piece = body.piece; s.files = s.files.map((f) => ({ asset: f.asset })); }
    if (body.title) s.title = body.title;
    if (body.files) s.files = plain(body.files);
    return view();
  };
  return s;
}
async function open(assets) {
  const h = harness(), s = server(h, assets), page = h.page("mix", "library.ts"), said = [];
  h.wx.navigateBack = (o) => h.nav.push(["back", o]);
  h.wx.showModal = (o) => (said.push(o.content), o.success({ confirm: true }));
  h.wx.showToast = (o) => said.push(o.title);
  page.onLoad({ id: "L" });
  await later(); await later();
  return { h, s, page, said };
}

test("a tap throws a slice out, keeps it for an end, or takes the mark back", async () => {
  const { s, page } = await open();
  assert.equal(page.data.total, 6);
  page.tap(tap({ i: 0, k: 1 }));
  page.tap(tap({ i: 1, k: 0 }));
  assert.equal(page.data.usable, 4);
  page.choose(tap({ value: "open" }));
  page.tap(tap({ i: 1, k: 0 })); // out before: now the opening
  page.tap(tap({ i: 1, k: 2 }));
  page.tap(tap({ i: 1, k: 2 }));
  assert.equal(page.data.usable, 5);
  assert.deepEqual(plain(page.data.rows.map((r) => r.cells.map((c) => c.mark))), [["", "off", ""], ["open", "", ""]]);
  assert.equal(s.sent.length, 0, "saved once, when the tapping stops");
  await page.flush();
  assert.equal(s.sent.length, 1);
  assert.deepEqual([s.files[0].off, s.files[1].off, s.files[1].open], [[1], [], [0]]);
  await page.flush();
  assert.equal(s.sent.length, 1);
});

test("another length cuts anew, asked first when it was tidied", async () => {
  const { s, page, said } = await open();
  await page.cut(tap({ value: 3 }));
  assert.equal(said.length, 0);
  assert.equal(page.data.total, 4);
  page.tap(tap({ i: 0, k: 0 }));
  await page.cut(tap({ value: 1 }));
  assert.match(said[0], /会清掉/);
  assert.deepEqual([page.data.total, page.data.usable, s.piece], [12, 12, 1]);
});

test("links are added only when agreed to, each time; what fails stays", async () => {
  const { s, page, said } = await open([]);
  page.setData({ linking: true, linkText: "看 https://v.douyin.com/x1 复制\nhttps://v.douyin.com/x1 https://v.douyin.com/x9 https://v.douyin.com/x3" });
  await page.importLinks();
  assert.equal(s.sent.length, 0);
  assert.match(said[0], /授权/);
  page.agree();
  await page.importLinks();
  assert.deepEqual(s.files.map((f) => f.asset), ["link1", "link3"]);
  assert.deepEqual(s.sent.map((b) => b.agreed), [["link1"], ["link3"]]);
  assert.match(said[1], /第 2 条：这是图文作品/);
  assert.deepEqual([page.data.agreed, page.data.linkText, page.data.linking, page.data.adding], [false, "https://v.douyin.com/x9", true, ""]);
});

test("files join one by one; a mark made meanwhile and a change elsewhere are kept", async () => {
  const { h, s, page } = await open();
  h.service("choice").choose = async () => "album";
  h.wx.chooseMedia = async (o) => (assert.equal(o.count, 9), { tempFiles: [{ tempFilePath: "1.mp4", size: 1, fileType: "video" }, { tempFilePath: "2.mp4", size: 1, fileType: "video" }] });
  let n = 0;
  h.api.upload = async () => {
    page.tap(tap({ i: 0, k: n }));
    if (++n === 2) s.version++; // saved from elsewhere
    return { id: "up" + n };
  };
  page.selectComponent = () => null;
  await page.add();
  await page.flush();
  assert.deepEqual(s.files.map((f) => f.asset), ["a", "b", "up1", "up2"]);
  assert.equal(page.data.rows.length, 4);
  assert.ok(s.files[0].off.includes(0));
});

test("a change that is refused shows what the server has", async () => {
  const { s, page, said } = await open();
  s.refuse = () => new Error("会切成 400 段");
  page.tap(tap({ i: 0, k: 0 }));
  await page.flush();
  assert.match(said[0], /400 段/);
  assert.equal(page.data.usable, 6);
  await page.rename({ detail: { value: "新名字" } });
  assert.equal(page.data.title, "山脚火锅");
});

test("去合成 goes back to the mix page, which draws from the slices", async () => {
  const { h, s, page } = await open();
  page.tap(tap({ i: 1, k: 2 }));
  h.pages.push({ route: "pages/mix/index" }, { route: "pages/mix/libraries" }, { route: "pages/mix/library" });
  await page.compose();
  assert.deepEqual(plain(h.nav[0]), ["back", { delta: 2 }]);
  const mix = h.page("mix"), sent = [];
  h.api.submitInput = async (input) => (sent.push(plain(input)), { id: "x" });
  h.api.openTask = () => {};
  mix.onShow();
  for (let i = 0; i < 4; i++) await later();
  assert.equal(mix.data.auto, false, "not the automatic mix");
  assert.equal(mix.data.poolNote, "2 个素材 · 5 段碎片");
  mix.setData({ piece: 1.5, varied: { ...mix.data.varied, order: true, flip: true } });
  await mix.generate();
  assert.deepEqual(sent[0].assets, ["a", "b"]);
  assert.deepEqual(sent[0].mix.pool, { piece: 2, off: [[1, 2]] });
  assert.deepEqual(sent[0].mix.vary, { flip: true }, "a library has its own length and order");
  assert.equal(sent[0].mix.keepOriginalAudio, false);
  mix.leaveLibrary();
  assert.deepEqual([mix.data.pool, mix.data.assets.length], [null, 0]);
  mix.setData({ busy: false, assets: [{ id: "v", data: { type: "video/mp4" } }] });
  await mix.generate();
  assert.equal(sent[1].mix.pool, undefined);
  assert.ok(s.files.length);
});

test("再编辑 has the library's slices; an older server is sent none", async () => {
  const h = harness(), s = server(h), page = h.page("mix"), pool = { piece: 3, end: [[0, 1]] };
  h.wx.getStorageSync = (key) => (key === "mix-draft" ? { kind: "mix", prompt: "", assets: [], ratio: "9:16", resolution: "720p", duration: 30, mix: { style: "clean", captions: false, narration: false, musicVolume: 0, pool } } : "");
  page.onShow();
  await later(); await later();
  assert.deepEqual(plain(page.data.pool), pool);
  assert.deepEqual(plain(h.service("../pages/mix/submit").mixInput(page.data).mix.pool), pool);
  s.config = { ...config, libraries: undefined };
  await page.load();
  assert.equal(h.service("../pages/mix/submit").mixInput(page.data).mix.pool, undefined);
});

test("a library is made by its name and opened", async () => {
  const h = harness(), page = h.page("mix", "libraries.ts"), made = [];
  h.api.request = async (path, method, body) => (method === "POST" ? (made.push(plain(body)), { id: "N" }) : [{ id: "L", cover: "", data: { title: "旧的", files: [{ asset: "a" }], slices: 9 } }]);
  page.onShow();
  await later();
  assert.equal(page.data.rows[0].note, "1 个素材 · 9 段碎片");
  await page.make();
  assert.equal(made.length, 0);
  page.input({ detail: { value: " 秋天火锅 " } });
  await page.make();
  assert.deepEqual(made, [{ title: "秋天火锅" }]);
  assert.equal(h.nav[0].url, "/pages/mix/library?id=N");
});

test("去合成 right after a tap waits for the marks, on their way or not", async () => {
  const { h, s, page } = await open();
  h.pages.push({ route: "pages/mix/library" });
  const send = h.api.request, order = [];
  h.api.request = async (path, method, body) => {
    if (method === "PUT") await new Promise((r) => setTimeout(r, 20));
    const out = await send(path, method, body);
    if (method === "PUT") order.push("saved");
    return out;
  };
  page.tap(tap({ i: 0, k: 0 }));
  void page.flush(); // the save is on its way
  await page.compose();
  assert.deepEqual(order, ["saved"]);
  assert.equal(h.storage.get("mix-library"), "L");
  assert.equal(h.nav[0].url, "/pages/mix/index");
  h.storage.delete("mix-library");
  s.refuse = () => new Error("网络异常");
  page.tap(tap({ i: 0, k: 1 }));
  await page.compose();
  assert.equal(h.storage.get("mix-library"), undefined, "not with marks that were not kept");
});

test("marks made while the library changed elsewhere are put onto it", async () => {
  const { s, page, said } = await open();
  s.version++;
  s.files.push({ asset: "c" });
  page.tap(tap({ i: 1, k: 2 }));
  await page.flush();
  assert.deepEqual(s.files.map((f) => f.off || []), [[], [2], []]);
  assert.equal(page.data.rows.length, 3);
  assert.deepEqual(said, []);
});

test("a work fetched by its link is agreed to; a full library sends no more", async () => {
  const { h, s, page, said } = await open();
  h.service("choice").choose = async () => "works";
  const work = (id, data = {}) => ({ id, data: { type: "video/mp4", name: id, url: "/u", ...data } });
  h.service("../utils/work-picker").pickWorks = async () => [work("w1", { sourceVideoId: "7" })];
  h.wx.showModal = (o) => (said.push(o.content), o.success({ confirm: false }));
  await page.add();
  assert.equal(s.files.length, 2);
  h.wx.showModal = (o) => (said.push(o.content), o.success({ confirm: true }));
  await page.add();
  assert.deepEqual(s.sent[0].agreed, ["w1"]);
  h.service("../utils/work-picker").pickWorks = async () => [work("w2"), work("w3"), work("w4")];
  s.refuse = (b) => (b.files.length > 4 ? new Error("会切成 320 段，一个素材库最多 300 段") : null);
  const before = s.sent.length;
  await page.add();
  assert.equal(s.sent.length - before, 2, "w4 is not tried");
  assert.match(said[said.length - 1], /w3：会切成 320 段[^]*后面 1 个没有再添加/);
});

test("a name that is not kept is put back in the box", async () => {
  const { page } = await open(), shown = [];
  const set = page.setData;
  page.setData = function (v) { if ("title" in v) shown.push(v.title); return set.call(this, v); };
  await page.rename({ detail: { value: "  " } });
  assert.deepEqual(shown, ["  ", "山脚火锅"]);
});

test("清空重选 leaves the library too", async () => {
  const h = harness(), page = h.page("mix");
  page.setData({ pool: { piece: 2 }, assets: [{ id: "a" }] });
  page.clearAssets();
  assert.deepEqual([page.data.pool, page.data.assets.length], [null, 0]);
});

test("pictures shown stay as files join, and are fetched anew once they expired", async () => {
  let now = 1e12;
  class Clock extends Date { static now() { return now; } }
  const h = harness({ Date: Clock }), s = server(h, ["a", "b"]), page = h.page("mix", "library.ts");
  const send = h.api.request;
  let n = 0, reads = 0;
  h.api.request = async (path, method = "GET", body) => {
    const out = await send(path, method, body);
    if (path === "/mix/libraries/L" && method === "GET") reads++;
    if (out.files) { n++; out.files.forEach((f) => (f.frames = f.frames.map((_, k) => "/f" + n + "-" + k))); }
    return out;
  };
  page.onLoad({ id: "L" });
  await later(); await later();
  const first = page.data.rows[0].cells[0].src;
  await page.change({ title: "改名" });
  assert.equal(page.data.rows[0].cells[0].src, first);
  await page.change({ piece: 3 });
  const cut = page.data.rows[0].cells[0].src;
  assert.notEqual(cut, first, "other slices, other pictures");
  reads = 0;
  await page.lost();
  assert.equal(reads, 0, "just signed: another reason");
  now += 20 * 60 * 1000;
  page.tap(tap({ i: 0, k: 1 }));
  await Promise.all([page.lost(), page.lost(), page.lost()]);
  assert.equal(reads, 1);
  assert.notEqual(page.data.rows[0].cells[0].src, cut);
  assert.equal(page.data.rows[0].cells[1].mark, "off", "a mark not saved yet stays");
  await page.flush();
  assert.deepEqual(s.files[0].off, [1]);
});
