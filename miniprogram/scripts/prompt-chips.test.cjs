const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const { harness } = require("./harness.cjs");

// Loads the shared WXS module the way the view layer runs it.
function wxs() {
  const sandbox = { module: { exports: {} }, getRegExp: (p, f) => new RegExp(p, f) };
  vm.runInNewContext(fs.readFileSync("utils/mentions.wxs", "utf8"), sandbox);
  return sandbox.module.exports;
}
const image = (n) => ({ id: "img" + n, isImage: true, data: { url: "https://fixture.test/" + n } });
const video = (n) => ({ id: "vid" + n, isVideo: true, data: { url: "https://fixture.test/v" + n, thumbnailUrl: "https://fixture.test/c" + n } });

test("a prompt splits into text runs and reference chips; one without its file is a placeholder chip", () => {
  const { segments, marks, list } = wxs();
  const parts = segments("这个人@图片1 在@视频1 里跳舞@图片9", [image(1), video(1)]);
  assert.deepEqual(Array.from(parts, (p) => (p.chip ? [p.label, p.url, p.video, !!p.missing] : p.text)), [
    "这个人", ["图片1", "https://fixture.test/1", false, false], " 在", ["视频1", "https://fixture.test/c1", true, false], " 里跳舞", ["图片9", "", false, true],
  ]);
  assert.deepEqual(Array.from(segments("", []), (p) => p.text), []);
  // The row under the editor lists only references that are there.
  assert.equal(list("@图片1 在@图片1 和@视频2", [image(1)]).map((p) => p.label).join(), "图片1");
  // Agent: by the project's labels; a video without a cover still counts.
  const agent = marks("用@图片3 和@视频1，再加@图片4", { 图片3: "https://t/3", 视频1: "" });
  assert.deepEqual(Array.from(agent, (p) => (p.chip ? [p.label, p.url, !!p.missing] : p.text)), [
    "用", ["图片3", "https://t/3", false], " 和", ["视频1", "", false], "，再加", ["图片4", "", true],
  ]);
});

