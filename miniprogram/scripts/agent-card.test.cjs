const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");

// A plan's card is ready to be made: it opens on the way the server says is
// best, priced, says who becomes whom in pictures, and keeps the long prompt
// behind a tap. The next steps under a reply are sent, or pick the file.
const refs = { omni_ref: { image: { maxCount: 9, maxSizeMB: 30 }, video: { maxCount: 3, maxSizeMB: 50, maxSeconds: 15 } } };
const card = (id, more) => ({ id, name: id, kind: "video", modes: ["t2v", "omni_ref"], referenceTypes: ["image", "video"], durations: [5, 10, 15], ratios: ["9:16"], resolutions: ["720p"], referenceRules: refs, ...more });
const models = [card("plain"), card("editor", { modes: ["video_edit"], ratios: [], settings: { remakeVideoEditEnabled: true } })];
const reply = (more = {}) => "换好了。\n```plan\n" + JSON.stringify({ kind: "video", title: "换人", prompt: "编辑@视频1，把女主换成@图片1", editVideo: "@视频1", editMode: true, duration: 10, shots: [],
  faceReplacement: { videoMode: "motion", faces: [{ role: "女主", image: "@图片1" }] }, ...more }) + "\n```";
const tap = (dataset) => ({ currentTarget: { dataset } });
let n = 0;

async function open(result, settle = true) {
  const h = harness(), source = "card" + ++n, quoted = [];
  const materials = [{ id: "girl", data: { type: "image/jpeg", size: 1000, url: "/girl.jpg" } }, { id: source, data: { type: "video/mp4", size: 2000, url: "/a.mp4", duration: 9 } }];
  await h.api.signIn();
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1], ok = (data) => o.success({ statusCode: 200, data });
    if (path === "/config") return ok({ models });
    if (path === "/agent/edit-options/" + source) return ok({ seconds: 10, models: { editor: 2 } });
    if (path === "/jobs/quote") return quoted.push(o.data), ok({ units: 600, billingEnabled: true });
    return ok({ items: [], total: 0 });
  };
  const page = h.page("agent");
  const { materialData } = h.service("../pages/agent/materials");
  const show = (id, text, prompt = "把女主换成图片1") => page.setData({ messages: h.service("../utils/chat").chatMessages([{ id, status: "succeeded", result: text, input: { kind: "chat", prompt } }]) });
  page.setData({ session: { id: "s1", version: 1, data: { title: "换人", skill: "general", assets: [] }, assets: [] }, ...materialData(materials) });
  show("a", result);
  if (settle) await page.priceLatest();
  return { h, page, quoted, show };
}

test("the card opens on the way its plan says is best, priced, with the others a tap away", async () => {
  for (const [prefer, mode, model] of [["edit", "video_edit", "editor"], ["ref", "omni_ref", "plain"]]) {
    const { page, quoted } = await open(reply({ prefer }));
    assert.equal(page.data.planModes.aa, prefer);
    assert.equal(page.data.planModel, model);
    assert.equal(page.data.planPrice.text, "6 积分");
    assert.deepEqual([quoted.length, quoted[0].mode], [1, mode], "priced once, in that way");
    const other = prefer === "edit" ? "ref" : "edit";
    await page.selectMode(tap({ id: "aa", mode: other }));
    assert.equal(page.data.planModes.aa, other);
    await page.priceLatest(true);
    assert.equal(page.data.planModes.aa, other, "what the user chose stays");
    page.onUnload();
  }
});

test("a plan that does not say, or says it wrongly, asks as before; one of a new video has no ways", async () => {
  for (const more of [{}, { prefer: "ask" }, { prefer: 1 }]) {
    const { page, quoted } = await open(reply(more));
    assert.equal(page.data.planModes.aa, "ask");
    assert.equal(quoted.length, 0);
    page.onUnload();
  }
  const { page } = await open(reply({ prefer: "edit", editMode: false, editVideo: "", faceReplacement: undefined, prompt: "女孩走进咖啡店，端起奶茶" }));
  assert.deepEqual({ ...page.data.planModes }, {});
  assert.equal(page.data.messages.at(-1).plan.prefer, undefined);
  page.onUnload();
});

test("an earlier plan opened again is on its best way too, to be read and used", async () => {
  const { h, page } = await open(reply({ prefer: "edit" }), false), { chatMessages } = h.service("../utils/chat");
  const turn = (id, more) => ({ id, status: "succeeded", result: reply(more), input: { kind: "chat", prompt: "把女主换成图片1" } });
  page.setData({ messages: chatMessages([turn("new", { prefer: "ref" }), turn("old", { prefer: "edit" })]) });
  await page.priceLatest();
  assert.deepEqual({ ...page.data.planModes }, { newa: "ref" });
  page.togglePlan(tap({ id: "olda" }));
  assert.deepEqual({ ...page.data.planModes }, { newa: "ref", olda: "edit" });
  assert.equal(page.data.expanded.olda, true);
  page.setData({ planModes: {} });
  h.wx.navigateTo = () => {};
  page.use(tap({ id: "olda" }));
  assert.equal(h.storage.get("edit-draft").mode, "video_edit", "去编辑页精调 in that way");
  page.onUnload();
});

