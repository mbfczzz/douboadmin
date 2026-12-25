const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const json = (v) => JSON.parse(JSON.stringify(v));

// The app's own sheet: a pick answers its key, closing answers none, a
// second ask answers the first with none; the page's sheet is used when it
// has one (else WeChat's).
test("the choice sheet answers once, in the page's own style", async () => {
  const h = harness();
  const sheet = h.component("components/choice-sheet");
  const items = [{ key: "record", title: "录音", hint: "最长 15 秒，最短 2 秒" }, { key: "file", title: "选择音频文件" }];
  const first = sheet.open({ title: "添加音频", items });
  assert.deepEqual(json([sheet.data.visible, sheet.data.title, sheet.data.items.length]), [true, "添加音频", 2]);
  const second = sheet.open({ title: "添加音频", items });
  assert.equal(await first, null);
  // The finger that opened it may still land on it: no row is chosen, and it does not close, until it has come to rest.
  sheet.pick({ currentTarget: { dataset: { key: "file" } } });
  sheet.close();
  assert.equal(sheet.data.visible, true);
  sheet.opened -= 400;
  sheet.pick({ currentTarget: { dataset: { key: "record" } } });
  assert.equal(await second, "record");
  assert.equal(sheet.data.visible, false);
  const third = sheet.open({ title: "添加素材", items });
  sheet.opened = 0;
  sheet.close();
  assert.equal(await third, null);

  const { choose } = h.service("choice");
  let asked;
  h.pages.push({ selectComponent: (id) => (id === "#choice-sheet" ? { open: async (o) => ((asked = o), "file") } : null) });
  assert.equal(await choose("添加音频", items), "file");
  assert.equal(asked.title, "添加音频");
  h.pages.push({ selectComponent: () => null });
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 1 });
  assert.equal(await choose("添加音频", items), "file", "no sheet on the page: WeChat's");
});

// A sheet may be followed at once by another (配声音 → 翻译成外语): what the first was still waiting for is not the second's.
test("points that come later fill in the sheet they were asked for, never the one opened after it or one already answered", async () => {
  const sheet = harness().component("components/choice-sheet"), tick = () => new Promise(setImmediate);
  const tap = (key) => ({ currentTarget: { dataset: { key } } });
  const rows = (value) => [{ key: "music", title: "只加背景音乐", value }];
  let priced;
  const first = sheet.open({ title: "给视频配声音", items: rows("核价中…"), later: new Promise((done) => (priced = done)) });
  const second = sheet.open({ title: "翻译成外语", items: [{ key: "英语", title: "英语" }] });
  priced(rows("0.80 积分"));
  await tick();
  assert.deepEqual(json([await first, sheet.data.title, sheet.data.items]), [null, "翻译成外语", [{ key: "英语", title: "英语" }]]);
  sheet.opened = 0;
  sheet.pick(tap("英语"));
  sheet.pick(tap("英语")); // a second finger: answered already
  sheet.close();
  assert.deepEqual([await second, sheet.data.visible, sheet.shown], ["英语", false, ""]);

  const third = sheet.open({ title: "给视频配声音", items: rows("核价中…"), later: Promise.resolve(rows("0.80 积分")) });
  await tick();
  assert.equal(sheet.data.items[0].value, "0.80 积分");
  let late;
  const fourth = sheet.open({ title: "给视频配声音", items: rows("核价中…"), later: new Promise((done) => (late = done)) });
  sheet.opened = 0;
  sheet.close();
  late(rows("9 积分"));
  await tick();
  assert.deepEqual(json([await third, await fourth, sheet.data.items[0].value]), [null, null, "核价中…"]);
  const fifth = sheet.open({ title: "添加素材", items: rows("") });
  sheet.lifetimes.detached.call(sheet); // the page is closed under it
  assert.equal(await fifth, null);
});

