const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const { harness } = require("./harness.cjs");

const config = {
  enabled: true, autoFilm: true, storyboard: true, distinctBatch: true, maxVariants: 5, looks: ["beat", "food"],
  model: { id: "ai-mix", durations: [15, 30], resolutions: ["720p", "1080p"], ratios: ["9:16"] },
  voiceModels: [{ id: "tts", voices: ["清亮"], name: "配音" }],
};
const tap = dataset => ({ currentTarget: { dataset } });
const settle = () => new Promise(setImmediate);
const assets = [
  { id: "v1", isImage: false, data: { type: "video/mp4", name: "门口", duration: 20, url: "/v1.mp4", thumbnailUrl: "/v1.jpg" } },
  { id: "p2", isImage: true, data: { type: "image/png", name: "汤", url: "/p2.png" } },
];
async function open({ prices = {}, boards } = {}) {
  const h = harness(), page = h.page("mix"), asked = [], sent = [];
  await h.api.signIn();
  h.api.request = async (p, _m, data) => {
    if (p === "/mix/boards") return (sent.push(data), boards(data));
    return config;
  };
  const login = h.wx.request;
  h.wx.request = o => {
    if (!o.url.includes("/api/jobs/estimate")) return login(o);
    asked.push(o.url);
    // Only the models are paid: 配音 5 points, AI's planning at most 0.48, 看方案 0.24 a version.
    const q = Object.fromEntries(o.url.split("?")[1].split("&").map(kv => kv.split("=").map(decodeURIComponent)));
    const voiceUnits = q.tts ? 500 : 0, units = q.preview ? 48 * q.preview : voiceUnits + (q.style === "auto" ? 48 : 0);
    const known = q.ratio === "9:16" && (prices[q.duration + "|" + q.resolution] ?? true);
    queueMicrotask(() => (!known ? o.fail() : o.success({ statusCode: 200, data: { units, voiceUnits, billingEnabled: true, perToken: true } })));
    return { abort() {} };
  };
  page.onShow();
  await page.load();
  await settle();
  return { h, page, asked, sent };
}
const wxs = (() => {
  const module = { exports: {} };
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, "../pages/mix/mix.wxs"), "utf8"), { module, Math });
  return module.exports;
})();

test("a look shows what it does and plays its own photos", async () => {
  const { page } = await open();
  assert.deepEqual(Array.from(page.data.looks, l => l.value), ["", "beat", "food"]);
  assert.match(page.data.lookNote, /AI 看完素材/);
  page.option(tap({ field: "look", value: "food" }));
  assert.equal(page.data.look, "food");
  assert.match(page.data.lookNote, /上滑转场/);
  assert.equal(page.data.demo.length, 4);
  assert.ok(page.data.demo.every(u => /case-shop-/.test(u)), "美食探店 plays food");
  assert.equal(page.data.aiDemo.length, 4);
});

test("every look photo is a synced picture", () => {
  const src = fs.readFileSync(path.join(__dirname, "../pages/mix/looks.ts"), "utf8");
  const names = [...src.matchAll(/"((?:case|mix|tryon|bg|hub)-[a-z-]+)"/g)].map(m => m[1]);
  assert.ok(names.length >= 10);
  for (const n of names) assert.ok(fs.existsSync(path.join(__dirname, "../../media/ui-art", n + ".jpg")), n);
});

test("the price beside the button is what its models cost, asked once each", async () => {
  const { page, asked } = await open();
  page.setData({ auto: true, autoVoice: true, choosing: false });
  page.option(tap({ field: "look", value: "food" }));
  await settle();
  assert.deepEqual([page.data.unit, page.data.voiceUnit], [548, 500], "AI plans it and reads it: 配音 + planning at most");
  assert.match(asked.at(-2), /kind=mix&model=ai-mix&.*tts=tts&style=auto/);
  page.setData({ autoVoice: false });
  page.toggle({ currentTarget: { dataset: { field: "autoCaptions" } }, detail: { value: true } });
  await settle();
  assert.deepEqual([page.data.unit, page.data.voiceUnit], [48, 0], "without 配音 only the planning");
  const before = asked.length;
  page.setData({ autoVoice: true });
  page.duration(tap({ i: 0 }));
  page.duration(tap({ i: 1 }));
  await settle();
  assert.equal(page.data.unit, 548);
  page.setData({ choosing: true, planCount: 3 });
  page.option(tap({ field: "planCount", value: 3 }));
  await settle();
  assert.equal(page.data.previewUnit, 144, "看方案: three versions, two calls each at most");
  const again = asked.length;
  page.option(tap({ field: "planCount", value: 3 }));
  await settle();
  assert.ok(asked.length === again && again > before, "known prices are not asked again");
  page.option(tap({ field: "ratio", value: "16:9" }));
  await settle();
  assert.equal(page.data.unit, -1, "an unknown price shows none");
  assert.deepEqual([wxs.price(548, 1, 500), wxs.price(548, 3, 500), wxs.price(500, 1, 0), wxs.price(0, 1, 0), wxs.price(-1, 1, 0)],
    ["最多 5.48 积分", "最多 6.44 积分", "最多 5 积分", "本次不扣积分", ""], "a batch shares one 配音");
  const plan = (selected, voice) => ({ selected, voice });
  assert.deepEqual([wxs.chosen(500, [plan(true, "a"), plan(true, "a"), plan(true, ""), plan(false, "a")], true), wxs.chosen(500, [plan(true, "")], true)],
    ["最多 10 积分", "本次不扣积分"], "each chosen plan reads its own script");
  assert.equal(wxs.chosen(800, [plan(true, "a"), plan(true, ""), plan(false, "a")], true, 300), "最多 11 积分", "and has its own AI 配乐");
  assert.deepEqual([wxs.preview(144), wxs.preview(0), wxs.preview(-1)], ["看方案最多 1.44 积分", "看方案不扣积分", ""]);
  assert.deepEqual([wxs.len(75), wxs.len(9.6)], ["1:15", "0:10"]);
});