test("参考模式 recommended: its card has no doubt beside 推荐, the dialog says what is not promised", async () => {
  const face = { faceSwap: true };
  for (const [prefer, card, dialog] of [["ref", undefined, /不保证完全一致/], [undefined, /可能不成功/, /可能不成功/]]) {
    const { h, page } = await open(reply({ prefer, ...face })), told = [];
    h.api.submitInput = async (input, _c, _q, details) => (told.push(details.notes.join("；")), { id: "j", input });
    page.load = async () => {};
    page.poll = () => {};
    if (!prefer) await page.selectMode(tap({ id: "aa", mode: "ref" }));
    card ? assert.match(page.data.planPrice.note, card) : assert.equal(page.data.planPrice.note, "");
    await page.generatePlan(tap({ id: "aa" }));
    assert.match(told[0], dialog);
    page.onUnload();
  }
});

test("仅用编辑模式 shows only where the plan has one video to edit", async () => {
  const fresh = { editMode: false, editVideo: "", faceReplacement: undefined };
  for (const [prompt, edit] of [["女孩走进咖啡店，端起奶茶", undefined], ["女孩参考@图片1，走进咖啡店", undefined], ["参考@视频1 的运镜，拍一杯奶茶", true]]) {
    const { page, show } = await open(reply({ ...fresh, title: "奶茶", prompt }), false);
    show("a", reply({ ...fresh, title: "奶茶", prompt }), "拍一条奶茶广告");
    await page.priceLatest();
    assert.equal(page.data.planPrice.edit, edit, prompt);
    page.onUnload();
  }
  assert.match(fs.readFileSync("pages/agent/index.wxml", "utf8"), /wx:elif="\{\{planPrice\.edit&&planPrice\.id===item\.id\}\}" class="review-row">\s*<text class="ref-check-link">仅用编辑模式/);
});

test("who becomes whom is read from the plan, for a card that changes a video", () => {
  const { splitReply } = harness().service("../utils/agent-plan");
  const swaps = (more) => JSON.parse(JSON.stringify(splitReply(reply(more)).plan.swaps ?? null));
  const faces = (list) => ({ faceReplacement: { faces: list } });
  assert.deepEqual(swaps(), [{ role: "女主", image: "图片1" }]);
  assert.deepEqual(swaps(faces([{ role: "女主", image: "@图片1" }, { role: "穿白衬衫的男生", image: "图片 2" }])), [{ role: "女主", image: "图片1" }, { role: "穿白衬衫的男生", image: "图片2" }]);
  assert.deepEqual(swaps(faces([{ role: "", image: "@图片1" }, { role: "女主", image: "她" }, null, "x"])), [], "nothing to show: the prompt is");
  assert.equal(swaps({ faceReplacement: undefined }), null);
  assert.equal(swaps({ editMode: false }), null, "a plan of a new video");
});

test("the ways and the card's kind come from one list, 推荐 on the best", () => {
  const code = fs.readFileSync("pages/agent/composer.wxs", "utf8"), module = { exports: {} };
  new Function("module", code)(module);
  const { ways, kind } = module.exports;
  assert.deepEqual(ways(false).map((w) => w.id), ["ref", "edit"]);
  assert.deepEqual(ways(true).map((w) => w.name), ["参考模式", "编辑模式", "复刻模式"]);
  assert.deepEqual(["ref", "edit", "recast", "ask", undefined].map((m) => kind(m, "视频 · 10 秒")), ["视频 · 参考模式", "视频 · 编辑模式", "视频 · 复刻模式", "视频", "视频 · 10 秒"]);
  const wxml = fs.readFileSync("pages/agent/index.wxml", "utf8");
  assert.match(wxml, /wx:if="\{\{item\.plan\.prefer===way\.id\}\}" class="mode-best">推荐</);
  assert.match(wxml, /class="plan-prompt" data-id="\{\{item\.id\}\}" bindtap="inspectPlan"/, "the start of the prompt opens the whole of it");
});

// The next steps under a reply.
async function talk(result) {
  const { h, page } = await open(result, false), sent = [], errors = [], picked = [];
  h.api.error = (e) => errors.push(e.message);
  h.service("chat-model").chatModel = async () => ({ id: "chat", referenceTypes: ["image"] });
  h.api.submitInput = async (input) => (sent.push(input), { id: "j" + sent.length, input, status: "queued" });
  page.load = async () => {};
  page.poll = () => {};
  page.setData({ model: "chat" });
  page.addMaterial = async (e) => {
    picked.push(e.currentTarget.dataset.kind);
    if (page.file) page.setData({ attached: [...page.data.attached, page.file] });
  };
  return { h, page, sent, errors, picked, follow: (value) => page.nextStep(tap({ value })) };
}
const photo = { id: "new", label: "图片2", isImage: true }, clip = { id: "clip", label: "视频2", isVideo: true }, sound = { id: "s", label: "音频1", isAudio: true };

