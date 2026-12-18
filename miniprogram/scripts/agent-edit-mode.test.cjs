const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const select = (page, mode, id = page.data.messages.find(m => m.latest).id) =>
  page.selectMode({ currentTarget: { dataset: { mode, id } } });

// 编辑模式: an edit plan (editVideo) whose video a model can edit natively
// goes to that model first and is submitted as video_edit, following the
// original's length and frame; another model, an older server or a reshoot
// plan is made from the references as before.
const refs = { omni_ref: { image: { maxCount: 9, maxSizeMB: 30 }, video: { maxCount: 3, maxSizeMB: 50, maxSeconds: 15 } } };
const video = (id) => ({ id, name: id, kind: "video", modes: ["t2v", "omni_ref"], referenceTypes: ["image", "video"], durations: [5, 9, 10, 15], ratios: ["9:16"], resolutions: ["720p"], referenceRules: refs });
const models = [video("plain"), { ...video("editor"), settings: { description: "后台的说明", remakeReferenceEnabled: true, remakeVideoEditEnabled: true } }];
// Each test its own video: edit options are kept a minute per video.
const footage = (id) => [
  { id: "girl", data: { type: "image/jpeg", size: 1000, url: "/girl.jpg" } },
  { id, data: { type: "video/mp4", size: 2000, url: "/" + id + ".mp4", duration: 9.02 } },
];
let materials;
test.beforeEach(() => { materials = footage("src"); });
const plan = (more = {}) => ({ kind: "video", title: "换人", duration: 10, ratio: "9:16", resolution: "720p", prompt: "编辑@视频1，把女主的脸换成@图片1，其余保持原片", shots: [], editVideo: "视频1", faceSwap: true, ...more });
const options = { seconds: 10, models: { editor: 2 }, resolutions: { editor: ["720p"] } };

async function setup(edit = options, catalog = models) {
  const h = harness();
  await h.api.signIn();
  const quoted = [], submitted = [];
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1];
    const ok = (data) => o.success({ statusCode: 200, data });
    if (path === "/config") return ok({ models: catalog });
    if (path === "/agent/edit-options/" + materials[1].id) return edit ? ok(edit) : o.success({ statusCode: 404, data: { error: "not found" } });
    if (path === "/jobs/quote") return quoted.push(o.data), ok({ units: 600, billingEnabled: true });
    if (path === "/jobs" && o.method === "POST") return submitted.push(o.data), ok({ id: "job1", status: "queued", input: o.data });
    return ok({ items: [], total: 0 });
  };
  h.wx.showModal = (o) => o.success?.({ confirm: true });
  return { h, quoted, submitted };
}

test("a 45s original can use an edit-only HappyWan card without a regular model", async () => {
  const id = "happywan-prime-edit";
  const card = { ...video(id), settings: { remakeVideoEditEnabled: true }, modes: ["video_edit"], durations: [4, 15, 45], ratios: [],
    referenceRules: { omni_ref: { ...refs.omni_ref, video: { ...refs.omni_ref.video, maxSeconds: 45 } } } };
  const previous = materials;
  try {
    materials = footage("original45");
    materials[1].data.duration = 45;
    const { h, quoted } = await setup({ seconds: 45, models: { [id]: 2 } }, [card]);
    const page = h.page("agent");
    page.setData({ session: { id: "project", data: { skill: "general" } }, materials,
      messages: [{ id: "reply", role: "assistant", plan: plan(), latest: true }] });
    await page.priceLatest();
    await select(page, "edit");
    assert.equal(page.data.planModel, id);
    assert.equal(quoted.at(-1).mode, "video_edit");
    assert.equal(quoted.at(-1).duration, 45);
    assert.deepEqual([...quoted.at(-1).assets], ["original45", "girl"]);
  } finally {
    materials = previous;
  }
});

test("the plan reads which video it edits", () => {
  const { splitReply } = harness().service("../utils/agent-plan");
  const reply = '采用编辑模式。\n```plan\n{"kind":"video","title":"换人","prompt":"编辑@视频1，把女主换成@图片1","editVideo":"@视频1","editMode":true,"shots":[]}\n```';
  assert.equal(splitReply(reply).plan.editVideo, "视频1");
  assert.equal(splitReply(reply).plan.faceSwap, undefined, "no face named");
  const face = reply.replace('"editMode":true', '"editMode":true,"faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}');
  assert.equal(splitReply(face).plan.faceSwap, true);
  assert.equal(splitReply(reply.replace(',"editVideo":"@视频1"', "")).plan.editVideo, undefined);
  // An edit plan from before 编辑模式 (no editMode) is made as it always was.
  assert.equal(splitReply(reply.replace(',"editMode":true', "")).plan.editVideo, undefined);
});

