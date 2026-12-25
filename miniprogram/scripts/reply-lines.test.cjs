const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");

const { chatMessages, streaming } = harness().service("../utils/chat");
const plain = (v) => JSON.parse(JSON.stringify(v));
const job = (result, prompt = "问", status = "succeeded") => ({ id: "c", status, result, input: { kind: "chat", prompt } });
const reply = (result, prompt) => plain(chatMessages([job(result, prompt)])[1]);
const cards = (m) => m.lines.filter((l) => l.take).map((l) => [l.label, l.text, l.take]);
const words = (m) => m.lines.filter((l) => !l.take).map((l) => l.label + l.text);
const F = "```";

// Both replies are real: every quoted word became a strip with 复制 under the
// reply, 「vConsole」 and the film's own lines among them.
test("words in quotes are only quoted: nothing under a reply asks to be copied", () => {
  const seen = "@图片20 这张图不是人物照，是一只橘猫的截图，还带着绿色的「vConsole」调试标。麻烦在输入框点「图片」重新上传；如果只有她一位女主，直接说「就是她」就行。";
  const cut = "切法：从 1.8 秒切到 10.2 秒，保留“咪咪，你想变成人吗”→“不想，变成人要上班”→“还是做猫舒服呀”一整轮。";
  const plan = `\n${F}plan\n{"kind":"post","title":"剪出一轮对话","input":{"kind":"mix","model":"local:mix","assets":["a"],"mix":{"post":{"clips":[{"from":1.8,"to":10.2}]}}}}\n${F}`;
  for (const text of [seen, cut, cut + plan, "标题：周末去哪儿？\n字幕写成『这辆货车申报的是不是海鲜』更抓人。\n#探店 #咖啡 #周末去哪儿"]) {
    const m = reply(text);
    assert.deepEqual(cards(m), [], text);
    assert.equal(m.snippets, undefined);
    assert.equal(words(m).join("\n"), text.split("\n" + F)[0]);
  }
  assert.doesNotMatch(fs.readFileSync("pages/agent/index.wxml", "utf8"), /snip/);
});

test("a prompt is one card where the reply has it, named by the line above, copied word for word", () => {
  const prompt = "秋日暖调咖啡店街景，固定中景机位。\n\n镜头1：模特穿 @图片1 的大衣，**不**看镜头。\n- 落叶";
  const m = reply(`拆解如下\n下面按这条片的风格反推一段可直接用的提示词：\n${F}\n${prompt}\n${F}\n想换成你的产品就告诉我。`);
  assert.deepEqual(cards(m), [["提示词", prompt, "tall"]]);
  assert.deepEqual(m.lines.map((l) => l.take || l.text), ["拆解如下", "下面按这条片的风格反推一段可直接用的提示词：", "tall", "想换成你的产品就告诉我。"]);
  assert.match(m.copy, /秋日暖调咖啡店街景/); // the whole reply still copies as a whole
  assert.doesNotMatch(m.copy, /`/);
});

test("titles, a caption and hashtags are a card each; a line that only names one becomes its title", () => {
  const m = reply(["给你写好了：", "", "**标题：**", F, "这碗面，我能吃三碗", F, F, "雨天就该吃它", F, "【文案】", F, "下班路过，被香味拽进去的。" + "一口下去就知道为什么排队。".repeat(3), F, "话题 1：", F, "#探店 #面", F].join("\n"));
  assert.deepEqual(cards(m).map(([name, , size]) => [name, size]), [["标题", "row"], ["标题", "row"], ["文案", "tall"], ["话题 1", "row"]]);
  assert.deepEqual(words(m).filter(Boolean), ["给你写好了："]);
});

test("without a line above, a card is called what was asked for", () => {
  const block = `${F}\na cozy cafe, warm light, 35mm\n${F}`;
  assert.deepEqual(cards(reply(block, "把这段描述改成专业的视频提示词，提示词要短")), [["提示词", "a cozy cafe, warm light, 35mm", "row"]]);
  assert.deepEqual([reply(block).copy, reply("好了：\n" + block).copy], ["", "好了：\na cozy cafe, warm light, 35mm"]); // alone, the card's button is the only one
  for (const asked of ["帮我写标题和文案", "再来一版"]) assert.equal(cards(reply(block, asked))[0][0], "正文");
  assert.equal(cards(reply("改好了，更口语一点：\n" + block, "标题换一个"))[0][0], "标题");
  // Several kinds in one line: what was asked for decides, else none is claimed.
  for (const [above, asked, name] of [["按这个标题写的口播稿：", "写个口播稿", "口播稿"], ["下面是改好的提示词，台词也更口语：", "改一下", "正文"], ["提示词改好了，提示词里只动了结尾", "", "提示词"], ["2. 广告语", "", "广告语"]])
    assert.equal(cards(reply(above + "\n" + block, asked))[0][0], name, above);
  // A card's name does not reach past other words to the next.
  assert.deepEqual(cards(reply(`标题：\n${block}\n英文版：\n${block}`)).map((c) => c[0]), ["标题", "正文"]);
});

test("code blocks in every shape models write them", () => {
  const text = "a cozy cafe";
  for (const block of [`${F}text\n${text}\n${F}`, `${F} \n${text}\n${F}`, `${F}${text}${F}`, `${F}\n${text}`, `${F}\n\n${text}\n\n${F}\n`]) assert.deepEqual(cards(reply("提示词：\n" + block)), [["提示词", text, "row"]], block);
  assert.deepEqual(cards(reply(`先看${F}${F}这里`)), []); // an empty one is nothing
  const both = reply(`标题：\n${F}\n${text}\n${F}\n${F}plan\n{"kind":"image","title":"咖啡","prompt":"咖啡馆"}\n${F}`);
  assert.deepEqual([cards(both).length, both.plan.title], [1, "咖啡"]); // the plan is a card of its own kind
});

test("while it is written the card fills in place, no fence shows, and copying waits for the end", () => {
  const whole = `给你一版提示词：\n${F}text\n清晨的街角，一只猫。\n它抬头。\n${F}\n就这样\n${F}plan\n{"prompt":"x"}\n${F}`;
  for (let n = 1; n <= whole.length; n++) {
    const m = plain(streaming(job("", "写提示词", "running"), whole.slice(0, n)));
    const shown = m.lines.map((l) => l.label + l.text).join("\n");
    assert.doesNotMatch(shown, /`|text|pla|prompt"/, JSON.stringify(whole.slice(0, n)));
    if (cards(m).length) assert.deepEqual([cards(m).length, cards(m)[0][0]], [1, "提示词"]);
  }
  assert.match(fs.readFileSync("pages/agent/index.wxml", "utf8"), /wx:if="\{\{line\.take&&!item\.streaming\}\}" class="take-copy" data-text="\{\{line\.text\}\}" bindtap="copy"/);
});