test("a next step is sent with one tap, and only once", async () => {
  const { page, sent, follow } = await talk("要换谁？\n接下来：换女主｜换男主");
  await Promise.all([follow("换女主"), follow("换女主")]);
  assert.deepEqual(sent.map((i) => [i.prompt, i.assets.length, i.sessionId]), [["换女主", 0, "s1"]]);
  assert.equal(page.data.prompt, "", "the composer is left alone");
  page.onUnload();
});

test("a next step joins what is being written, and one to be finished is left to the user", async () => {
  const { page, sent, follow } = await talk("要换谁？");
  page.setData({ prompt: "背景换成海边" });
  await follow("换女主");
  assert.equal(page.data.prompt, "背景换成海边 换女主");
  assert.equal(page.data.undoQuick, true);
  page.setData({ prompt: "", attached: [photo] });
  await follow("换女主");
  assert.equal(page.data.prompt, "换女主", "with a picture waiting it is not sent without it");
  for (const value of ["台词改成：", "店名是…"]) {
    page.setData({ prompt: "", attached: [] });
    await follow(value);
    assert.equal(page.data.prompt, value);
  }
  page.setData({ prompt: "", attached: [], editing: "q1" });
  await follow("换女主");
  assert.equal(page.data.prompt, "换女主");
  assert.equal(sent.length, 0);
  page.onUnload();
});

test("上传… picks the file, and the words for it are ready to be sent", async () => {
  const { page, sent, picked, follow } = await talk("还差一张照片。\n接下来：上传正脸照｜先不换人");
  await follow("上传正脸照");
  assert.equal(page.data.prompt, "", "nothing was picked");
  for (const [value, kind, file, words] of [["上传正脸照", "image", photo, "按刚才说的，就用这张图"], ["上传要用的视频", "video", clip, "按刚才说的，就用这段视频"], ["上传一段录音", "audio", sound, "按刚才说的，就用这段音频"]]) {
    page.setData({ prompt: "", attached: [] });
    page.file = file;
    await follow(value);
    assert.equal(picked.at(-1), kind);
    assert.equal(page.data.prompt, words);
  }
  page.setData({ prompt: "用她的照片", attached: [] });
  await follow("上传正脸照");
  assert.equal(page.data.prompt, "用她的照片", "the user's own words stay");
  assert.equal(sent.length, 0, "never sent unseen");
  page.onUnload();
});

test("a new picture for the plan at hand says what it is for", async () => {
  const { page, follow } = await talk(reply({ prefer: "edit" }));
  assert.deepEqual(Array.from(page.data.messages.at(-1).plan.asks), ["上传女主的新照片", "背景也换一个", "不要字幕"]);
  page.file = photo;
  await follow("上传女主的新照片");
  assert.equal(page.data.prompt, "女主换成@图片2");
  page.onUnload();
  const { splitReply } = harness().service("../utils/agent-plan"), asks = (faceReplacement) => Array.from(splitReply(reply({ faceReplacement })).plan.asks);
  assert.deepEqual(asks({ faces: ["女主", "男主", "店员"].map((role, i) => ({ role, image: "@图片" + (i + 1) })) }).slice(0, 3), ["上传女主的新照片", "上传男主的新照片", "背景也换一个"]);
  assert.deepEqual(asks(undefined), ["上传新的参考图", "背景也换一个", "不要字幕"], "a change with nobody put in");
  const thing = await talk(reply({ faceReplacement: undefined }));
  thing.page.file = photo;
  await thing.follow("上传新的参考图");
  assert.equal(thing.page.data.prompt, "参考图换成这张");
  thing.page.onUnload();
});

test("a file sent without a word is what the last reply asked for, else it is looked at", async () => {
  for (const [result, files, words] of [
    ["还差一张照片。\n接下来：上传正脸照", [photo], "按刚才说的，就用这张图"], ["要改哪一段？\n接下来：就用@视频1｜上传要用的视频", [clip, photo], "按刚才说的，就用这段视频"],
    ["还差配乐。\n接下来：上传一段配乐", [sound], "按刚才说的，就用这段音频"], ["你好，想做什么？", [photo], "分析这张图片"], ["你好，想做什么？", [clip], "分析这个视频"], [reply(), [photo], "分析这张图片"],
  ]) {
    const { page, sent } = await talk(result);
    page.setData({ prompt: "", attached: files });
    await page.send();
    assert.equal(sent[0]?.prompt, words, result);
    page.onUnload();
  }
  const { page, sent, errors } = await talk("你好，想做什么？");
  page.setData({ prompt: "", attached: [sound] });
  await page.send();
  assert.equal(sent.length, 0);
  assert.match(errors[0], /这段音频怎么用/);
  page.onUnload();
});

test("the price on the bar covers a tapped step: no dialog for it", async () => {
  const { h, page } = await open("好的。", false), lengths = [];
  h.service("request").request = async (path, method, input) => (lengths.push(input.prompt.length), { units: 50, billingEnabled: true, perToken: true });
  page.setData({ model: "chat", prompt: "" });
  await page.refreshChatPrice();
  page.setData({ prompt: "好" });
  await page.refreshChatPrice();
  assert.deepEqual(lengths, [30, 1], "nothing written: as long as a step can be");
  page.onUnload();
});
