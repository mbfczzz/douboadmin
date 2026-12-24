const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// What chat models actually return, beyond the ```plan contract.
const plain = (v) => JSON.parse(JSON.stringify(v));
const h = harness();
const { splitReply, plainReply } = h.service("../utils/agent-plan");
const { chatMessages } = h.service("../utils/chat");
const plan = (extra = {}) => JSON.stringify({ kind: "video", title: "春日咖啡", duration: 15, ratio: "9:16", prompt: "开场@图片1", shots: [{ time: "0-3秒", scene: "推门", asset: "图片1", line: "" }], ...extra });

test("only a question: no card, nothing broken", () => {
  assert.deepEqual(plain(splitReply("请先上传一张商品图，我再写方案。")), { text: "请先上传一张商品图，我再写方案。" });
});

test("```json blocks with a prompt count; other code blocks stay text", () => {
  const r = splitReply("方案如下：\n```json\n" + plan() + "\n```");
  assert.equal(r.plan.title, "春日咖啡");
  assert.equal(r.text, "方案如下：");
  const code = "参考格式：\n```json\n{\"a\":1}\n```";
  assert.equal(splitReply(code).plan, undefined);
  assert.equal(splitReply(code).text, code);
});

test("several blocks: the last plan wins and both leave the text", () => {
  const r = splitReply("```plan\n" + plan({ title: "初稿" }) + "\n```\n修改后：\n```plan\n" + plan({ title: "终稿" }) + "\n```");
  assert.equal(r.plan.title, "终稿");
  assert.ok(!r.text.includes("```"));
});

test("trailing commas and Chinese values are understood", () => {
  const body = plan({ kind: "图片", ratio: "竖屏", duration: "10秒", shots: [{ time: "0-3秒", scene: "海报", asset: "@图片 2、图片3", line: "" }] }).replace(/}]/, "},]");
  const r = splitReply("```plan\n" + body + "\n```");
  assert.equal(r.plan.kind, "image");
  assert.equal(r.plan.ratio, "9:16");
  assert.equal(r.plan.meta, "图片 · 9:16");
  assert.equal(r.plan.shots[0].asset, "图片2");
  assert.equal(r.plan.lead, "图片2");
  assert.equal(splitReply("```plan\n" + plan({ duration: "十五秒" }) + "\n```").plan.duration, 15);
});

test("a timeline from 0 decides the length over a stale duration", () => {
  const shots = ["0-3秒", "3-7秒", "7-12秒", "12-15秒", "15-18秒"].map((time) => ({ time, scene: "镜头", asset: "", line: "" }));
  const r = splitReply("```plan\n" + plan({ duration: 30, shots }) + "\n```").plan;
  assert.equal(r.duration, 18);
  assert.equal(r.meta, "视频 · 18 秒 · 9:16");
  // Only in the prompt, with other dashes and units.
  assert.equal(splitReply("```plan\n" + plan({ duration: 15, shots: [], prompt: "0~4s 开场；4–10s 特写" }) + "\n```").plan.duration, 10);
  // One segment, or none from 0, is not a timeline.
  assert.equal(splitReply("```plan\n" + plan({ duration: 15 }) + "\n```").plan.duration, 15);
  assert.equal(splitReply("```plan\n" + plan({ duration: 15, shots: [], prompt: "停顿1-2秒，再3-4秒" }) + "\n```").plan.duration, 15);
});

test("a plan's resolution is read loosely and shown with its length and ratio", () => {
  const read = (resolution) => splitReply("```plan\n" + plan({ resolution }) + "\n```").plan;
  assert.equal(read("1080P").resolution, "1080p");
  assert.equal(read("2k").resolution, "2K");
  assert.equal(read("720").meta, "视频 · 15 秒 · 9:16 · 720p");
  assert.equal(read("高清").resolution, "", "unknown: the model's default, no note");
});

test("a reply cut off inside its plan, or with unreadable JSON, reports a broken plan", () => {
  const cut = splitReply("好的，方案：\n```plan\n{\"kind\":\"video\",\"title\":\"春日");
  assert.deepEqual(plain(cut), { text: "好的，方案：", broken: true });
  const bad = splitReply("```plan\n{kind: video}\n```");
  assert.equal(bad.broken, true);
  assert.equal(bad.plan, undefined);
  const [, message] = chatMessages([{ id: "c", status: "succeeded", result: "好的，方案：\n```plan\n{\"kind", input: { kind: "chat", prompt: "做" } }]);
  assert.equal(message.broken, true);
  assert.equal(message.plan, undefined);
});

test("Markdown in prose is shown as plain lines", () => {
  assert.equal(plainReply("### 思路\n**开场**要抓人\n- 镜头一\n- 镜头二\n\n\n\n结尾"), "思路\n开场要抓人\n· 镜头一\n· 镜头二\n\n结尾");
});

