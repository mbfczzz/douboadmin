const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const plain = (v) => JSON.parse(JSON.stringify(v));
const tap = (dataset) => ({ currentTarget: { dataset } });
const slide = (field, value) => ({ ...tap({ field }), detail: { value } });
const tick = () => new Promise((r) => setImmediate(r));
const source = { id: "v", isVideo: true, data: { duration: 12.5, type: "video/mp4", url: "https://fixture.test/video.mp4" } };
const config = { enabled: true, removeSubtitles: true, model: { id: "ai-mix", durations: [10, 15, 20, 60], resolutions: ["720p", "1080p"] } };
const frame = { width: 1080, height: 1920, hasTrack: false, image: "original" };

function agent() {
  const h = harness(), page = h.page("agent"), pins = ["remake", "teardown", "poster"];
  const skills = [...pins, "subtitles", "remove-subtitles"].map((id) => ({ id, name: id }));
  page.setData({ skills, session: { id: "p", data: { skills: pins } }, ...h.service("../pages/agent/skills").skillState(skills, pins) });
  return { h, page };
}

test("only direct requests to remove existing subtitles open the editor; no-subtitle generation is unchanged", async () => {
  const { h, page } = agent();
  const { asksToRemoveSubtitles } = h.service("../pages/agent/skill-actions");
  for (const text of ["视频去字幕", "帮我去掉这个视频的字幕", "去字幕", "把这条视频里的字幕去掉！", "移除字幕"]) {
    assert.equal(asksToRemoveSubtitles(text), true, text);
  }
  for (const text of ["不要生成字幕", "生成视频不要字幕", "不要去掉字幕", "给视频配字幕", "可以去字幕吗？", "翻译字幕"]) {
    assert.equal(asksToRemoveSubtitles(text), false, text);
  }
  page.setData({ prompt: "帮我去掉这个视频的字幕", messages: [{ gen: { asset: "recent" } }] });
  await page.send();
  assert.equal(h.nav[0].url, "/pages/mix/remove-subtitles?asset=recent");
  assert.equal(h.sent.length, 0);
});

test("removal preserves the one active legacy selection, draft video and add-subtitle shortcut", async () => {
  const { h, page } = agent();
  page.setData({ attached: [source], prompt: "草稿", skillsOpen: true });
  await page.selectSkill(tap({ id: "remove-subtitles", pin: true }));
  assert.equal(page.data.prompt, "草稿");
  assert.deepEqual(plain(page.data.pinnedSkills.map((s) => s.id)), ["poster"]);
  assert.equal(h.nav[0].url, "/pages/mix/remove-subtitles?asset=v");
  h.service("../utils/navigation").resetNavigation(page);
  h.wx.showActionSheet = ({ success }) => success({ tapIndex: 0 });
  await page.useSkillAction(tap({ id: "subtitle-menu" }));
  assert.equal(h.nav[1].url, "/pages/mix/subtitles?asset=v");
  assert.equal(h.sent.length, 0);
});

test("the frame and selection use video proportions, clamp to the edge and invalidate edited previews", async () => {
  const h = harness(), p = h.page("mix", "remove-subtitles.ts");
  p.setData({ config, resolution: "720p" });
  const requests = [];
  h.api.request = async (path, method, body) => {
    requests.push({ path, body });
    return { ...frame, image: body.box ? "corrected" : "original" };
  };
  p.setSource(source);
  await tick();
  assert.equal(p.data.at, 10);
  assert.ok(Math.abs(p.data.frameWidth / p.data.frameHeight - 9 / 16) < 0.01);
  await p.compare();
  assert.equal(p.data.image, "corrected");
  assert.equal(requests[1].body.box.y, 78);
  p.compare();
  assert.equal(p.data.image, "original");
  p.begin({ touches: [{ pageX: 0, pageY: 0 }] });
  p.move({ touches: [{ pageX: 3000, pageY: 3000 }] });
  p.finish();
  assert.equal(p.data.box.x + p.data.box.width, 100);
  assert.equal(p.data.box.y + p.data.box.height, 100);
  assert.equal(p.repaired, "");
  p.change(slide("width", 100));
  assert.equal(p.data.box.x, 0);
  p.change(slide("height", 25));
  assert.equal(p.data.box.y, 75);
  p.toggleTime({ detail: { value: true } });
  p.change(slide("start", 25));
  await tick();
  assert.equal(p.data.at, 25);
  assert.ok(requests.every((r) => r.path === "/mix/subtitle-frame"));
});

test("independent subtitle tracks are detected and stale frame requests never replace a new video", async () => {
  const h = harness(), p = h.page("mix", "remove-subtitles.ts");
  const { removalInput } = h.service("../pages/mix/removal-data");
  const reads = {};
  p.setData({ config, resolution: "1080p" });
  h.api.request = (_, __, body) => new Promise((r) => { reads[body.assetId] = r; });
  p.setSource(source);
  p.setSource({ ...source, id: "other" });
  reads.other({ ...frame, hasTrack: true, image: "newer" });
  await tick();
  reads.v(frame);
  await tick();
  assert.equal(p.data.image, "newer");
  assert.equal(p.data.trackOnly, true);
  const input = removalInput(p.data);
  assert.deepEqual(plain(input.mix.removeSubtitles), { trackOnly: true });
  assert.equal(input.resolution, "720p");
  p.select(tap({ mode: "patch" }));
  assert.equal(removalInput(p.data).resolution, "1080p");
});

test("quote and confirmed submission share the exact region, original and time range", async () => {
  const h = harness(), page = h.page("mix", "remove-subtitles.ts");
  await h.api.signIn();
  const calls = [];
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data) => o.success({ statusCode: 200, data });
    if (path === "/mix/config") return ok(config);
    if (path === "/assets/v") return ok(source);
    if (path === "/mix/subtitle-frame") return ok(frame);
    if (path === "/jobs/quote" || path === "/jobs") calls.push([path, o.data]);
    return ok(path === "/jobs/quote" ? { units: 0, billingEnabled: false } : { id: "result" });
  };
  page.sourceOptions = { asset: "v" };
  await page.load();
  await tick();
  page.toggleTime({ detail: { value: true } });
  page.change(slide("start", 5));
  page.change(slide("end", 62));
  await Promise.all([page.generate(), page.generate()]);
  assert.deepEqual(calls.map(([path]) => path), ["/jobs/quote", "/jobs"]);
  for (const [, input] of calls) {
    assert.equal(input.kind, "mix");
    assert.equal(input.mix.keepOriginalAudio, true);
    assert.deepEqual(plain(input.assets), ["v"]);
    assert.equal(input.duration, 15);
    assert.deepEqual(plain(input.mix.removeSubtitles), { x: 9, y: 78, width: 82, height: 11, start: .5, end: 6.2 });
  }
  assert.match(h.nav[0].url, /task-detail.*result/);
});
