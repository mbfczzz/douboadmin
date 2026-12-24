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

test("the editor opens from the skill menu with the video made last", async () => {
  const { h, page } = agent();
  page.setData({ messages: [{ gen: { asset: "recent" } }] });
  await page.selectSkill(tap({ id: "remove-subtitles", pin: false }));
  assert.equal(h.nav[0].url, "/pages/mix/remove-subtitles?asset=recent&session=p");
  assert.equal(h.sent.length, 0);
});

test("removal preserves the one active legacy selection and draft video; 后期 on it is one sheet", async () => {
  const { h, page } = agent();
  page.setData({ attached: [source], prompt: "草稿", skillsOpen: true });
  await page.selectSkill(tap({ id: "remove-subtitles", pin: true }));
  assert.equal(page.data.prompt, "草稿");
  assert.deepEqual(plain(page.data.pinnedSkills.map((s) => s.id)), ["poster"]);
  assert.equal(h.nav[0].url, "/pages/mix/remove-subtitles?asset=v&session=p");
  h.service("../utils/navigation").resetNavigation(page);
  h.wx.request = (o) => o.success({ statusCode: 200, data: { ...config, subtitles: true } });
  const rows = [];
  h.wx.showActionSheet = ({ itemList, success }) => { rows.push(...itemList); success({ tapIndex: 1 }); };
  h.pages.push(page);
  await page.useSkillAction(tap({ id: "post" }));
  assert.deepEqual(rows, ["去字幕", "自己调字幕"]);
  assert.equal(h.nav[1].url, "/pages/mix/subtitles?asset=v&session=p");
});

test("the frame and selection use video proportions, clamp to the edge and invalidate edited previews", async () => {
  const h = harness(), p = h.page("mix", "remove-subtitles.ts");
  p.setData({ config });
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
  p.setData({ config });
  h.api.request = (_, __, body) => new Promise((r) => { reads[body.assetId] = r; });
  p.setSource(source);
  p.setSource({ ...source, id: "other", data: { ...source.data, width: 1080, height: 1920 } });
  reads.other({ ...frame, hasTrack: true, image: "newer" });
  await tick();
  reads.v(frame);
  await tick();
  assert.equal(p.data.image, "newer");
  assert.deepEqual([p.data.mode, plain(p.data.modes.map((m) => m.id))], ["track", ["track", "patch"]]);
  const input = removalInput(p.data);
  assert.deepEqual(plain(input.mix.removeSubtitles), { trackOnly: true });
  assert.equal(input.resolution, "720p");
  p.select(tap({ mode: "patch" }));
  assert.equal(removalInput(p.data).resolution, "1080p", "as clear as the video");
});

test("where the server finds subtitles itself that is what a video starts with; done over, it is by hand", async () => {
  const h = harness(), p = h.page("mix", "remove-subtitles.ts"), able = { ...config, post: { erase: true }, toolSeconds: 360 };
  const { removalInput } = h.service("../pages/mix/removal-data");
  p.setData({ config: able });
  h.api.request = async () => frame;
  p.setSource(source);
  await tick();
  assert.deepEqual([p.data.mode, plain(p.data.modes.map((m) => m.label))], ["auto", ["自动去除", "自己框选"]]);
  const input = plain(removalInput(p.data));
  assert.deepEqual([input.mix.style, input.mix.post], ["post", { clips: [{ asset: 0 }], erase: true }]);
  p.setSource(source, input); // the one tap did not take all of it out
  await tick();
  assert.equal(p.data.mode, "patch");
  assert.deepEqual(plain(removalInput(p.data).mix.removeSubtitles), { x: 9, y: 78, width: 82, height: 11, start: 0, end: 0 });
  p.select(tap({ mode: "auto" }));
  p.begin({ touches: [{ pageX: 0, pageY: 0 }] });
  assert.equal(p.drag, undefined, "nothing to draw");
});

test("the automatic way needs no picture to be read first", async () => {
  const h = harness(), p = h.page("mix", "remove-subtitles.ts"), made = [];
  h.api.request = async () => { throw new Error("取帧太频繁，请稍后再试"); };
  h.api.submitInput = async (input) => (made.push(plain(input)), { id: "made", input });
  p.setData({ config: { ...config, post: { erase: true } } });
  p.setSource(source);
  await tick();
  assert.match(p.data.frameError, /太频繁/);
  await p.generate();
  assert.deepEqual(made.map((i) => i.mix.post.erase), [true]);
  p.select(tap({ mode: "patch" }));
  await p.generate();
  assert.equal(made.length, 1, "a box is drawn on what is seen");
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
    return ok(path === "/jobs/quote" ? { units: 0, billingEnabled: false } : { id: "result", input: o.data });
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
