const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// A length written in the prompt ("做一个15秒的…视频") against the 时长 set.
const video = (durations) => ({
  id: "v", name: "视频模型", kind: "video", modes: ["t2v"], resolutions: ["720p"], ratios: ["9:16"],
  durations, referenceTypes: [], settings: {},
});

test("a prompt's video length is read from how people write it, and only that", () => {
  const { promptSeconds } = harness().service("../utils/prompt-length");
  const cases = {
    "帮我做一个15秒浏阳市真人雪茄馆宣传视频。这是一家名叫大愚的雪茄咖啡": 15,
    "时长10秒，竖屏": 10,
    "做个 8s 的短片": 8,
    "来一条12秒左右的探店视频": 12,
    "总时长为 20 秒": 20,
    "前3秒出现店名，做一个15秒视频": 15,
    "0-3秒：推门；3-6秒：特写拉花": 0,
    "每3秒切一个镜头": 0,
    "第5秒出现 logo": 0,
    "做一个15秒或30秒的视频": 0, // two lengths: not guessed
    "拍一个咖啡店的视频，镜头慢一点": 0,
    "0秒-3秒 视频开场": 0,
  };
  for (const [text, want] of Object.entries(cases)) assert.equal(promptSeconds(text), want, text);
});

async function createPage(durations, prompt, answer) {
  const h = harness(), page = h.page("create"), sent = [], asked = [];
  h.api.request = async () => ({ models: [video(durations)] });
  h.api.submitInput = async (input) => (sent.push(input), { id: "job" });
  h.wx.showModal = async (o) => (asked.push(o), { confirm: answer });
  await page.loadModels();
  page.visible = false;
  page.input({ detail: { value: prompt } });
  await page.generate();
  return { page, sent, asked };
}

test("a prompt asking 15 seconds while 时长 says 5 is asked about before submitting", async () => {
  const prompt = "帮我做一个15秒浏阳市真人雪茄馆宣传视频";
  let { page, sent, asked } = await createPage([5, 10, 15], prompt, true);
  assert.equal(asked.length, 1);
  assert.match(asked[0].content, /提示词写的是 15 秒，当前时长为 5 秒/);
  assert.equal(asked[0].confirmText, "按 15 秒生成");
  assert.equal(sent[0].duration, 15);
  assert.equal(page.data.duration, 15, "the setting shows what was sent");
  assert.equal(page.data.durationChosen, true, "and stays on another model (it was agreed to)");
  ({ sent } = await createPage([5, 10, 15], prompt, false));
  assert.equal(sent[0].duration, 5, "kept as set when the user says so");
  // A model without 15 s offers its nearest length, and says so.
  ({ sent, asked } = await createPage([5, 10], prompt, true));
  assert.match(asked[0].content, /该模型最接近的时长是 10 秒/);
  assert.equal(sent[0].duration, 10);
  // Nothing to ask: no length written, or the same one set.
  ({ sent, asked } = await createPage([5, 10, 15], "拍一个咖啡店的视频", true));
  assert.equal(asked.length, 0);
  assert.equal(sent[0].duration, 5);
  ({ asked } = await createPage([5], prompt, true));
  assert.equal(asked.length, 0, "5 is all the model makes");
});
