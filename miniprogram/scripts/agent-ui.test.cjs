const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

test("a skill starts a project and fills the composer; replies copy in one tap", async () => {
  const h = harness(),
    page = h.page("agent"),
    copied = [];
  await h.api.signIn();
  h.wx.request = (o) => o.success({ statusCode: 201, data: { id: "p1", version: 1, data: { title: "商品带货视频", skill: o.data.skill, assets: [] } } });
  page.setData({ skills: [{ id: "product", name: "商品带货视频", hint: "上传商品图", icon: "shop", kind: "video", starter: "帮我做一条 15 秒的商品种草视频，突出" }] });
  await page.newProject({ currentTarget: { dataset: { id: "product" } } });
  assert.equal(page.data.session.id, "p1");
  assert.equal(page.data.prompt, "帮我做一条 15 秒的商品种草视频，突出");
  assert.equal(page.data.projects[0].id, "p1");
  page.focusComposer(); // tapped to write on: the box is outlined
  assert.equal(page.data.typing, true);
  page.blur();
  assert.equal(page.data.typing, false);
  h.wx.setClipboardData = (o) => copied.push(o.data);
  page.copy({ currentTarget: { dataset: { text: "镜头 1：清晨街角" } } });
  assert.deepEqual(copied, ["镜头 1：清晨街角"]);
});

test("script replies split into shot labels; failures offer to edit the question", () => {
  const h = harness(),
    { chatMessages } = h.service("../utils/chat"), { replyLines } = h.service("../utils/reply-lines");
  assert.deepEqual(JSON.parse(JSON.stringify(replyLines("镜头 1（0–3 秒）：清晨街角\n\n【结尾】字幕：开业啦\n普通一句", ""))), [
    { label: "镜头 1（0–3 秒）", text: "清晨街角" },
    { label: "", text: "" },
    { label: "结尾", text: "字幕：开业啦" },
    { label: "", text: "普通一句" },
  ]);
  const [, failed] = chatMessages([{ id: "j", status: "failed", error: "模型繁忙", input: { kind: "chat", prompt: "写个脚本" } }]);
  assert.equal(failed.failed, true);
  assert.equal(failed.text, "模型繁忙");
  assert.equal(failed.lines.length, 0);
  const page = h.page("agent");
  page.retry({ currentTarget: { dataset: { prompt: failed.prompt } } });
  assert.equal(page.data.prompt, "写个脚本");
  assert.equal(page.data.followUps.length, 0); // no fixed video chips; they come from the plan
});

test("quick revisions fit the plan: no 秒 or 开场 for a picture, and never its current orientation", () => {
  const { planAsks, splitReply } = harness().service("../utils/agent-plan");
  const plain = (v) => JSON.parse(JSON.stringify(v));
  const image = { kind: "image", title: "关羽动漫形象", duration: 5, ratio: "9:16", prompt: "p", shots: [] };
  assert.deepEqual(plain(planAsks(image)), ["换一个构图", "换一种画风", "改成横版 16:9"]);
  assert.deepEqual(plain(planAsks({ ...image, ratio: "16:9" })), ["换一个构图", "换一种画风", "改成竖版 9:16"]);
  const video = { ...image, kind: "video", duration: 15 };
  assert.deepEqual(plain(planAsks(video)), ["缩短到 10 秒", "换一个开场", "改成横屏"]);
  assert.deepEqual(plain(planAsks({ ...video, duration: 8, ratio: "16:9" })), ["加长到 15 秒", "换一个开场", "改成竖屏"]);
  const reply = splitReply('说明\n```plan\n{"kind":"image","title":"关羽","ratio":"9:16","prompt":"国风关羽半身像"}\n```');
  assert.ok(!reply.plan.asks.some((a) => /秒|开场/.test(a)));
});

