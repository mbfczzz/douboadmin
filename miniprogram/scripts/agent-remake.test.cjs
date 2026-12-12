const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const subjects = [
  { kind: "person", name: "女主人", look: "短发，穿针织衫", when: "0–10秒" },
  { kind: "person", name: "男顾客", look: "戴眼镜", when: "2–6秒" },
  { kind: "other", name: "橘猫", look: "白色短毛", when: "3–5秒" },
  { kind: "product", name: "保温杯", look: "红色", when: "1–4秒" },
];
const tap = (dataset = {}) => ({ currentTarget: { dataset } });
const photo = (id) => ({ id, isImage: true, data: { type: "image/png", url: "photo" } });
const clip = (id) => ({ id, isVideo: true, data: { type: "video/mp4", url: "video" } });
const video = clip("a".repeat(32));
const next = () => new Promise((r) => setImmediate(r));
function setup(list = [video, photo("x"), photo("y")]) {
  const h = harness(), page = h.page("agent");
  const service = h.service("hot-breakdown");
  const data = h.service("../pages/agent/materials").materialData([clip("old"), photo("first"), ...list]);
  const session = { id: "p", version: 1, data: { skill: "general", skills: ["remake"], assets: data.materials.map((m) => m.id) } };
  const skills = [{ id: "remake", link: true }];
  page.setData({
    ...data, session, skills, attached: data.materials.slice(2),
    ...h.service("../pages/agent/skills").skillState(skills, ["remake"]),
  });
  const calls = [];
  h.service("request").request = async (path, method, body) => {
    calls.push([path, method, body?.assetId]);
    return { status: "done", result: { subjects } };
  };
  return { h, page, service, calls };
}

test("uploaded video uses the existing owner-scoped breakdown and binds distinct subjects by project numbers", async () => {
  const { h, page, calls } = setup();
  await page.inspectRemake();
  assert.deepEqual(calls, [["/hot/videos/u" + video.id + "/breakdown", "POST", video.id]]);
  assert.equal(page.data.remakeActive, -1);
  assert.ok(page.data.remakeRows.every((s) => !s.pick));
  page.focusSubject(tap({ index: 1 }));
  page.bindSubject(tap({ id: "y" }));
  page.focusSubject(tap({ index: 3 }));
  page.bindSubject(tap({ id: "x" }));
  page.confirmSubjects(tap());
  assert.equal(page.data.remakeOpen, false);
  assert.equal(page.data.remakeSummary, "男顾客 → 图片3、保温杯 → 图片2");
  assert.equal(calls.length, 1, "confirm does not submit a job");
  const { selectedRemake } = h.service("../pages/agent/remake");
  const text = selectedRemake(page);
  assert.match(text, /编辑 @视频2/);
  assert.match(text, /替换人物【男顾客】.*戴眼镜.*2–6秒.*@图片3/);
  assert.match(text, /替换商品【保温杯】.*@图片2/);
  assert.match(text, /女主人、橘猫保持原样/);
  page.setData({ attached: page.data.attached.filter((m) => m.id !== "y") });
  assert.equal(selectedRemake(page), null, "missing image reopens the picker instead of guessing");
});

test("single person is selected, clearing a photo and choosing manual description stay explicit", async () => {
  const { h, page, service } = setup([video, photo("x")]);
  service.rerunBreakdown = async () => ({ subjects: subjects.slice(0, 1) });
  await page.inspectRemake();
  assert.equal(page.data.remakeActive, 0);
  assert.equal(page.data.remakeRows[0].pick, "x");
  page.bindSubject(tap());
  assert.equal(page.data.remakeRows[0].pick, "");
  page.confirmSubjects(tap({ manual: true }));
  assert.equal(h.service("../pages/agent/remake").selectedRemake(page), "");
});

test("multiple originals wait for a choice and a late result never overrides a newer choice", async () => {
  const { page, service } = setup([video, clip("second")]);
  const pending = {};
  service.rerunBreakdown = (_, id) => new Promise((resolve) => { pending[id] = resolve; });
  await page.inspectRemake();
  assert.deepEqual(Object.keys(pending), []);
  const a = page.chooseOriginal(tap({ id: video.id }));
  const b = page.chooseOriginal(tap({ id: "second" }));
  pending.second({ subjects: [subjects[2]] });
  await b;
  pending[video.id]({ subjects });
  await a;
  assert.equal(page.data.remakeRows.length, 1);
  assert.equal(page.data.remakeRows[0].name, "橘猫");
  const stale = page.chooseOriginal(tap({ id: video.id }));
  await page.showSession("");
  pending[video.id]({ subjects });
  await stale;
  assert.equal(page.data.remakeOpen, false);
  assert.equal(page.data.remakeRows.length, 0);
});

