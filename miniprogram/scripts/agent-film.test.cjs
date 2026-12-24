const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { harness } = require("./harness.cjs");

const plain = (v) => JSON.parse(JSON.stringify(v));
const tap = (dataset) => ({ currentTarget: { dataset } });
const settle = async () => { for (let i = 0; i < 12; i++) await new Promise(setImmediate); };
const film = { title: "雨夜归人", parts: [{ at: "相遇" }, { at: "误会" }, { at: "和好" }] };
const body = (fields) => "好，接着往下拍。\n```plan\n" + JSON.stringify(fields) + "\n```";
const part2 = { kind: "video", title: "误会", duration: 15, ratio: "9:16", part: 2, film, from: "a1", fromAt: 12.44,
  prompt: "【衔接】以@图片2为首帧，从这个画面继续。\n【动作】她转身。人物长相以@图片1为准。", shots: [] };
const made = (id, input = {}, more = {}) => ({ id, status: "succeeded", resultAssetId: "asset-" + id, thumbnailUrl: "t.jpg", input: { kind: "video", sessionId: "p", prompt: "拍", assets: [], ...input }, ...more });
const reply = (id, result) => ({ id, status: "succeeded", result, input: { kind: "chat", prompt: "接着拍", sessionId: "p", assets: [] } });
const picture = (id) => ({ id, version: 1, data: { type: "image/jpeg", size: 1000, url: "/m/" + id + ".jpg" } });
const model = (id, durations = [15]) => ({ id, kind: "video", name: id, modes: ["omni_ref"], referenceTypes: ["image"], durations, ratios: ["9:16"], resolutions: ["720p"] });

test("a part's card says which part it is, where its first picture is from, and shows that picture", () => {
  const h = harness(), { chatMessages } = h.service("../utils/chat");
  const [, answer] = plain(chatMessages([reply("r", body(part2))]));
  assert.deepEqual([answer.plan.part, answer.plan.parts, answer.plan.film, answer.plan.lead], [2, 3, "雨夜归人", "图片2"]);
  assert.equal(answer.plan.meta, "第 2/3 段 · 15 秒 · 9:16");
  assert.equal(answer.plan.join, "首帧已取好：第 1 段第 12.4 秒的画面");
  // Its words name no picture, but a shot of it does: that one is shown; with neither, none.
  const shot = { ...part2, prompt: "【动作】她转身。", shots: [{ time: "0-5秒", scene: "她转身", asset: "图片3" }] };
  const leads = [shot, { ...shot, shots: [] }].map((fields) => plain(chatMessages([reply("r", body(fields))]))[1].plan.lead);
  assert.deepEqual(leads, ["图片3", ""]);
  const { splitReply } = h.service("../utils/agent-plan");
  const plan = (fields) => splitReply(body({ ...part2, ...fields })).plan;
  assert.equal(plan({ fromAt: undefined }).join, "首帧已取好：第 1 段的最后一帧");
  assert.equal(plan({ part: 1, from: undefined, fromAt: undefined }).join, undefined);
  assert.equal(plan({ part: undefined, film: undefined, fromAt: undefined }).join, undefined, "no part: an older plan");
  assert.equal(plan({ editMode: true, editVideo: "视频1" }).part, undefined, "an edit is no part");
});

test("a finished part goes on to the next, a new version of it too, the last one to the whole film", async () => {
  const h = harness(), p = h.page("agent"), { chatMessages } = h.service("../utils/chat"), said = [];
  h.service("chat-model").chatModel = async () => ({ id: "chat", name: "豆包" });
  h.api.submitInput = async (input) => (said.push(plain(input)), { id: "t" + said.length, status: "succeeded", input });
  p.load = p.loadModels = async () => undefined;
  p.setData({ session: { id: "p", version: 1, data: { assets: [] }, assets: [] }, prompt: "写到一半" });
  const messages = chatMessages([
    made("third", { part: 3 }),
    made("titled", { kind: "mix", prompt: "加字幕", assets: ["asset-one"], mix: { style: "post", post: { clips: [{ asset: 0 }], subtitles: {} } } }),
    made("cleaned", { kind: "mix", prompt: "去字幕", assets: ["asset-titled"], mix: { style: "post", post: { clips: [{ asset: 0 }], erase: true } } }),
    made("one", { part: 1 }), made("other"), reply("r", body({ ...part2, part: 1, from: undefined })),
  ].slice().reverse().sort(() => 0).reverse());
  p.setData({ messages });
  const gens = Object.fromEntries(plain(messages).filter((m) => m.gen).map((m) => [m.id, m.gen]));
  assert.deepEqual([gens.oneg.part, gens.oneg.parts, gens.otherg.part], [1, 3, undefined]);
  await p.goOn(tap({ id: "oneg" }));
  await p.goOn(tap({ id: "otherg" }));
  await p.goOn(tap({ id: "thirdg" }));
  assert.deepEqual(said.map((s) => [s.prompt, s.about, s.assets]), [
    ["接着第1段往下拍", "asset-one", []], ["接着这条视频往下拍", "asset-other", []], ["把这个项目里的视频按顺序拼成完整一部", undefined, []],
  ]);
  assert.equal(p.data.prompt, "写到一半");
  // With the outline on an older page, how many parts there are is not known: a part is not taken for the last.
  const late = chatMessages([made("third", { part: 3 }), made("second", { part: 2 })]);
  p.setData({ messages: late });
  assert.deepEqual(plain(late).filter((m) => m.gen).map((m) => [m.gen.part, m.gen.parts]), [[2, undefined], [3, undefined]]);
  await p.goOn(tap({ id: "thirdg" }));
  assert.deepEqual([said.at(-1).prompt, said.at(-1).about], ["接着第3段往下拍", "asset-third"]);
});