test("the editor never inserts a package file (a broken box on phones): no picture yet stays text", () => {
  const h = harness();
  const { toDelta, fromDelta } = h.service("../utils/prompt-delta");
  const ops = toDelta("将@图片1中的人物和@视频1", []);
  assert.equal(JSON.stringify(ops), JSON.stringify([{ insert: "将@图片1中的人物和@视频1\n" }]));
  assert.equal(fromDelta(ops, []), "将@图片1中的人物和@视频1");
  assert.doesNotMatch(fs.readFileSync("utils/prompt-delta.ts", "utf8"), /\/assets\//);
});

test("every screen that shows @图片 / @视频 draws them as chips", () => {
  const read = (f) => fs.readFileSync(f, "utf8");
  for (const f of ["pages/task-detail/index.wxml", "pages/shared-work/index.wxml", "pages/template-detail/index.wxml"])
    assert.match(read(f), /^<wxs module="(refs|chips)" src="..\/..\/utils\/mentions.wxs" \/>/, f);
  const agent = read("pages/agent/index.wxml");
  for (const text of ["line.text", "shot.scene", "modeText[item.id]||item.plan.prompt"]) assert.ok(agent.includes(`refs.marks(${text},thumbs)`), text);
  assert.match(read("pages/tryon/index.wxml"), /<prompt-editor class="ai-prompt" value="\{\{aiSheet.prompt\}\}" assets="\{\{aiSheet.refs\}\}"/);
});

test("create: the prompt box is the thumbnail editor, fed and read as plain text", () => {
  const wxml = fs.readFileSync("pages/create/index.wxml", "utf8");
  assert.match(wxml, /<prompt-editor\s+id="prompt"\s+class="prompt-input"\s+value="\{\{prompt\}\}"\s+assets="\{\{assets\}\}"/);
  assert.doesNotMatch(wxml, /<textarea/);
  assert.ok(wxml.indexOf('<wxs module="refs"') === 0, "the module is declared before use");
});

test("task detail: tapping a video chip plays it, an image chip opens the gallery", () => {
  const h = harness(), page = h.page("task-detail");
  const played = [], shown = [];
  h.wx.navigateTo = (o) => o.success({ eventChannel: { emit: (_, v) => played.push(v.src) } });
  h.wx.previewImage = (o) => shown.push(o.current);
  page.setData({ assets: [{ ...image(1), data: { url: "https://fixture.test/1" } }, { ...video(1), isImage: false }] });
  page.previewChip({ currentTarget: { dataset: { id: "vid1" } } });
  page.previewChip({ currentTarget: { dataset: { id: "img1" } } });
  assert.deepEqual(played, ["https://fixture.test/v1"]);
  assert.deepEqual(shown, ["https://fixture.test/1"]);
  // The 参考素材 tiles use the same handler, so a video tile plays too.
  assert.match(fs.readFileSync("pages/task-detail/index.wxml", "utf8"), /class="asset-row" wx:for="\{\{assets\}\}" wx:key="id" data-id="\{\{item.id\}\}" bindtap="previewChip"/);
});

// On devices WXS regex support differs; the parser must not need getRegExp,
// and a full-width ＠ from a Chinese keyboard still counts.
test("chips parse without any regex helper and accept a full-width ＠", () => {
  const sandbox = { module: { exports: {} } };
  vm.runInNewContext(fs.readFileSync("utils/mentions.wxs", "utf8"), sandbox);
  const { segments, list } = sandbox.module.exports;
  const parts = segments("这个＠图片1 美女@视频1", [image(1), video(1)]);
  assert.deepEqual(Array.from(parts, (p) => (p.chip ? p.label : p.text)), ["这个", "图片1", " 美女", "视频1"]);
  assert.equal(list("这个@图片1 美女", [image(1)]).length, 1);
  assert.equal(list("@图片 美女 @图", [image(1)]).length, 0);
});

test("picking after a full-width ＠ writes a standard @", () => {
  const h = harness(), page = h.page("create");
  page.setData({ assets: [{ ...image(1), data: { url: "https://fixture.test/1", type: "image/png" } }], prompt: "", maxPromptChars: 500 });
  page.input({ detail: { value: "这个＠", cursor: 3 } });
  assert.equal(page.data.mentionOpen, true);
  page.pickMention({ currentTarget: { dataset: { index: 0 } } });
  assert.equal(page.data.prompt, "这个@图片1 ");
});

test("each reference tile is numbered the way @ mentions count it", () => {
  const { label } = wxs();
  const assets = [image(1), video(1), image(2), { id: "a", data: { type: "audio/mpeg" } }];
  assert.deepEqual([0, 1, 2, 3].map((i) => label(assets, i)), ["图1", "视频1", "图2", ""]);
  const wxml = fs.readFileSync("pages/create/index.wxml", "utf8");
  assert.match(wxml, /class="reference-no">\{\{refs\.label\(assets,index\)\}\}/);
});

// The Agent conversation lives in agent/index.wxml itself (an <include>d
// file sees neither the page's wxs modules nor its imported templates; that
// left every reply blank on phones), and each line falls back to plain text
// if the chip module is unavailable.
test("Agent reply lines bind the chip template and module in the page itself, with a text fallback", () => {
  const { wxmlToJs } = require("miniprogram-compiler");
  const wxml = fs.readFileSync("pages/agent/index.wxml", "utf8");
  assert.doesNotMatch(wxml, /parts\/messages\.wxml/);
  for (const text of ["line.text", "shot.scene", "modeText[item.id]||item.plan.prompt"])
    assert.ok(wxml.includes(`<text wx:if="{{!refs.marks}}" selectable>{{${text}}}</text><template wx:else is="prompt-text" data="{{parts:refs.marks(${text},thumbs)}}" />`), text);
  const code = wxmlToJs(process.cwd(), {
    wxmlList: ["pages/agent/index.wxml", "pages/agent/parts/projects.wxml", "pages/agent/parts/models.wxml", "utils/prompt-text.wxml"],
    wxsList: ["utils/mentions.wxs", "pages/agent/skill-suggestions.wxs", "pages/agent/composer.wxs", "pages/agent/gen-card.wxs"],
  });
  assert.match(code, /f_\['pages\/agent\/index\.wxml'\]\['refs'\]/);
  const files = Function(`return ${code.match(/var x=(\[[^\]]*\])/)[1]}`)();
  const entry = code.match(new RegExp(`e_\\[x\\[${files.indexOf("pages/agent/index.wxml")}\\]\\]=\\{f:m\\d+,j:\\[\\],i:\\[\\],ti:\\[([^\\]]*)\\]`));
  assert.ok(entry && /prompt-text/.test(files[Number(entry[1].match(/\d+/)[0])]), "the page imports prompt-text");
});

test("Agent project labels survive thumbnail editing and message rendering", () => {
  const { toDelta, fromDelta } = harness().service("../utils/prompt-delta");
  const files = [{...image(5), label:"图片5"}, {...video(4), label:"视频4"}];
  const text = "我需要将@视频4中的人物替换为@图片5";
  const ops = toDelta(text, files);
  assert.deepEqual(Array.from(ops.filter(o => o.attributes), o => o.attributes.alt), ["@视频4","@图片5"]);
  assert.equal(fromDelta(ops,files), text);
  const parts = wxs().marks(text, { 图片5:files[0].data.url, 视频4:files[1].data.thumbnailUrl });
  assert.deepEqual(Array.from(parts.filter(p => p.chip), p => [p.label,p.url]), [
    ["视频4",files[1].data.thumbnailUrl], ["图片5",files[0].data.url]
  ]);
});
