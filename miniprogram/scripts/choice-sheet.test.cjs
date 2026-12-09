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
  sheet.pick({ currentTarget: { dataset: { key: "record" } } });
  assert.equal(await second, "record");
  assert.equal(sheet.data.visible, false);
  const third = sheet.open({ title: "添加素材", items });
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
