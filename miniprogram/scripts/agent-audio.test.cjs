const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// Audio in an Agent project: 音频N beside 图片N / 视频N, referenced as @音频N,
// sent only to a video model taking reference audio, within its lengths.
const json = (v) => JSON.parse(JSON.stringify(v));
const audioRule = (max) => ({ maxCount: 3, maxSizeMB: 15, minSeconds: 2, maxSeconds: max });
const hears = (id, max) => ({ id, name: id, kind: "video", modes: ["t2v", "omni_ref"], referenceTypes: ["image", "video", "audio"], durations: [5, 10, 15], ratios: ["9:16"], resolutions: ["720p"], referenceRules: { omni_ref: { image: { maxCount: 9, maxSizeMB: 30 }, audio: audioRule(max) } } });
const deaf = { ...hears("deaf", 15), referenceTypes: ["image"], referenceRules: { omni_ref: { image: { maxCount: 9, maxSizeMB: 30 } } } };
const pic = (id) => ({ id, data: { type: "image/jpeg", size: 1000, url: "/" + id } });
const sound = (id, duration) => ({ id, data: { type: "audio/mpeg", size: 1000, url: "/" + id, duration } });
const plan = (prompt) => ({ kind: "video", title: "配乐", duration: 10, ratio: "9:16", resolution: "720p", prompt, shots: [] });

test("the 音频 button and its lengths follow the video models taking audio", () => {
  const { audioLimit } = harness().service("../pages/agent/audio");
  assert.deepEqual(json(audioLimit([deaf, hears("sd20", 15), hears("sd25", 30)])), { max: 30, min: 2 });
  assert.equal(audioLimit([deaf]), null, "none takes audio: no button");
});

test("audio is numbered on its own and sent as the plan names it", () => {
  const h = harness();
  const { materialLabels, materialData } = h.service("../pages/agent/materials");
  const { editorAsset } = h.service("../utils/editor-assets");
  const list = [pic("p1"), sound("a1", 8), pic("p2"), sound("a2", 6)].map(editorAsset);
  assert.deepEqual(materialLabels(list).map((m) => m.label), ["图片1", "音频1", "图片2", "音频2"]);
  assert.deepEqual(json(materialData(list).files.a2), { label: "音频2", thumb: "", video: false, audio: true });

  const { planInput, planModels, planDetails } = h.service("../pages/agent/plan");
  const input = planInput(plan("人物用@图片2，背景音乐用 @音频2"), [deaf, hears("sd20", 15)], list, "s1");
  assert.equal(input.model, "sd20", "only a model taking audio");
  assert.deepEqual(json([input.assets, input.prompt]), [["p2", "a2"], "人物用@图片1，背景音乐用 @音频1"]);
  const spec = planDetails(plan("背景音乐用 @音频2"), planInput(plan("背景音乐用 @音频2"), [hears("sd20", 15)], list, "s1"), [hears("sd20", 15)], list).spec;
  assert.match(spec, /参考 音频2（6 秒）/);
  assert.match(spec, /参考音频合计上限 15 秒/);
  // Too long together for every model, or no model taking audio: said, not made.
  const long = [sound("a1", 10), sound("a2", 9)].map(editorAsset);
  assert.deepEqual(planModels(plan("@音频1 和 @音频2"), [hears("sd20", 15)], long), []);
  assert.throws(() => planInput(plan("@音频1"), [deaf], list, "s1"), /现在没有能参考音频的模型/);
});