test("an edit plan goes to the model that can edit the original, as video_edit", async () => {
  const { h, quoted, submitted } = await setup();
  const page = h.page("agent");
  page.setData({ session: { id: "s1", version: 1, data: { title: "换人", skill: "general", assets: [] }, assets: [] }, materials });
  page.setData({ messages: [{ id: "a", role: "assistant", plan: plan(), latest: true }] });
  await page.priceLatest();
  await select(page, "edit");
  assert.equal(page.data.planModel, "editor", "the editing model, though another comes first in the admin's order");
  assert.equal(page.data.planModes["a"], "edit");
  assert.deepEqual([...page.data.planModels.map((m) => m.id)], ["editor"]);
  assert.match(page.data.planModels[0].description, /^支持编辑模式：在原片上修改 · 后台的说明$/, "the admin's description kept");
  const sent = quoted.at(-1);
  assert.deepEqual({ mode: sent.mode, ratio: sent.ratio, duration: sent.duration, assets: [...sent.assets], sessionId: sent.sessionId },
    { mode: "video_edit", ratio: "", duration: 10, assets: ["src", "girl"], sessionId: "s1" });
  assert.match(sent.prompt, /^编辑@视频1，把女主的脸换成@图片1/);
  assert.match(page.data.planPrice.spec, /^编辑模式 · 10 秒（跟随原片） · 720p · 原片画幅/);
  assert.equal(page.data.planPrice.note, "");
  page.load = async () => {};
  page.poll = () => {};
  const told = [];
  h.api.submitInput = async (input, _c, _q, details) => (submitted.push(input), told.push(details.notes), { id: "j", input });
  await page.generatePlan({ currentTarget: { dataset: { id: "a" } } });
  assert.equal(submitted.at(-1)?.mode, "video_edit");
  // Picked another model on the card: made from the references, and said so.
  await select(page, "ref");
  assert.deepEqual(Array.from(page.data.planModels,m=>m.id),["plain"]);
  const before = quoted.length;
  page.choosePlanModel({ detail: { id: "plain" } }); // quotes again by itself
  for (let n = 0; quoted.length === before && n < 50; n++) await new Promise((r) => setTimeout(r, 5));
  await new Promise((r) => setTimeout(r, 5));
  assert.equal(quoted.at(-1).mode, "omni_ref");
  await page.generatePlan({ currentTarget: { dataset: { id: "a" } } });
  assert.equal(submitted.at(-1).mode, "omni_ref");
  assert.match(told.at(-1)[0], /人脸替换可能不成功/, "the confirm dialog warns too");
  assert.match(page.data.planPrice.note, /参考模式.*人脸替换可能不成功/);
  // Replacing a thing, not a face: no warning about faces.
  page.setData({ messages: [{ id: "b", role: "assistant", plan: plan({ faceSwap: undefined, prompt: "编辑@视频1，把杯子换成@图片1" }), latest: true }] });
  page.picked = { plan: "b", model: "plain" };
  await select(page, "ref");
  assert.equal(page.data.planPrice.note, "");
  page.onUnload();
});

test("an older server or a reshoot plan is made as before", async () => {
  for (const [edit, p, id] of [[null, plan(), "old"], [options, plan({ editVideo: undefined, faceSwap:false, prompt: "参考@视频1，把女主换成@图片1" }), "reshoot"]]) {
    materials = footage(id);
    const { h, quoted } = await setup(edit);
    const page = h.page("agent");
    page.setData({ session: { id: "s1", version: 1, data: { title: "换人", skill: "general", assets: [] }, assets: [] }, materials });
    page.setData({ messages: [{ id: "a", role: "assistant", plan: p, prompt: edit ? "请按参考复刻重拍" : "换脸", latest: true }] });
    await page.priceLatest();
    if (!edit) await select(page,"ref");
    assert.equal(page.data.planModel, "plain");
    assert.notEqual(quoted.at(-1).mode, "video_edit");
    assert.equal(/编辑模式/.test(page.data.planPrice.spec), false);
    if (!edit) assert.match(page.data.planPrice.note, /参考模式.*人脸替换可能不成功/);
    page.onUnload();
  }
});

test("the confirm dialog says the frame follows the original", () => {
  const { generationDetails } = harness().service("../services/generation-confirm");
  const rows = generationDetails({ kind: "video", model: "editor", mode: "video_edit", duration: 10, resolution: "720p", ratio: "", assets: [] }, models).rows;
  assert.equal(rows.find((r) => r.label === "比例").value, "跟随原片");
});

