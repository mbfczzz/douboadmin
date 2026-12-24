const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

test("the themed dialog resolves true only on confirm and never hangs", async () => {
  const h = harness(),
    dialog = h.component("components/ui-dialog");
  const first = dialog.open({ title: "删除这个作品？", tone: "danger" });
  assert.equal(dialog.data.visible, true);
  assert.equal(dialog.data.icon, "error-circle"); // danger gets a warning glyph
  const second = dialog.open({ title: "积分说明", showCancel: false });
  assert.equal(await first, false); // a replaced dialog settles as cancelled
  dialog.confirm(); // the finger that brought it up, landing again: neither a yes nor a no
  dialog.cancel();
  assert.equal(dialog.data.visible, true);
  dialog.opened -= 400;
  dialog.mask(); // no cancel button: tapping outside does nothing
  assert.equal(dialog.data.visible, true);
  dialog.confirm();
  assert.equal(await second, true);
  assert.equal(dialog.data.visible, false);
  const third = dialog.open({ title: "放弃修改？" });
  dialog.mask();
  assert.equal(dialog.data.visible, true);
  dialog.opened = 0;
  dialog.mask();
  assert.equal(await third, false);
  const fourth = dialog.open({ title: "x" });
  dialog.lifetimes.detached.call(dialog);
  assert.equal(await fourth, false);
  const fifth = dialog.open({ title: "放弃这次生成？" });
  dialog.opened = 0;
  dialog.cancel(); // 取消, once it has been up a moment
  assert.equal(await fifth, false);
  assert.equal(dialog.data.visible, false);
  const sixth = dialog.open({ title: "确认生成？" });
  dialog.opened = Date.now() + 3600000; // the phone's clock was put back an hour while it was up: it can still be answered
  dialog.confirm();
  assert.equal(await sixth, true);
});

test("ask() uses the page's dialog, else falls back to the native modal", async () => {
  const h = harness(),
    { ask } = h.service("dialog"),
    seen = [];
  h.pages.push({
    selectComponent: (id) => ({ open: async (o) => (seen.push([id, o.title, o.amount]), true) }),
  });
  assert.equal(await ask({ title: "本次将使用", amount: "120", unit: "积分" }), true);
  assert.deepEqual(seen, [["#ui-dialog", "本次将使用", "120"]]);
  h.pages.length = 0;
  let modal;
  h.wx.showModal = (o) => {
    modal = o;
    o.success({ confirm: false });
  };
  assert.equal(await ask({ title: "本次将使用", amount: "120", unit: "积分", content: "失败退回", tone: "danger" }), false);
  assert.equal(modal.content, "120 积分\n失败退回");
  assert.equal(modal.confirmColor, "#b42338");
  h.wx.showModal = async () => ({ confirm: true });
  assert.equal(await ask({ title: "x" }), true);
});

test("the points confirm lists billing mode, balance and what remains", async () => {
  const h = harness();
  await h.api.signIn();
  let shown;
  h.pages.push({ selectComponent: () => ({ open: async (o) => { shown = o; return true; } }) });
  h.wx.request = (o) => o.success({ statusCode: 200, data: { units: 3500, billingEnabled: true, sufficient: true, availableUnits: 75800, perSecond: true } });
  const { confirmBudget } = h.service("business");
  const out = await confirmBudget({ kind: "video", duration: 5, model: "m", prompt: "p", resolution: "720p", ratio: "9:16" });
  assert.equal(out.expectedCostUnits, 3500);
  // One dialog: what will be made, then what it costs.
  assert.deepEqual([shown.title, shown.caption, shown.amount, shown.unit, shown.confirmText], ["确认生成视频", "本次将使用", "35", "积分", "确认生成"]);
  assert.deepEqual(Array.from(shown.groups, (g) => g.title), ["生成参数", "积分"]);
  assert.deepEqual(Array.from(shown.groups[0].rows, (r) => r.label + " " + r.value), ["模型 模型信息暂缺", "时长 5 秒", "分辨率 720p", "比例 9:16"]);
  assert.deepEqual(Array.from(shown.groups[1].rows, (r) => r.label + " " + r.value), ["计费方式 按秒 · 每秒 7 × 5 秒", "积分余额 758 → 723 积分"]);
  assert.equal(shown.footer, "提交后扣除，生成失败自动退回");
  h.wx.request = (o) => o.success({ statusCode: 200, data: { units: 3500, billingEnabled: true, sufficient: true, availableUnits: 75800 } });
  await confirmBudget({ kind: "video", duration: 5, model: "m", prompt: "p" });
  assert.equal(shown.groups[1].rows[0].value, "按次");
  // A chat turn keeps its own plain dialog.
  await confirmBudget({ kind: "chat", model: "c", prompt: "p" });
  assert.deepEqual([shown.title, shown.groups], ["本次将使用", undefined]);
});

test("reference-video fees stay separate from the generation rate", async () => {
  const h = harness();
  await h.api.signIn();
  let shown;
  h.pages.push({ selectComponent: () => ({ open: async (o) => { shown = o; return true; } }) });
  h.wx.request = (o) => o.success({ statusCode: 200, data: {
    units: 6500, referenceUnits: 3000, billingEnabled: true,
    sufficient: true, availableUnits: 10000, perSecond: true,
  } });
  const { confirmBudget } = h.service("business");
  const out = await confirmBudget({ kind: "video", duration: 5, model: "m", prompt: "p" });
  assert.equal(out.expectedCostUnits, 6500);
  assert.equal(shown.amount, "65");
  assert.deepEqual(Array.from(shown.groups[1].rows, (r) => r.value), [
    "按秒 · 每秒 7 × 5 秒", "30 积分", "100 → 35 积分",
  ]);
});