// The page: 音频 asks 录音 or a file, which joins as a picture or video would;
// 录音's 使用 joins the project (within the message's and project's room);
// a tap on audio listens.
test("Agent adds audio by file or recording and listens to it", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const saved = [];
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1].split("?")[0];
    if (path === "/agent/sessions/s1" && o.method === "PUT") {
      saved.push(o.data.assets);
      return o.success({ statusCode: 200, data: { id: "s1", version: saved.length + 1, data: { title: "项目", skill: "general", assets: o.data.assets } } });
    }
    o.success({ statusCode: 200, data: { items: [], total: 0 } });
  };
  page.setData({ audio: { max: 15, min: 2 }, session: { id: "s1", version: 1, data: { title: "项目", skill: "general", assets: [] }, assets: [] }, materials: [], attached: [] });
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 1 }); // 选择音频文件
  h.wx.chooseMessageFile = (o) => (o.success || (() => {}))({ tempFiles: [{ path: "long.mp3", name: "long.mp3", size: 10 }] }) || Promise.resolve({ tempFiles: [{ path: "long.mp3", name: "long.mp3", size: 10 }] });
  // Like a video, a length is not judged on upload (the Agent and 确认生成 say it).
  let next = sound("a1", 8);
  h.api.upload = async () => next;
  await page.addMaterial({ currentTarget: { dataset: { kind: "audio" } } });
  assert.deepEqual(json(saved), [["a1"]]);
  assert.deepEqual(json(page.data.attached.map((a) => a.label)), ["音频1"]);
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 0 }); // 录音
  await page.addMaterial({ currentTarget: { dataset: { kind: "audio" } } });
  assert.deepEqual([page.data.recordOpen, page.data.recordMax, page.data.recordSrc], [true, 15, ""]);
  next = sound("r1", 5);
  await page.useRecording({ detail: { path: "rec.mp3" } });
  assert.deepEqual(errors, []);
  assert.deepEqual(json(saved[1]), ["a1", "r1"]);
  assert.equal(page.data.recordOpen, false);
  page.previewMaterial({ currentTarget: { dataset: { id: "r1" } } });
  assert.deepEqual([page.data.recordOpen, page.data.recordMax, page.data.recordLength], [true, 0, 5], "listening only");
});

test("the mini-program says it knows Agent audio", () => {
  const { clientCapabilityHeaders } = harness().service("client-capabilities");
  assert.match(clientCapabilityHeaders["X-Doubo-Capabilities"], /agent-audio-v1/);
});

// Audio alone: a model taking it only beside a picture or video (Seedance
// 2.0, withOthers) is left out; with none taking it so, the reason names the
// audio as the project does.
test("a plan with only audio goes to a model taking audio alone", () => {
  const h = harness();
  const { editorAsset } = h.service("../utils/editor-assets");
  const { planInput, planModels } = h.service("../pages/agent/plan");
  const sd20 = hears("sd20", 15);
  sd20.referenceRules.omni_ref.audio.withOthers = true;
  const list = [sound("a1", 6), sound("a2", 9), sound("a3", 10)].map(editorAsset);
  const ids = (l) => l.map((m) => m.id);
  assert.deepEqual(ids(planModels(plan("背景音乐用 @音频1"), [sd20, hears("sd25", 30)], list)), ["sd25"]);
  assert.throws(() => planInput(plan("背景音乐用 @音频1"), [sd20], list, "s1"), /参考音频时需同时引用图片或视频/);
  assert.throws(() => planInput(plan("@音频2 接 @音频3"), [deaf, hears("sd20b", 15)], list, "s1"), /参考音频总时长 19 秒，sd20b 的参考音频加起来不能超过 15 秒/);
  const why = (() => { try { planInput(plan("@音频3"), [deaf, hears("x", 8)], list, "s1"); } catch (e) { return e.message; } })();
  assert.match(why, /音频3 时长 10 秒，x 最长只能参考 8 秒/, "named as the project names it");
});

// 创作 after 去编辑页精调: removing an audio reference takes its @音频N out
// (the later ones move up); clearing all references clears them too.
test("创作 keeps @音频N with its audio", () => {
  const h = harness();
  const { promptWithout } = h.service("../pages/create/mentions");
  const { clearMentions } = h.service("../utils/mention-text");
  const { editorAsset } = h.service("../utils/editor-assets");
  const list = [pic("p1"), sound("a1", 5), sound("a2", 6)].map(editorAsset);
  assert.equal(promptWithout("人物 @图片1，配乐 @音频1 接 @音频2", list, "a1"), "人物 @图片1，配乐  接 @音频1");
  assert.equal(clearMentions("配乐 @音频1"), "配乐 ");
});

test("audio sent alone asks how to use it", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("agent");
  const errors = [];
  h.api.error = (e) => errors.push(e.message);
  page.setData({ session: { id: "s1", version: 1, data: { title: "项目", skill: "general", assets: ["a1"] }, assets: [] }, prompt: "", attached: [{ ...sound("a1", 5), isAudio: true, isImage: false, isVideo: false, label: "音频1" }] });
  await page.send();
  assert.match(errors[0] || "", /说说这段音频怎么用/);
});