test("manual mode limits a regular video plan to editors, switching back restores references",async()=>{
  const {h,quoted,submitted}=await setup();
  const page=h.page("agent");
  page.setData({session:{id:"session"},materials,messages:[{id:"reply",latest:true,plan:plan({title:"街景",editVideo:undefined,faceSwap:false,prompt:"参考@视频1，拍摄街景"})}]});
  await page.priceLatest();
  await select(page, "edit");
  assert.deepEqual(Array.from(page.data.planModels,m=>m.id),["editor"]);
  assert.equal(quoted.at(-1).mode,"video_edit");
  page.load=async()=>{};
  page.poll=()=>{};
  h.api.submitInput=async(input)=>{submitted.push(input);return {id:"j",input}};
  await page.generatePlan({currentTarget:{dataset:{id:"reply"}}});
  assert.equal(submitted.at(-1).mode,"video_edit");
  await select(page, "ref");
  assert.ok(page.data.planModels.some(m=>m.id==="plain"));
  assert.notEqual(quoted.at(-1).mode,"video_edit");
});

test("manual edit never submits an ordinary model when the source is unsupported",async()=>{
  const {h,quoted}=await setup({seconds:10,models:{}});
  const page=h.page("agent");
  page.setData({session:{id:"s"},materials,messages:[{id:"r",latest:true,plan:plan()}]});
  await select(page, "edit");
  assert.equal(page.data.planModels.length,0);
  assert.equal(quoted.length,0);
  assert.match(page.data.planPrice.note,/暂无可用的编辑模型/);
});

test("fine-tuning uses the explicitly selected edit mode and project", async () => {
  const { h, quoted } = await setup();
  const agent = h.page("agent");
  agent.setData({ session: { id: "project" }, materials, messages: [{id:"fine",latest:true,plan:plan()}] });
  await agent.priceLatest();
  await select(agent, "edit");
  const tap = {currentTarget:{dataset:{id:"fine"}}};
  agent.use(tap);
  const draft = h.storage.get("edit-draft");
  assert.equal(draft.mode,"video_edit");
  assert.equal(draft.prompt,quoted.at(-1).prompt);
  const editor = h.page("create");
  editor.restoreAssets = () => editor.setData({assets:materials});
  editor.loadModels = async () => {};
  editor.onShow();
  assert.equal(editor.data.manualEdit,true);
  assert.equal(editor.data.removeCaptions,undefined);
  const input = h.service("../pages/create/input").creationInput(editor.data,models[1]);
  assert.equal(input.sessionId,"project");
  assert.equal(input.feature,undefined);
  assert.deepEqual(Array.from(input.assets),["src","girl"]);
});

test("remake, video edits and replacements open editors only for the referenced MP4", async () => {
  const {h,quoted}=await setup();
  const page=h.page("agent");
  const files = [...Array.from({length:7},(_,i)=>footage("unused"+i)[1]),...materials];
  const ordinary = plan({editVideo:undefined,faceSwap:false,title:"穿搭",prompt:"参考@视频8，女生走下台阶"});
  page.setData({session:{id:"project"},materials:files});
  for (const prompt of ["复刻这条视频","帮我编辑视频","换脸","把人物替换为图片1"]) {
    page.setData({messages:[{id:prompt,prompt,latest:true,plan:ordinary}]});
    await page.priceLatest();
    await select(page, "edit");
    assert.equal(page.data.planModes[prompt], "edit");
    assert.deepEqual(Array.from(page.data.planModels,m=>m.id),["editor"]);
    assert.equal(quoted.at(-1).mode,"video_edit");
    assert.deepEqual(Array.from(quoted.at(-1).assets),["src"]);
    await select(page, "ref");
    await page.priceLatest(true);
    assert.equal(page.data.planModes[prompt], "ref");
    assert.ok(page.data.planModels.some(m=>m.id==="plain"));
  }
  page.onUnload();
});

