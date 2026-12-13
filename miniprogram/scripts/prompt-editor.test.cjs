const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const image = (n) => ({ id: "img" + n, isImage: true, data: { url: "https://fixture.test/" + n + ".png" } });
const video = (n, cover = "") => ({ id: "vid" + n, isImage: false, isVideo: true, data: { url: "https://fixture.test/v" + n, thumbnailUrl: cover } });
const plain = (ops) => JSON.parse(JSON.stringify(ops));

// Draw via delta, not HTML: on devices the HTML route turned signed image
// links (with &) into broken images.
test("the prompt turns into text and inline thumbnails, and back into the same text", () => {
  const { toDelta, fromDelta } = harness().service("../utils/prompt-delta");
  const assets = [image(1), video(1, "https://fixture.test/c1.jpg"), image(2)];
  const prompt = "这个@图片1 在@视频1 里跳舞，@图片9 不存在";
  const ops = plain(toDelta(prompt, assets));
  assert.deepEqual(ops, [
    { insert: "这个" },
    { insert: { image: "https://fixture.test/1.png" }, attributes: { alt: "@图片1", width: "22px", height: "22px" } },
    { insert: " 在" },
    { insert: { image: "https://fixture.test/c1.jpg" }, attributes: { alt: "@视频1", width: "22px", height: "22px" } },
    { insert: " 里跳舞，@图片9 不存在\n" },
  ]);
  assert.equal(fromDelta(ops, assets), prompt);
  // Spaces the editor keeps as non-breaking come back as plain spaces.
  assert.equal(fromDelta([{ insert: "@图片1\u00a02个人\n" }], assets), "@图片1 2个人");
  // If the editor drops alt, the thumbnail address still identifies it.
  // A video without a cover stays text: phones' <editor> cannot load package files.
  assert.equal(fromDelta([{ insert: "看" }, { insert: { image: "https://fixture.test/2.png" } }, { insert: "\n" }], assets), "看@图片2");
  assert.deepEqual(plain(toDelta("@视频1", [video(1)])), [{ insert: "@视频1\n" }]);
  assert.equal(fromDelta(plain(toDelta("＠图片1", assets)), assets), "@图片1", "a full-width ＠ becomes @");
});

test("the caret lands just after the typed character", () => {
  const { caretAfter } = harness().service("../utils/prompt-delta");
  assert.equal(caretAfter("这个美女", "这个@美女"), 3);
  assert.equal(caretAfter("", "@"), 1);
  assert.equal(caretAfter("ab", "abc"), 3);
});

function editor(h) {
  const c = h.component("components/prompt-editor"), shown = [], events = [];
  Object.assign(c.data, { value: "", assets: [], placeholder: "", max: 10 });
  c.createSelectorQuery = () => ({ select: () => ({ context: (fn) => ({ exec: () => fn({ context: { setContents: (o) => shown.push(o.delta.ops), blur() {} } }) }) }) });
  c.triggerEvent = (name, detail) => events.push([name, detail]);
  return { c, shown, events };
}

test("the editor redraws outside changes and reports typing as plain text", () => {
  const h = harness(), { c, shown, events } = editor(h);
  Object.assign(c.data, { value: "看@图片1", assets: [image(1)] });
  c.ready();
  assert.equal(shown.length, 1);
  assert.equal(JSON.parse(JSON.stringify(shown[0]))[1].attributes.alt, "@图片1");
  // Typing " 跳舞" after the thumbnail: the page receives plain text.
  c.input({ detail: { delta: { ops: [{ insert: "看" }, { insert: { image: "https://fixture.test/1.png" }, attributes: { alt: "@图片1" } }, { insert: " 跳舞\n" }] } } });
  assert.deepEqual(JSON.parse(JSON.stringify(events.at(-1))), ["input", { value: "看@图片1 跳舞", cursor: 8 }]);
  // Over the limit: the last allowed text is put back.
  c.input({ detail: { delta: { ops: [{ insert: "一二三四五六七八九十十一\n" }] } } });
  assert.equal(events.length, 1);
  assert.equal(shown.length, 2);
});

// The Agent composer grows with its text (one line to five, then it
// scrolls): a hidden copy laid out alike, thumbnails as boxes, gives the height.
test("a long draft can be shortened after switching to a lower character limit", () => {
  const { c, events } = editor(harness());
  c.data.value = "春天的第一束光☀️";
  c.render();
  c.data.max = 4;
  c.input({ detail: { delta: { ops: [{ insert: "春天的第一束光\n" }] } } });
  assert.equal(events.at(-1)[1].value, "春天的第一束光");
  c.input({ detail: { delta: { ops: [{ insert: "春天的第一束光多\n" }] } } });
  assert.equal(events.length, 1);
});

test("a growing editor takes its text's height, from one line to its limit", () => {
  const h = harness(), { c } = editor(h);
  let measured = 0;
  const select = (name) => ({
    context: (fn) => ({ exec: () => fn({ context: { setContents() {}, blur() {} } }) }),
    boundingClientRect: (fn) => ({ exec: () => (assert.equal(name, ".mirror"), fn({ height: measured, width: 300 })) }), // shown (a hidden copy measures 0 wide and is skipped)
  });
  c.createSelectorQuery = () => ({ select });
  Object.assign(c.data, { value: "看@图片1", assets: [image(1)], grow: 5, max: 2000 });
  c.ready();
  assert.deepEqual(JSON.parse(JSON.stringify(c.data.parts)), [{ text: "看" }, { image: true }, { text: "\n" }], "the thumbnail is a box in the copy");
  assert.equal(c.data.height, 22, "one line");
  measured = 66.4;
  c.input({ detail: { delta: { ops: [{ insert: "三行的文字\n第二行\n第三行\n" }] } } });
  assert.equal(c.data.height, 67);
  measured = 400;
  c.input({ detail: { delta: { ops: [{ insert: "很长\n".repeat(20) }] } } });
  assert.equal(c.data.height, 110, "five lines at most, then it scrolls");
  measured = 0;
  c.input({ detail: { delta: { ops: [{ insert: "\n" }] } } });
  assert.equal(c.data.height, 22, "empty: one line for the placeholder");
  const wxml = require("node:fs").readFileSync("components/prompt-editor/index.wxml", "utf8");
  assert.match(wxml, /<editor id="editor" class="editor" style="\{\{grow\?'height:'\+\(!value&&hint\?40:height\)\+'px':''\}\}"/);
  // The create box keeps the height its page gives it: nothing is measured.
  const fixed = editor(harness()).c;
  fixed.createSelectorQuery = () => ({ select: (name) => (name === ".mirror" ? assert.fail("measured") : select(name)) });
  Object.assign(fixed.data, { value: "看", assets: [] });
  fixed.ready();
  assert.equal(fixed.data.parts.length, 0);
});
