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
  assert.deepEqual(json([reply.text, reply.used, reply.next, reply.copy]), ["拆解如下", ["拆解反推"], ["按这个生成", "换成我的产品"], "拆解如下"]);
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
