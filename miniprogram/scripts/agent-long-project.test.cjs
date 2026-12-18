const { test } = require("node:test");
const assert = require("node:assert/strict");
const { fixture, file, model, plan, project, tap, restart } = require("./agent-ux-fixture.cjs");

const ids = rows => Array.from(rows, row => row.id);
const photos = count => Array.from({ length: count }, (_, i) => file("photo-" + (i + 1)));

test("60 consecutive one-picture messages retain the correct project IDs and never send the previous batch", async () => {
  const { p, h, api } = await fixture();
  const { join, materialData } = h.service("../pages/agent/materials");
  const { planInput } = h.service("../pages/agent/plan");
  const posts = [];
  p.setData({ ...materialData([]), session: project("A", []), messages: [], model: "chat" });
  api.updateSession = async (id, v, patch) => ({ ...project(id, patch.assets.map(file)), version: v + 1 });
  h.service("chat-model").chatModel = async () => ({ id: "chat", referenceTypes: ["image"] });
  h.api.upload = async path => file(path);
  h.api.submitInput = async input => {
    posts.push(input);
    return { id: "message-" + posts.length, input, status: "succeeded", result: "已收到" };
  };
  p.refreshChatPrice = p.priceLatest = p.poll = () => {};
  p.load = async () => {};
  for (let n = 1; n <= 60; n++) {
    const id = "photo-" + n;
    await join(p, [], [{ path: id }]);
    assert.deepEqual(ids(p.data.attached), [id]);
    p.input({ detail: { value: "@", cursor: 1 } });
    assert.deepEqual(ids(p.data.mentionItems), [id]);
    p.pickMention(tap({ id }));
    assert.equal(p.data.prompt.trim(), "@图片1");
    await p.send();
    assert.equal(posts.length, n);
    assert.equal(posts[n - 1].prompt.trim(), "@图片" + n);
    assert.deepEqual(Array.from(posts[n - 1].assets), [id]);
    assert.equal(p.data.attached.length, 0);
    const input = planInput({ ...plan, prompt: posts[n - 1].prompt.trim() }, [model("v")], p.data.materials, "A");
    assert.equal(input.prompt, "@图片1");
    assert.deepEqual(Array.from(input.assets), [id]);
  }
  let warning = "";
  h.wx.showToast = o => { warning = o.title; };
  h.wx.showModal = o => { warning = o.content; };
  await p.addMaterial(tap({ kind: "image" }));
  assert.match(warning, /60/);
  assert.equal(p.data.materials.length, 60);
  p.onUnload();
});

test("project picture 45 keeps its identity across draft restore, renumbering, review, quote and fine tuning", async () => {
  const { h, p, api } = await fixture();
  const { materialData } = h.service("../pages/agent/materials");
  const files = photos(46);
  const data = materialData(files);
  p.setData({ ...data, session: project("A", files), prompt: "主角@图片45，背景@图片46",
    attached: data.materials.slice(44).map(a => ({ ...a, fresh: true })) });
  p.onHide();
  api.sessionDetail = async () => project("A", files.slice(1));
  const restored = restart(h);
  restored.refreshChatPrice = () => {};
  await restored.showSession("A");
  assert.equal(restored.data.prompt, "主角@图片1，背景@图片2");
  const {projectPrompt}=h.service("../pages/agent/draft-labels");
  assert.equal(projectPrompt(restored.data.prompt,restored.data.attached),"主角@图片44，背景@图片45");
  assert.deepEqual(ids(restored.data.attached), ["photo-45", "photo-46"]);
  restored.onUnload();
  p.visible = true;
  const event = tap({ id: "history" });
  p.setData({ expanded: { history: true }, messages: [
    { id: "history", role: "assistant", plan: { ...plan, prompt: "主角参考@图片45" } },
  ] });
  p.inspectPlan(event);
  assert.deepEqual(ids(p.data.review.rows), ["photo-45"]);
  assert.equal(p.data.review.prompt, "主角参考@图片1");
  p.closeReview();
  p.load = async () => {};
  p.poll = () => {};
  h.wx.showModal = async () => ({ confirm: true });
  const calls = [];
  h.wx.request = o => {
    calls.push([o.url.split("/api").pop(), o.data.prompt, Array.from(o.data.assets)]);
    const submit = o.url.endsWith("/jobs");
    o.success({ statusCode: submit ? 202 : 200, data: submit ? { id: "made", status: "queued", input: o.data }
      : { units: 500, billingEnabled: true, sufficient: true, availableUnits: 1000 } });
  };
  await p.generatePlan(event);
  assert.deepEqual(calls, ["/jobs/quote", "/jobs"].map(path => [path, "主角参考@图片1", ["photo-45"]]));
  p.use(event);
  const draft = h.storage.get("edit-draft");
  assert.equal(draft.prompt, "主角参考@图片1");
  assert.deepEqual(Array.from(draft.assets), ["photo-45"]);
  p.onUnload();
});

test("every two distinct project picture numbers map back to their respective files in either order", async () => {
  const { h, p } = await fixture();
  const { sentMaterials } = h.service("../pages/agent/plan");
  const files = photos(60);
  for (let a = 1; a <= 60; a++) {
    for (let b = 1; b <= 60; b++) {
      if (a === b) continue;
      const sent = sentMaterials("主角@图片" + a + "，背景＠图" + b + "，主角@图片" + a, files);
      assert.equal(sent.assets.length, 2);
      const bound = Array.from(sent.prompt.matchAll(/@图片(\d+)/g), m => sent.assets[Number(m[1]) - 1]?.id);
      assert.deepEqual(bound, ["photo-" + a, "photo-" + b, "photo-" + a]);
    }
  }
  p.onUnload();
});