test("generation cards: status, picture count and a finished video without a cover", () => {
  const messages = plain(chatMessages([
    { id: "img", status: "succeeded", result: "/m/1.png", results: ["/m/1.png", "/m/2.png", "/m/3.png", "/m/4.png"], input: { kind: "image", sessionId: "s" } },
    { id: "vid", status: "succeeded", input: { kind: "video", sessionId: "s" } },
    { id: "q", status: "queued", input: { kind: "video", sessionId: "s" } },
    { id: "f", status: "failed", error: "参考视频超过 15 秒", input: { kind: "video", sessionId: "s" } },
    { id: "other", status: "succeeded", input: { kind: "video" } }, // not from this project's plans
  ]));
  assert.deepEqual(messages.map((m) => [m.text, m.gen.status, m.gen.thumb, m.gen.count]), [
    ["f", "failed", "", 0],
    ["q", "queued", "", 0],
    ["vid", "succeeded", "", 1],
    ["img", "succeeded", "/m/1.png", 4],
  ]);
  const wxml = require("node:fs").readFileSync("pages/agent/parts/gen-card.wxml", "utf8");
  assert.match(wxml, /wx:elif="\{\{item\.gen\.status==='succeeded'\}\}" class="gl gl-20"/); // a kind icon, not the error mark
});

test("plan mentions are renumbered to the materials actually sent", () => {
  const { sentMaterials } = h.service("../pages/agent/plan");
  const assets = [
    { id: "p1", data: { type: "image/png" } },
    { id: "v1", data: { type: "video/mp4" } },
    { id: "p2", data: { type: "image/jpeg" } },
    { id: "p3", data: { type: "image/jpeg" } },
  ];
  const sent = plain(sentMaterials("开场@图片3，中段@视频1，结尾@图片3特写，再看@图片9", assets));
  assert.deepEqual(sent.assets.map((a) => a.id), ["v1", "p3"]);
  assert.equal(sent.prompt, "开场@图片1，中段@视频1，结尾@图片1特写，再看图片9");
  assert.equal(plain(sentMaterials("@图片1 和 @图片10", assets)).assets.length, 1, "图片10 is not 图片1");
  // A mention without its @ (chat models drop it) still sends the picture.
  const bare = plain(sentMaterials("以图片1中这位男士的脸为准，换成@图片 3 的背景，图片12 不存在", assets));
  assert.deepEqual(bare.assets.map((a) => a.id), ["p1", "p3"]);
  assert.equal(bare.prompt, "以@图片1中这位男士的脸为准，换成@图片2 的背景，图片12 不存在");
});

test("a waiting reply shows its seconds; a sent message keeps its attachments", () => {
  const [asked] = plain(chatMessages([{ id: "f", status: "succeeded", result: "好", input: { kind: "chat", prompt: "分析", assets: ["p3"] } }]));
  assert.deepEqual(asked.files, ["p3"]);
  const [plainAsk] = plain(chatMessages([{ id: "n", status: "succeeded", result: "好", input: { kind: "chat", prompt: "你好", assets: [] } }]));
  assert.equal(plainAsk.files, undefined);
  const [, waiting] = chatMessages([{ id: "w", status: "running", createdAt: new Date(Date.now() - 12000).toISOString(), input: { kind: "chat", prompt: "做" } }]);
  assert.equal(waiting.text, "正在构思… 已 12 秒");
});

test("a reply being written shows its prose so far, then a plan placeholder", () => {
  const job = { id: "s", status: "running", input: { kind: "chat", prompt: "做" } };
  const [, early] = plain(chatMessages([job], { s: "好的，**开场**先推门" }));
  assert.equal(early.text, "好的，开场先推门");
  assert.equal(early.streaming, true);
  assert.equal(early.pending, true);
  assert.equal(early.planning, undefined);
  const [, planning] = plain(chatMessages([job], { s: "好的。\n```plan\n{\"kind\":\"vi" }));
  assert.equal(planning.text, "好的。");
  assert.equal(planning.planning, true);
  assert.equal(planning.plan, undefined);
  const [, done] = plain(chatMessages([{ ...job, status: "succeeded", result: "好的" }], { s: "好" }));
  assert.equal(done.streaming, undefined); // the finished reply replaces the partial
});

// Without a plan only the reply's own next steps show (agent-guide.test).
test("plan revisions (缩短到 10 秒…) are offered only under a plan", () => {
  const wxml = require("node:fs").readFileSync("pages/agent/index.wxml", "utf8");
  assert.match(wxml, /index===messages\.length-1&&!busy&&!item\.streaming&&\(item\.plan\|\|item\.next\.length\)\}\}" scroll-x class="follow-ups"/);
  assert.match(wxml, /asks\.merge\(item\.plan\?followUps:item\.next,item\.plan\.asks\)/);
});

test("waiting shows what the server is doing (正在观看视频1…)", () => {
  const [, w] = chatMessages([{ id: "w", status: "running", stage: "正在观看视频1…", createdAt: new Date().toISOString(), input: { kind: "chat", prompt: "分析" } }]);
  assert.equal(w.text, "正在观看视频1…");
});
