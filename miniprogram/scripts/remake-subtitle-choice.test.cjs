const test = require("node:test");
const assert = require("node:assert/strict");
const { prepare } = require("./remake-fixture.cjs");
const { harness } = require("./harness.cjs");

const toggle = (value) => ({ detail: { value } });

test("remake defaults to keeping subtitles, toggling doesn't overwrite manual edits", async () => {
  const { task, videos } = await prepare();
  assert.equal(task.data.removeCaptions, false);
  const text = task.data.remakePrompt + "\n台词：“不要字幕”。保留服装。";
  task.editRemakePrompt(toggle(text));
  task.toggleCaptions(toggle(true));
  task.toggleCaptions(toggle(true));
  assert.equal(task.data.remakePrompt.split("不出现字幕").length, 2);
  task.toggleCaptions(toggle(false));
  assert.equal(task.data.remakePrompt, text);
  task.toggleCaptions(toggle(true));
  await task.generateRemake();
  assert.equal(videos[0].prompt, task.data.remakePrompt);
  assert.match(videos[0].prompt, /不出现字幕/);
});

test("completed task edits open a new draft, leaving the original and quoted speech intact", () => {
  const h = harness(),
    task = h.page("task-detail");
  const prompt = "编辑视频1。移除原片叠加字幕，保留实景及包装文字。画面中不要出现字幕、水印和平台标识。";
  task.setData({
    job: { id: "j", input: { kind: "video", mode: "video_edit", feature: "remake", prompt, assets: [] } },
  });
  task.edit();
  const page = h.page("create");
  h.api.request = async () => ({ models: [] });
  page.onShow();
  assert.equal(page.data.manualEdit, true);
  assert.equal(page.data.removeCaptions, false);
  assert.doesNotMatch(page.data.prompt, /移除|不要出现字幕/);
  const before = page.data.prompt;
  page.toggleCaptions(toggle(true));
  assert.match(page.data.prompt, /不出现字幕/);
  page.toggleCaptions(toggle(false));
  assert.equal(page.data.prompt, before);
  assert.equal(task.data.job.input.prompt, prompt);
});

test("turning off an Agent removal request clears generated directives, not speech", () => {
  const { subtitleText } = harness().service("video-subtitles");
  const text = "【画面文字限制】去掉字幕。\n编辑@视频1。不要字幕。她说“不要字幕”。";
  assert.equal(subtitleText(text, false), "编辑@视频1。她说“不要字幕”。");
});

test("subtitle toggle leaves quoted rules and custom first lines intact", () => {
  const {subtitleText,removing}=harness().service("video-subtitles");
  const line=subtitleText("",true);
  for(const body of ["台词：“"+line+"”","【画面文字限制】只显示店名。\n保留衣服颜色。","她说“画面中不要出现字幕、水印和平台标识。”"]){
    assert.equal(removing(body),false);
    assert.equal(subtitleText(subtitleText(body,true),false),body);
  }
});

test("keep removes both generated prefix and duplicate directives without stripping dialogue",()=>{
  const {subtitleText}=harness().service("video-subtitles");
  const text="【画面文字限制】去掉字幕。\n编辑@视频1。移除原片字幕。不要字幕。她说“台词，去掉字幕。继续。”";
  assert.equal(subtitleText(text,false),"编辑@视频1。她说“台词，去掉字幕。继续。”");
});