test("link shortcut imports once, uses the Douyin breakdown and keeps the user's words", async () => {
  const { h, page, calls } = setup([]);
  const path = [];
  h.api.request = async (url) => {
    path.push(url);
    if (url === "/hot/link") return { id: "7301" };
    if (url.endsWith("/import")) return { id: "j", status: "succeeded", resultAssetId: video.id };
    return video;
  };
  h.service("agent").updateSession = async (_, version, data) => ({ version: version + 1, data });
  page.setData({ prompt: "https://v.douyin.com/x/ 保留对白" });
  await page.useSkillAction(tap({ id: "remake", value: "" }));
  await next();
  assert.equal(page.data.prompt, "保留对白");
  assert.equal(page.data.remakeRows.length, 4);
  assert.deepEqual(calls, [["/hot/videos/7301/breakdown", "POST", video.id]]);
  assert.equal(path.filter((s) => s.endsWith("/import")).length, 1);
});

test("failed or empty recognition can retry, never falls back to a guessed main character", async () => {
  const { page, service } = setup();
  service.rerunBreakdown = async () => { throw new Error("网络不可用"); };
  await page.send();
  await next();
  assert.equal(page.data.remakeProblem, "网络不可用");
  service.rerunBreakdown = async () => ({ subjects: [] });
  await page.chooseOriginal(tap());
  assert.match(page.data.remakeProblem, /没有识别/);
  assert.equal(page.data.remakeSelection, null);
  assert.equal(page.data.prompt, "");
  assert.equal(page.data.busy, false);
});

test("a new photo joins the selected row and only Send submits the mapped chat message", async () => {
  const { page, h } = setup([video, photo("unused"), clip("other")]);
  const sent = [];
  h.api.chooseReferenceFile = async () => ({ path: "local.jpg" });
  h.api.upload = async () => photo("portrait");
  h.service("agent").updateSession = async (_, version, data) => ({
    version: version + 1, data: { ...page.data.session.data, ...data },
  });
  h.service("chat-model").chatModel = async () => ({ id: "vision", name: "模型", referenceTypes: ["image"] });
  h.api.submitInput = async (input) => {
    sent.push(input);
    return { id: "job", input, status: "queued" };
  };
  page.load = async () => {};
  page.setData({ prompt: "保留原声", model: "vision" });
  await page.inspectRemake();
  await page.chooseOriginal(tap({ id: video.id }));
  page.focusSubject(tap({ index: 1 }));
  await page.uploadSubject();
  assert.equal(page.data.remakeRows[1].pick, "portrait");
  assert.equal(page.data.remakeRows[0].pick, "");
  page.confirmSubjects(tap());
  assert.equal(sent.length, 0);
  await page.send();
  assert.equal(sent.length, 1);
  assert.equal(sent[0].kind, "chat");
  assert.deepEqual(Array.from(sent[0].assets), [video.id, "portrait"]);
  assert.match(sent[0].prompt, /编辑 @视频2.*\n替换人物【男顾客】.*@图片3/);
  assert.ok(sent[0].prompt.endsWith("保留原声"));
  assert.equal(page.data.remakeSelection, null);
  assert.equal(page.data.remakeSummary, "");
});

test("adding a video to a remake project opens analysis automatically, ordinary projects do not", async () => {
  for (const pinned of [true, false]) {
    const { page, h, calls } = setup([]);
    if (!pinned) page.setData({ pinnedOn: {} });
    h.service("../utils/work-picker").chooseSource = async () => "album";
    h.api.chooseReferenceFiles = async () => [{ path: "clip.mp4" }];
    h.api.upload = async () => video;
    h.service("agent").updateSession = async (_, version, data) => ({ version: version + 1, data });
    await page.addMaterial(tap({ kind: "video" }));
    await next();
    assert.equal(page.data.remakeOpen, pinned);
    assert.equal(calls.length, pinned ? 1 : 0);
  }
});