test("a new version keeps its part and its subtitles until they are taken off", () => {
  const { chatMessages } = harness().service("../utils/chat");
  const post = (id, of, prompt, edit) => made(id, { kind: "mix", prompt, assets: [of], mix: { style: "post", post: { clips: [{ asset: 0 }], ...edit } } });
  const jobs = [made("v", { part: 2 }), post("a", "asset-v", "加字幕", { subtitles: {} }), post("b", "asset-a", "配乐", {}), post("c", "asset-b", "去字幕", { erase: true })];
  const cards = plain(chatMessages(jobs.reverse())).map((m) => [m.gen.part, !!m.gen.titled, m.gen.steps]);
  assert.deepEqual(cards, [[2, false, undefined], [2, true, "加字幕"], [2, true, "配乐"], [2, false, "去字幕"]].map((c) => c.map((v) => v)));
});

test("a new part's picture is read into the project once, then priced with the drama's own model", async () => {
  const h = harness(), p = h.page("agent"), cfg = h.service("../utils/config-cache"), agent = h.service("agent"), quotes = [];
  await h.api.signIn();
  let reads = 0;
  cfg.loadConfig = async () => ({ models: [model("best"), model("before"), model("long", [30])] });
  agent.sessionDetail = async () => (reads++, { id: "p", version: 2, data: { title: "长剧", skill: "general", skills: [], assets: ["f", "g"] }, assets: [picture("f"), picture("g")] });
  h.wx.request = (o) => { if (o.url.endsWith("/jobs/quote")) quotes.push(plain(o.data)); o.success({ statusCode: 200, data: { units: 500, billingEnabled: true } }); };
  const { materialData } = h.service("../pages/agent/materials"), { editorAsset } = h.service("../utils/editor-assets");
  p.setData({ session: { id: "p", version: 1, data: { assets: ["f"] }, assets: [] }, ...materialData([editorAsset(picture("f"))]) });
  p.history = [made("one", { part: 1, model: "before" })];
  p.setData({ messages: h.service("../utils/chat").chatMessages([reply("r", body(part2))]) });
  await p.priceLatest();
  await settle();
  assert.deepEqual([reads, p.data.materials.length, quotes.length], [1, 2, 1]);
  assert.deepEqual([quotes[0].model, quotes[0].part, quotes[0].assets.length, p.data.planPrice.text], ["before", 2, 2, "5 积分"]);
  // A material that is really gone is said, not read for again and again.
  p.setData({ messages: h.service("../utils/chat").chatMessages([reply("s", body({ ...part2, prompt: "以@图片9为首帧" }))]) });
  await p.priceLatest();
  await p.priceLatest();
  assert.equal(reads, 2);
  assert.match(p.data.planPrice.note, /图片9不在本项目/);
});

test("the drama's model gives way when it cannot make the next part's length", () => {
  const { planChoice } = harness().service("../pages/agent/plan");
  const plan = { kind: "video", duration: 30, ratio: "9:16", prompt: "@图片1里的她转身", shots: [], part: 3 }, files = [picture("f")];
  const models = [model("long", [30]), model("before"), model("also", [30, 60])];
  assert.equal(planChoice(plan, models, files, "", "before").model.id, "long");
  assert.equal(planChoice(plan, models, files, "", "also").model.id, "also");
  assert.equal(planChoice({ ...plan, part: undefined }, models, files, "", "also").model.id, "long");
  assert.equal(planChoice(plan, models, files, "long", "also").model.id, "long", "the card's own choice wins");
});

test("a question edited after 接着拍 is still about that video", async () => {
  const h = harness(), p = h.page("agent"), sent = [];
  h.service("chat-model").chatModel = async () => ({ id: "chat", name: "豆包" });
  h.api.submitInput = async (input) => (sent.push(plain(input)), { id: "n", status: "succeeded", input });
  p.load = p.loadModels = async () => undefined;
  p.setData({ session: { id: "p", version: 1, data: { assets: [] }, assets: [] } });
  p.history = [{ id: "q", status: "succeeded", input: { kind: "chat", sessionId: "p", prompt: "接着第1段往下拍", assets: [], about: "asset-one" } }];
  p.editMessage(tap({ id: "qu" }));
  p.setData({ prompt: "接着第1段往下拍，节奏快一点" });
  await p.send();
  assert.deepEqual([sent[0].about, sent[0].revises], ["asset-one", "q"]);
});

test("the project is named after the drama, and the skill has a picture", () => {
  assert.match(fs.readFileSync("pages/agent/session.ts", "utf8"), /title: plan\.film \|\| plan\.title/);
  const { skillIcons } = harness().service("../pages/agent/skill-art");
  assert.ok(skillIcons.series);
});