// The points fill in while the sheet is up, and may move its rows: a finger already on its way has not read them.
test("points painted under the finger are not taken as seen; a moment later they are, and a clock put back holds nothing shut", async () => {
  const sheet = harness().component("components/choice-sheet"), tick = () => new Promise(setImmediate);
  const tap = (key, value) => ({ currentTarget: { dataset: { key, value } } });
  const rows = (value) => [{ key: "music", title: "只加背景音乐", value }];
  const asked = () => sheet.open({ title: "给视频配声音", items: rows("核价中…"), later: Promise.resolve(rows("12 积分")) });
  const first = asked();
  await tick();
  sheet.opened = 0; // up for a while already
  sheet.pick(tap("music", "12 积分")); // as the points came
  assert.deepEqual([await first, sheet.shown], ["music", ""]);
  const second = asked();
  await tick();
  sheet.opened = sheet.painted = 0; // read, then chosen
  sheet.pick(tap("music", "12 积分"));
  assert.deepEqual([await second, sheet.shown], ["music", "12 积分"]);
  const third = asked();
  await tick();
  sheet.opened = sheet.painted = Date.now() + 3600000; // the phone's clock was corrected by an hour meanwhile
  sheet.pick(tap("music", "12 积分"));
  assert.deepEqual([await third, sheet.data.visible, sheet.shown], ["music", false, "12 积分"]);
});

test("WeChat's own sheet, closed without a choice, answers none", async () => {
  const h = harness(), { choose } = h.service("choice");
  h.pages.push({ selectComponent: () => null });
  h.wx.showActionSheet = (o) => o.fail({ errMsg: "showActionSheet:fail cancel" });
  assert.equal(await choose("添加音频", [{ key: "record", title: "录音" }]), null);
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 3 }); // a row it does not have
  assert.equal(await choose("添加音频", [{ key: "record", title: "录音" }]), null);
});

test("a row shows its points, else that it leads on; one that cannot be done is dimmed and says why", () => {
  const vm = require("node:vm"), { wxmlToJs } = require("miniprogram-compiler");
  const code = wxmlToJs(process.cwd(), { wxmlList: ["components/choice-sheet/index.wxml"], wxsList: [] });
  const ctx = vm.createContext({ window: { __webview_engine_version__: 0.02 } });
  const render = vm.runInContext("(function(){" + code + "})()", ctx)("components/choice-sheet/index.wxml");
  const flat = (n) => [n, ...Array.from(n.children || []).flatMap(flat)], says = (n) => (typeof n === "string" ? n : Array.from(n.children || []).map(says).join(""));
  const items = [
    { key: "both", title: "一键配好声音", hint: "音效和背景音乐一次配齐", icon: "sound", value: "3.80 积分" },
    { key: "own", title: "自己调整", hint: "上传音乐，或换音色重新配音", icon: "adjustment" },
    { key: "effects", title: "只配音效", hint: "视频要在 4 秒到 6 分钟之间", icon: "voice-wave", off: true, value: "" },
    { key: "work", title: "视频1", thumb: "/m/t.jpg" },
  ];
  const all = flat(render(vm.runInContext("(" + JSON.stringify({ visible: true, title: "给视频配声音", items }) + ")", ctx))).filter((n) => n.attr);
  const rows = all.filter((n) => (n.attr.class || "").split(" ").includes("source-row"));
  const has = (row, tag) => flat(row).some((n) => n.tag === tag);
  assert.deepEqual(rows.map((r) => [r.attr["data-key"], r.attr.ariaLabel, r.attr.class.includes("choice-off"), says(r), flat(r).some((n) => n.attr?.name === "chevron-right"), has(r, "wx-image")]), [
    ["both", "一键配好声音", false, "一键配好声音音效和背景音乐一次配齐3.80 积分", false, false],
    ["own", "自己调整", false, "自己调整上传音乐，或换音色重新配音", true, false],
    ["effects", "只配音效", true, "只配音效视频要在 4 秒到 6 分钟之间", true, false],
    ["work", "视频1", false, "视频1", true, true],
  ]);
  assert.ok(all.some((n) => n.attr.ariaLabel === "关闭" && n.attr.bindtap === "close"));
});

// t-popup holds back every touchmove on its content: a view with overflow does
// not move under a finger there, a scroll-view does.
test("a long list in the choice sheet is moved by a scroll-view, its last row clear of the bottom", () => {
  const fs = require("node:fs");
  const wxml = fs.readFileSync("components/choice-sheet/index.wxml", "utf8"), wxss = fs.readFileSync("components/choice-sheet/index.wxss", "utf8");
  assert.match(wxml, /<scroll-view scroll-y class="choice-rows"[^>]*>[\s\S]*wx:for="\{\{items\}\}"[\s\S]*<\/scroll-view>/);
  assert.match(wxss, /\.choice-rows \{\s*max-height:/);
  assert.match(wxss, /\.choice-list \{\s*padding-bottom:[^}]*safe-area-inset-bottom/);
  assert.doesNotMatch(wxss, /overflow-y/);
});