test("去编辑页精调 and 确认生成 carry the plan's shots and 台词 when its prompt is only a summary", () => {
  const h = harness();
  const { planPrompt, sentMaterials } = h.service("../pages/agent/plan");
  const plan = { kind: "video", title: "宝藏小馆", duration: 15, ratio: "9:16", prompt: "探店短视频，暖色调。", shots: [
    { time: "0-3秒", scene: "展示小店门头，镜头推入", asset: "图片2", line: "谁懂啊！藏在巷子里的宝藏小馆" },
    { time: "3-6秒", scene: "店内环境与明档", asset: "", line: "" },
  ] };
  const text = planPrompt(plan);
  // A summary carries its shots in order, never with seconds (the guide: 0-3秒 is unstable).
  assert.match(text, /^探店短视频，暖色调。\n分镜：\n镜头1：展示小店门头，镜头推入（用@图片2），台词：“谁懂啊！藏在巷子里的宝藏小馆”\n镜头2：店内环境与明档$/);
  // The project's 图片2 alone is the editor's @图片1.
  const pic = (id) => ({ id, data: { type: "image/jpeg", url: "u" } });
  const sent = sentMaterials(text, [pic("p1"), pic("p2")]);
  assert.deepEqual(sent.assets.map((a) => a.id), ["p2"]);
  assert.match(sent.prompt, /（用@图片1）/);
  // A prompt that already walks through the shots and lines is left as it is.
  const full = { ...plan, prompt: "0-3秒 门头（@图片2），台词谁懂啊！藏在巷子里的宝藏小馆；3-6秒 店内" };
  assert.equal(planPrompt(full), full.prompt);
  assert.equal(planPrompt({ ...plan, shots: [] }), plan.prompt);
  // An edit is never split into shots, however short it is.
  const edit = { ...plan, prompt: "编辑@视频1。杯子改成白色的。", shots: [{ time: "0-3秒", scene: "原片开场的杯子特写，一只手从画面右侧伸入拿起杯子", asset: "图片1", line: "" }, { time: "3-6秒", scene: "女孩喝一口", asset: "", line: "" }] };
  assert.equal(planPrompt(edit), edit.prompt);
  // A paragraph missing a material says where it goes (no 镜头N to point at).
  const missing = { ...plan, prompt: "小店门头在巷子深处，镜头缓慢推入，店主笑着招呼，店内明档热气腾腾，客人排着队。", shots: [{ time: "0-3秒", scene: "门头", asset: "", line: "" }, { time: "3-6秒", scene: "明档", asset: "图片1", line: "" }] };
  assert.match(planPrompt(missing), /\n分镜：\n明档（用@图片1）$/);
  // One full paragraph (the current contract) gets no timed shots after it.
  const paragraph = { ...plan, prompt: "@图片2 的小店门头在巷子深处，镜头缓慢推入，店主笑着说“谁懂啊！藏在巷子里的宝藏小馆”，店内明档热气腾腾。" };
  assert.equal(planPrompt(paragraph), paragraph.prompt);
  // …unless a shot's material is not in it: then the shots go along, naming it.
  const unnamed = { ...full, shots: [{ time: "0-3秒", scene: "门头", asset: "图片1", line: "" }] };
  assert.match(planPrompt(unnamed), /（用@图片1）/);
  assert.equal(planPrompt({ ...unnamed, prompt: full.prompt + "，用@图片1" }), full.prompt + "，用@图片1");
  assert.equal(planPrompt({ ...unnamed, prompt: full.prompt + "，图片10" }).includes("（用@图片1）"), true, "图片10 is not 图片1");
});

test("remake keeps each material in its role when copied or sent and fills only missing dialogue", () => {
  const h = harness();
  const { planText } = h.service("../utils/agent-plan");
  const { planPrompt, sentMaterials } = h.service("../pages/agent/plan");
  const prompt = "【素材分工】女主的脸以@图片2为准，猫的外观以@图片1为准。@视频1仅参考动作和机位，@音频1仅参考语气。\n0–2 秒：女主问猫：“想变成人吗？”\n2 至 5 秒：女主转头微笑，猫开口答话。";
  const plan = { kind: "video", title: "女主和猫", duration: 5, ratio: "9:16", prompt, shots: [
    { time: "0-2秒", scene: "女主问猫", asset: "图片2", line: "想变成人吗？" },
    { time: "2-5秒", scene: "女主转头微笑", asset: "图片1", line: "不想，要上班" },
  ] };
  const expected = prompt + "\n分镜：\n2-5秒：台词：“不想，要上班”";
  assert.equal(planPrompt(plan), expected);
  assert.ok(planText(plan).endsWith(expected));
  assert.equal(planPrompt({ ...plan, prompt: prompt + "台词：“不想，要上班”" }), prompt + "台词：“不想，要上班”");
  const assets = ["video/mp4", "audio/mpeg", "image/png", "image/jpeg"].map((type, index) => ({ id: `ref-${index}`, data: { type } }));
  const sent = sentMaterials(planPrompt(plan), assets);
  assert.equal(sent.prompt, expected);
  assert.deepEqual(Array.from(sent.assets, (a) => a.id), assets.map((a) => a.id));
});
