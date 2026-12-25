const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const json = (v) => JSON.parse(JSON.stringify(v));
const chat = (id, result, status = "succeeded") => ({ id, status, result, input: { kind: "chat", prompt: "问" } });

// A reply's 「接下来：」 line becomes buttons (not text); while it is being
// written it is held back, and other lines starting with 接 are left alone.
test("a reply's next steps show as buttons", () => {
  const { takeNext, chatMessages } = harness().service("../utils/chat");
  assert.deepEqual(json(takeNext("拆解如下\n接下来：按这个提示词生成一条｜「换成我的产品」|提示词再简洁些\n")), { next: ["按这个提示词生成一条", "换成我的产品", "提示词再简洁些"], text: "拆解如下" });
  assert.deepEqual(json(takeNext("好的\n接下来我会帮你改")), { next: [], text: "好的\n接下来我会帮你改" });
  assert.equal(takeNext("拆解如下\n接下", true).text, "拆解如下");
  assert.equal(takeNext("拆解如下\n接下来：按这个", true).text, "拆解如下");
  assert.equal(takeNext("拆解如下\n接着看", true).text, "拆解如下\n接着看");
  const [, reply] = chatMessages([chat("j1", "已使用：拆解反推\n拆解如下\n接下来：按这个生成｜换成我的产品")]);
  assert.deepEqual(json([reply.text, reply.next, reply.copy]), ["拆解如下", ["按这个生成", "换成我的产品"], "拆解如下"]);
  const [, streamed] = chatMessages([chat("j2", "", "running")], { j2: "拆解如下\n接下来：按" });
  assert.equal(streamed.text, "拆解如下");
});

// The buttons show under the newest reply, with or without a plan.
test("next steps show under the newest reply without a plan", () => {
  const fs = require("node:fs");
  const wxml = fs.readFileSync("pages/agent/index.wxml", "utf8");
  assert.match(wxml, /\(item\.plan\|\|item\.next\.length\)/);
  assert.match(wxml, /asks\.merge\(item\.plan\?followUps:item\.next,item\.plan\.asks\)/);
});

// A suggestion keeps a Douyin link already in the composer.
test("a suggestion tapped after a pasted link keeps the link", () => {
  const page = harness().page("agent");
  page.setData({ prompt: "https://v.douyin.com/iAbC/ ", attached: [] });
  page.quick({ currentTarget: { dataset: { value: "反推这条视频的提示词" } } });
  assert.equal(page.data.prompt, "https://v.douyin.com/iAbC/ 反推这条视频的提示词");
  page.setData({ prompt: "随便写的" });
  page.quick({ currentTarget: { dataset: { value: "换成我的产品" } } });
  assert.equal(page.data.prompt, "随便写的 换成我的产品");
  page.undoSuggestion();
  assert.equal(page.data.prompt, "随便写的");
});

// The model often wraps the two lines in Markdown. The skills an older reply
// says it used are left out of it, and never flash by while it is written.
test("「已使用」 and 「接下来」 are read through Markdown", () => {
  const { withoutUsed, takeNext } = harness().service("../utils/chat");
  for (const line of ["**已使用：**拆解反推", "- 已使用：无", "已使用：提示词优化、发布文案", "已使用:"]) {
    assert.equal(withoutUsed(line + "\n正文"), "正文");
    for (let n = 0; n <= line.length; n++) assert.equal(withoutUsed(line.slice(0, n), true), "", line.slice(0, n));
    assert.equal(withoutUsed(line + "\n正", true), "正");
  }
  for (const text of ["已经很好", "好的", "正文\n已使用：不是第一行"]) for (const writing of [true, false]) assert.equal(withoutUsed(text, writing), text);
  // Now and then it comes as a paragraph before the plan. A line of the reply's own stays.
  const said = "这段避开张嘴说话。";
  for (const line of ["已使用：长剧", "**已使用：**自由创作、发布文案"]) {
    for (const after of ["", "\n\n再看看", "\n\n```plan\n{}\n```", "\n```plan\n{}\n```"]) assert.equal(withoutUsed(said + "\n\n" + line + after), said + after);
    for (let n = 1; n <= line.length; n++) if (!/^\**$/.test(line.slice(0, n))) assert.equal(withoutUsed(said + "\n\n" + line.slice(0, n), true), said, line.slice(0, n));
  }
  for (const own of ["已使用：3 张图片", "已使用：@图片1", "已使用：反光板\n布光在左侧", "已经剪好"]) assert.equal(withoutUsed(said + "\n\n" + own), said + "\n\n" + own);
  assert.deepEqual(json(takeNext("正文\n- **接下来：** 按这个生成｜换成产品")), { next: ["按这个生成", "换成产品"], text: "正文" });
  assert.deepEqual(json(takeNext("正文\n接下来我会")), { next: [], text: "正文\n接下来我会" });
  assert.equal(takeNext("正文\n**接下", true).text, "正文");
});