test("the dialog shows a caption, titled panels and highlighted notes", () => {
  const h = harness(), dialog = h.component("components/ui-dialog");
  void dialog.open({ title: "确认生成图片", caption: "本次不扣积分", groups: [{ title: "生成参数", rows: [{ label: "模型", value: "Seedream" }] }], notes: ["注意"] });
  assert.deepEqual([dialog.data.caption, dialog.data.groups[0].title, dialog.data.notes[0]], ["本次不扣积分", "生成参数", "注意"]);
  void dialog.open({ title: "x" }); // the next dialog starts clean
  assert.deepEqual([dialog.data.caption, dialog.data.groups.length, dialog.data.notes.length], ["", 0, 0]);
  const wxml = require("node:fs").readFileSync("components/ui-dialog/index.wxml", "utf8");
  assert.match(wxml, /<text wx:if="\{\{caption\}\}" class="dialog-caption">/);
  assert.match(wxml, /wx:for="\{\{groups\}\}" wx:for-item="group"[^]*class="dialog-group-title">\{\{group\.title\}\}/);
  assert.match(wxml, /<scroll-view scroll-y class="dialog-body" bindscroll="scrolled">[^]*class="dialog-notes"><text wx:for="\{\{notes\}\}"[^]*wx:for="\{\{groups\}\}"/, "notes come first, above the panels");
});

test("the panels' middle fades at its edge only while more follows below", () => {
  const h = harness(), dialog = h.component("components/ui-dialog");
  void dialog.open({ title: "确认生成视频", groups: [{ title: "生成参数", rows: [{ label: "模型", value: "m" }] }] });
  assert.equal(dialog.data.more, false, "nothing measured: no fade");
  dialog.shown = 300; // the middle's height, as measured
  dialog.scrolled({ detail: { scrollTop: 0, scrollHeight: 480 } });
  assert.equal(dialog.data.more, true, "more below: the fade shows");
  dialog.scrolled({ detail: { scrollTop: 180, scrollHeight: 480 } });
  assert.equal(dialog.data.more, false, "scrolled to the end: it goes");
  // Measured: as it opens (still popping, scaled down) and again at full size.
  let box = { height: 276, scrollHeight: 300 };
  dialog.createSelectorQuery = () => {
    const q = { select: () => q, fields: (_, fn) => ((q.fn = fn), q), exec: () => q.fn(box) };
    return q;
  };
  dialog.measure();
  assert.equal(dialog.data.more, true, "mid-animation the middle reads short");
  box = { height: 300, scrollHeight: 300 };
  dialog.measure(); // the pop has ended
  assert.deepEqual([dialog.data.more, dialog.shown], [false, 300], "all of it shows: no fade left over the last line");
  const wxml = require("node:fs").readFileSync("components/ui-dialog/index.wxml", "utf8");
  assert.match(wxml, /class="dialog tone-\{\{tone\}\} \{\{groups\.length\?'grouped':''\}\}" catchtap="hold" bindanimationend="measure"/);
  assert.match(wxml, /<view class="dialog-scroll \{\{more\?'fades':''\}\}">/);
});

test("a reference shows small beside its name; a tap shows a picture whole, a video in the approved player", () => {
  const h = harness(), dialog = h.component("components/ui-dialog");
  const pictures = [{ name: "图片1", url: "https://cdn/p1.jpg", thumb: "https://cdn/p1.jpg" }, { name: "图片2", url: "https://cdn/p2.jpg", thumb: "https://cdn/p2.jpg" }];
  const videos = [{ name: "视频1", url: "https://cdn/v1.mp4", thumb: "https://cdn/v1.jpg", video: true, note: "12.4 秒" }];
  void dialog.open({ title: "确认生成视频", groups: [{ title: "生成参数", rows: [{ label: "模型", value: "m" }, { label: "参考图片", value: "图片1、图片2", media: pictures }, { label: "参考视频", value: "视频1（12.4 秒）", media: videos }] }] });
  let previewed, opened;
  h.wx.previewImage = (o) => (previewed = o);
  h.wx.navigateTo = (o) => { opened = o.url; o.success?.({ eventChannel: { emit: (name, v) => (opened += " " + name + " " + v.src + " " + v.title) } }); };
  dialog.preview({ currentTarget: { dataset: { group: 0, row: 1, index: 1 } } });
  assert.deepEqual({ ...previewed, urls: [...previewed.urls] }, { urls: ["https://cdn/p1.jpg", "https://cdn/p2.jpg"], current: "https://cdn/p2.jpg" });
  dialog.preview({ currentTarget: { dataset: { group: 0, row: 2, index: 0 } } });
  assert.equal(opened, "/package-video/pages/player/index video https://cdn/v1.mp4 视频1");
  assert.equal(dialog.data.visible, true, "the dialog stays for the return");
  const wxml = require("node:fs").readFileSync("components/ui-dialog/index.wxml", "utf8");
  assert.match(wxml, /<view wx:if="\{\{item\.media\.length\}\}" class="dialog-media">[^]*catchtap="preview"[^]*<image wx:if="\{\{m\.thumb\}\}" class="dialog-thumb-image"[^]*<t-icon wx:if="\{\{m\.video\}\}"[^]*<text wx:else class="dialog-row-value">/);
});