test("a referenced MP4 plus a picture offers editing without keywords and respects opt-out", async () => {
  const { h, quoted, submitted } = await setup();
  const page = h.page("agent");
  const files = [footage("old")[1], { ...materials[0], id: "oldpic" }, ...materials];
  const ask = "做一条穿搭短片";
  const card = prompt => plan({ title: "穿搭", editVideo: undefined, faceSwap: false, prompt });
  const show = async (id, prompt, request = ask) => {
    page.setData({ messages: [{ id, prompt: request, latest: true, plan: card(prompt) }] });
    await page.priceLatest();
  };
  page.setData({ session: { id: "s" }, materials: files });
  await show("single", "参考@视频2");
  assert.notEqual(quoted.at(-1).mode, "video_edit");
  const both = "按@视频2的动作，服装参考@图片2";
  await show("both", both);
  await select(page, "edit");
  assert.equal(page.data.planModes["both"], "edit");
  assert.deepEqual(Array.from(page.data.planModels, m => m.id), ["editor"]);
  assert.equal(quoted.at(-1).mode, "video_edit");
  assert.deepEqual(Array.from(quoted.at(-1).assets), ["src", "girl"]);
  page.load = async () => {};
  page.poll = () => {};
  h.api.submitInput = async input => { submitted.push(input); return { id: "j", input }; };
  await page.generatePlan({ currentTarget: { dataset: { id: "both" } } });
  assert.equal(submitted[0].mode, "video_edit");
  assert.deepEqual(Array.from(submitted[0].assets), ["src", "girl"]);
  await select(page, "ref");
  await page.priceLatest(true);
  assert.equal(page.data.planModes["both"], "ref");
  assert.equal(quoted.at(-1).mode, "omni_ref");
  await show("reference", both, "只做参考复刻");
  assert.equal(quoted.at(-1).mode, "omni_ref");
  page.onUnload();
});

test("a project video alone, conflicting media or explicit reference do not opt in",()=>{
  const {autoEditPlan}=harness().service("../pages/agent/plan-pick");
  const raw={kind:"video",title:"穿搭",prompt:"参考@视频1",shots:[]};
  for(const [request,prompt] of [
    ["只做参考复刻",raw.prompt],["不要编辑原片，重拍",raw.prompt],["不要换脸",raw.prompt],
    ["给视频配音",raw.prompt],["换脸","只用@图片1"],["编辑视频","编辑@视频1和@视频2"],
    ["换脸","编辑@视频1和@音频1"],["换脸","编辑@视频9"]
  ]) assert.equal(autoEditPlan({...raw,prompt},request,[...materials,footage("two")[1],{id:"a",data:{type:"audio/mpeg"}}]),undefined,request);
});

test("two face bindings use the reviewed full-length edit without retelling the shots", async () => {
  materials.push({ id: "boy", data: { type: "image/jpeg", size: 900, url: "/boy.jpg" } });
  materials[1].data.duration = 12.63;
  const { h, quoted, submitted } = await setup({ ...options, seconds: 13, promptLimits: { editor: 150 } }, models.map(m => ({ ...m, durations: [13] })));
  const { splitReply } = h.service("../utils/agent-plan");
  const editPrompt = "编辑@视频1。将男生替换为@图片2中的人物；将女生替换为@图片1中的人物。从首帧到末帧逐帧替换。";
  const proposal = plan({ editPrompt, editMode: true, editVideo: "@视频1",
    prompt: "编辑@视频1，男生@图片2与女生@图片1转身。",
    faceReplacement: { faces: [{ role: "男生", image: "@图片2" }, { role: "女生", image: "@图片1" }] },
    shots: [{ time: "0–7秒", scene: "两人走进咖啡馆" }] });
  const parsed = splitReply("```plan\n" + JSON.stringify(proposal) + "\n```").plan;
  const page = h.page("agent");
  page.setData({ session: { id: "s1", version: 1, data: { skill: "general", assets: [] }, assets: [] }, materials,
    messages: [{ id: "a", role: "assistant", plan: parsed, latest: true }] });
  await page.priceLatest();
  await select(page, "edit");
  const event = { currentTarget: { dataset: { id: "a" } } };
  assert.equal(quoted.at(-1)?.prompt, editPrompt, JSON.stringify(page.data.planPrice));
  assert.deepEqual([...quoted.at(-1).assets], ["src", "girl", "boy"]);
  page.inspectPlan(event);
  assert.equal(page.data.review.prompt, editPrompt);
  page.use(event);
  assert.equal(h.wx.getStorageSync("edit-draft").prompt, editPrompt);
  page.load = async () => {};
  page.poll = () => {};
  h.api.submitInput = async (input) => (submitted.push(input), { id: "job", input });
  await page.generatePlan(event);
  assert.equal(submitted.at(-1)?.prompt, editPrompt);
  assert.equal(submitted.at(-1)?.duration, 13);
  await select(page, "ref");
  page.choosePlanModel({ detail: { id: "plain" } });
  for (let i = 0; i < 50 && page.quoted?.mode !== "omni_ref"; i++) await new Promise(r => setTimeout(r, 5));
  assert.equal(quoted.at(-1)?.mode, "omni_ref");
  assert.match(quoted.at(-1).prompt, /^参考@视频1，男生@图片2与女生@图片1转身/);
  page.inspectPlan(event);
  assert.equal(page.data.review.prompt, quoted.at(-1).prompt);
  await select(page, "edit");
  assert.equal(quoted.at(-1).prompt, editPrompt);
  page.onUnload();
});
