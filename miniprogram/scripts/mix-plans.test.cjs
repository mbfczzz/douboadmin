const test = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const settings = {
  enabled: true, autoFilm: true, storyboard: true, planQueue: true, distinctBatch: true, maxVariants: 5,
  model: { id: "ai-mix", durations: [15, 30], resolutions: ["720p"], ratios: ["9:16"] },
  voiceModels: [{ id: "tts", voices: ["清亮"], name: "配音" }],
};
const assets = [
  { id: "a", isImage: false, data: { type: "video/mp4", name: "门口", duration: 20, url: "/v" } },
  { id: "b", isImage: true, data: { type: "image/png", name: "窗边", url: "/b" } },
];
const settle = () => new Promise((r) => setTimeout(r, 5));
const made = { versions: [{ name: "亮点先行", voice: "清亮", frames: ["/f.jpg", ""],
  board: { scenes: [{ asset: 1, start: 2, seconds: 3, text: "门口" }, { asset: 2, start: 0, seconds: 2, text: "窗边" }] } }] };

async function ready(name) {
  const h = harness(), page = h.page(name), errors = [], sent = [];
  await h.api.signIn();
  h.api.error = (e) => errors.push(e.message);
  const state = { lost: false };
  h.api.request = async (path, method, data, key) => {
    if (path === "/mix/config") return { ...settings };
    if (path.startsWith("/assets/")) return assets.find((a) => path.endsWith("/" + a.id));
    if (path.startsWith("/mix/plans/")) return made;
    sent.push({ path, data, key });
    if (state.lost) throw new Error("网络不稳定");
    if (path === "/mix/plans") return { id: "plan-job" };
    return made;
  };
  return { h, page, errors, sent, state };
}

test("看方案 goes to the task queue, and a lost answer is asked again under the same key", async () => {
  const { page, sent, state, errors } = await ready("mix");
  await page.load();
  page.setData({ assets, choosing: true, planCount: 3 });
  state.lost = true;
  await page.previewPlans();
  state.lost = false;
  await page.previewPlans();
  assert.deepEqual(sent.map((s) => s.path), ["/mix/plans", "/mix/plans"]);
  assert.equal(sent[0].key, sent[1].key);
  assert.equal(errors.length, 1);
  assert.deepEqual([sent[1].data.count, page.data.plans.length, page.data.planning], [3, 0, false]);
  await page.previewPlans();
  assert.notEqual(sent[2].key, sent[1].key);
});

test("an older server still plans in place, and one plan is changed in place", async () => {
  const old = await ready("mix");
  await old.page.load();
  old.page.setData({ assets, choosing: true, config: { ...settings, planQueue: undefined } });
  await old.page.previewPlans();
  assert.equal(old.sent[0].path, "/mix/boards");
  assert.equal(old.page.data.plans.length, 1);
  old.page.setData({ config: { ...settings }, change: "节奏快一点" });
  await old.page.previewPlans();
  assert.equal(old.sent[1].path, "/mix/boards");
});

test("a finished task opens its plans with the settings and pictures it had", async () => {
  const { h, page, errors, sent } = await ready("mix");
  h.storage.set("mix-draft", { kind: "import", purpose: "mixplan", prompt: "突出门头", assets: ["a", "b"], ratio: "9:16",
    resolution: "720p", duration: 15, voice: "清亮", model: "ai-mix",
    mix: { style: "auto", narration: true, captions: true, keepOriginalAudio: true, ttsModel: "tts", musicVolume: 0.2, plans: { count: 3, groups: [1, 0] } } });
  page.onLoad({ plans: "plan-job" });
  page.onShow();
  await settle();
  assert.deepEqual(errors, []);
  const d = page.data;
  assert.deepEqual([d.plans.length, d.picked, d.brief, d.planCount, d.roles.a, d.planning, d.choosing], [1, 1, "突出门头", 3, 1, false, true]);
  assert.deepEqual([d.shots[0].src, d.shots[1].src, d.planNames.length], ["/f.jpg", "https://mbygkj.com/b", 2]);
  h.api.submitInput = async (input) => (sent.push(input), { id: "film" });
  await page.generate();
  assert.deepEqual(errors, []);
  const input = sent.at(-1);
  assert.deepEqual([input.kind, input.purpose, input.mix.plans, input.mix.board.scenes.length], ["mix", undefined, undefined, 2]);
});

test("the queue names the task and its detail opens the plans", async () => {
  const { h, page } = await ready("task-detail");
  const job = { id: "plan-job", status: "succeeded", createdAt: "2026-12-23T08:00:00Z", input: { kind: "import", purpose: "mixplan", prompt: "", assets: ["a"], mix: { style: "auto" } } };
  const view = h.api.jobView(job);
  assert.deepEqual([view.kindText, view.stateText, view.shortTitle], ["混剪方案", "已就绪", "AI混剪方案"]);
  const opened = [];
  h.api.openPage = (_p, o) => opened.push(o.url);
  page.setData({ job: view });
  page.edit();
  page.setData({ job: { ...view, status: "failed" } });
  page.edit();
  assert.deepEqual(opened, ["/pages/mix/index?plans=plan-job", "/pages/mix/index"]);
  assert.equal(h.storage.get("mix-draft").purpose, "mixplan");
});