test("the AI 来选 collage shows the first four pictures, a video by its snapshot", () => {
  const bare = { data: { url: "/bare.mp4" } }, pic = n => ({ isImage: true, data: { url: "/" + n } });
  assert.deepEqual(Array.from(wxs.pics([assets[0], bare, assets[1], pic(3), pic(4), pic(5)])), ["/v1.jpg", "/p2.png", "/3", "/4"]);
  assert.deepEqual(Array.from(wxs.pics([bare])), [], "none: the examples show instead");
});

test("each cut shows its own frame; frames never go back to the server", async () => {
  const board = { look: "food", scenes: [{ asset: 1, start: 4, seconds: 2, text: "门口" }, { asset: 2, start: 0, seconds: 3, text: "汤" }, { asset: 1, start: 9, seconds: 2, text: "坐下" }] };
  const { h, page, sent } = await open({ boards: () => ({ versions: [{ name: "亮点先行", voice: "清亮", board, frames: ["/f4.jpg", "", "/f9.jpg"] }] }) });
  page.setData({ assets, choosing: true });
  await page.previewPlans();
  assert.deepEqual({ ...page.data.frames }, { "v1:4": "/f4.jpg", "v1:9": "/f9.jpg" });
  assert.equal(page.data.plans[0].frames, undefined);
  assert.deepEqual(Array.from(page.data.shots, s => s.src), ["/f4.jpg", "/p2.png", "/f9.jpg"]);
  const cut = (frames, i) => wxs.cover(frames, page.data.plans[0].board.scenes[i], page.data.assets);
  assert.deepEqual([cut(page.data.frames, 0), cut(page.data.frames, 1), cut({}, 2)], ["/f4.jpg", "/p2.png", "/v1.jpg"]);
  page.frameGone(tap({ i: 2 }));
  assert.equal(page.data.shots[2].src, "/v1.jpg", "an expired frame falls back to the cover");
  page.cutPlayed({ detail: { index: 1 } });
  assert.equal(page.data.cutAt, 1);
  page.sceneField({ currentTarget: { dataset: { i: 0, field: "text" } }, detail: { value: "推门进店" } });
  assert.equal(page.data.shots[0].text, "推门进店");
  page.revise({ detail: { value: "开头更抓人" } });
  await page.previewPlans();
  assert.equal(JSON.stringify(sent[1].input.mix.board).includes("frames"), false);
  assert.ok(sent[1].input.mix.board.scenes.every(s => !("src" in s)));
  const shown = [];
  h.wx.previewImage = o => shown.push(o.urls[0]);
  page.peek(tap({ i: 1 }));
  assert.deepEqual(shown, ["/p2.png"]);
});

test("a restored plan's words can be typed before its materials are back", async () => {
  const { page } = await open();
  page.setData({ plans: [{ board: { scenes: [{ asset: 1, start: 0, seconds: 2, text: "" }] }, voice: "", name: "已保存", selected: true }], plan: 0, shots: [] });
  page.sceneField({ currentTarget: { dataset: { i: 0, field: "text" } }, detail: { value: "开场" } });
  assert.deepEqual([page.data.plans[0].board.scenes[0].text, page.data.shots.length], ["开场", 0], "the preview gets its cuts with the materials");
});

test("a cut's other edits come from its menu, and only the ones that apply", async () => {
  const board = { scenes: [{ asset: 1, start: 0, seconds: 2, text: "一" }, { asset: 2, start: 0, seconds: 2, text: "二" }] };
  const { h, page } = await open({ boards: () => ({ versions: [{ name: "亮点先行", voice: "", board }] }) });
  page.setData({ assets, choosing: true });
  await page.previewPlans();
  const menus = [];
  h.wx.showActionSheet = async o => (menus.push(o.itemList), { tapIndex: 0 });
  await page.sceneMenu(tap({ i: 0 }));
  assert.deepEqual(Array.from(page.data.plans[0].board.scenes, s => s.text), ["二", "一"]);
  assert.deepEqual(Array.from(menus[0]), ["下移", "在后面加一个镜头", "移除这个镜头"]);
  h.wx.showActionSheet = async () => { throw new Error("cancel"); };
  await page.sceneMenu(tap({ i: 1 }));
  page.sceneAction(tap({ i: 1, action: "lock" }));
  menus.length = 0;
  await page.sceneMenu(tap({ i: 1 }));
  assert.deepEqual([menus.length, page.data.plans[0].board.scenes.length], [0, 2], "a locked cut has no menu");
});
