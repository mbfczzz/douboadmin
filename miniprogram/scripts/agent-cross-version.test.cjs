const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const pic = (id) => ({ id, isImage: true, data: { type: "image/png", url: "/m/" + id } });
const session = (version, files, title = "探店视频") => ({
  id: "s", version, data: { title, skill: "store", assets: files.map((f) => f.id) }, assets: files,
});

test("a project refresh rebinds text and thumbnails by ID, including reversed order and two-digit labels", async () => {
  const h = harness({ legacyBuiltins: true });
  const page = h.page("agent"), api = h.service("agent");
  const { materialLabels } = h.service("../pages/agent/materials");
  const files = Array.from({ length: 12 }, (_, i) => pic("p" + (i + 1)));
  files.splice(4, 0, { id: "vid", isVideo: true, data: { type: "video/mp4", url: "v" } });
  const materials = materialLabels(files);
  const attached = [materials[0], materials[12], materials[4]];
  page.setData({ session: session(1, files), materials, attached, prompt: "＠图片1 与 @图片12，参考@视频1", mentionOpen: true });
  api.sessionDetail = async () => session(2, [files[12], files[4], files[0]]);
  await page.showSession("s");
  assert.equal(page.data.prompt, "@图片1 与 @图片2，参考@视频1");
  const { projectPrompt } = h.service("../pages/agent/draft-labels");
  assert.equal(projectPrompt(page.data.prompt,page.data.attached),"@图片2 与 @图片1，参考@视频1");
  assert.equal(page.data.mentionOpen, false);
  assert.deepEqual(Array.from(page.data.attached, (a) => a.id + ":" + a.label), ["p1:图片1", "p12:图片2", "vid:视频1"]);
  api.sessionDetail = async () => session(3, [files[12], files[4]]);
  await page.showSession("s");
  assert.equal(page.data.prompt, " 与 @图片1，参考@视频1");
  assert.deepEqual(Array.from(page.data.attached, (a) => a.id), ["p12", "vid"]);
  page.onUnload();
});

test("a delayed merge uses the latest material list, version and the user's latest draft", async () => {
  const h = harness(), p = h.page("agent"), api = h.service("agent");
  const { materialLabels, join } = h.service("../pages/agent/materials");
  const a = pic("a"), b = pic("b"), c = pic("c"), d = pic("d");
  const materials = materialLabels([a,b]);
  p.setData({ session: session(2,[a,b]), materials, attached: [materials[1]], prompt: "按@图片2" });
  api.updateSession = async () => session(4,[b,c]);
  api.sessionDetail = async () => {
    p.setData({ prompt: "还是按@图片2，保留台词" });
    return session(5,[b,c,d]);
  };
  await join(p,[c],[]);
  assert.equal(p.data.session.version, 5);
  assert.equal(p.data.prompt, "还是按@图片1，保留台词");
  assert.deepEqual(Array.from(p.data.attached, (file) => file.id), ["b","c"]);
  assert.equal(p.data.files.b.label,"图片1");
  p.onUnload();
});

test("saving a file refreshes a remote skill change without overriding a local selection in flight", async () => {
  for (const pending of [false, true]) {
    const h = harness(), p = h.page("agent"), api = h.service("agent");
    const { join } = h.service("../pages/agent/materials");
    const skills = ["poster","store"].map((id) => ({ id, name: id, output: "图片" }));
    const original = session(1, []);
    original.data.skills = ["store"];
    p.setData({ skills, session: original, ...h.service("../pages/agent/skills").skillState(skills, ["store"]) });
    if (pending) p.pendingSkills = Promise.resolve();
    api.updateSession = async () => {
      const result = session(3, [pic("a")]);
      result.data.skills = ["poster"];
      return result;
    };
    await join(p,[pic("a")],[]);
    assert.equal(p.data.pinnedSkills[0].id, pending ? "store" : "poster");
    assert.equal(p.data.session.data.skills[0], pending ? "store" : "poster");
    p.onUnload();
  }
});

test("rapid draft deletions preserve the surviving image and video IDs, including repeated mentions", async () => {
  const h = harness(), p = h.page("agent");
  const { materialLabels } = h.service("../pages/agent/materials");
  const files = [pic("a"), pic("b"), pic("c"), pic("d"), { id: "v", isVideo: true, data: { type: "video/mp4" } }];
  const materials = materialLabels(files);
  p.setData({ session: session(1, files), materials, attached: materials.map((m) => ({...m, fresh: true})),
    prompt:"@图片2，@图片4，@图片3，@视频1，@图片4" });
  h.service("agent").updateSession = async (id, version, patch) => {
    await new Promise(setImmediate);
    return session(version + 1, files.filter((m) => patch.assets.includes(m.id)));
  };
  await Promise.all(["b","a"].map((id) => p.detach({ currentTarget: { dataset: { id } } })));
  assert.equal(p.data.prompt,"，@图片2，@图片1，@视频1，@图片2");
  assert.equal(p.data.files.d.label, "图片2");
  assert.equal(p.data.files.c.label, "图片1");
  p.onUnload();
});

test("concurrent manual rename wins over automatic project naming without acknowledging unseen files", async () => {
  const h = harness(), p = h.page("agent"), puts = [];
  await h.api.signIn();
  p.setData({ session: session(3, [pic("old")]), skills: [{ id: "store", name: "探店视频" }],
    messages: [{ plan: { title: "自动标题" } }], projects: [] });
  h.wx.request = (o) => {
    if (o.method === "PUT") {
      puts.push(o.data);
      return o.success({ statusCode: 409, data: { error: "版本冲突" } });
    }
    o.success({ statusCode: 200, data: session(4,[pic("new")],"手动标题") });
  };
  await p.autoTitle();
  assert.equal(puts.length, 1);
  assert.equal(p.data.session.data.title, "手动标题");
  assert.equal(p.data.session.version, 3);
  p.onUnload();
});

test("changing skill cannot authorize overwriting a concurrent upload", async () => {
  const h = harness(), p = h.page("agent");
  p.setData({ session: session(7, [pic("a")]), skills: [{ id: "poster", name: "海报" }] });
  h.service("agent").updateSession = async () => {
    const row = session(9, [pic("a"), pic("other")]);
    row.data.skills = ["poster"];
    return row;
  };
  await p.toggleSkill({ currentTarget: { dataset: { id: "poster" } } });
  assert.equal(p.data.session.version, 7);
  assert.equal(p.data.pinnedSkills[0].id,"poster");
  p.onUnload();
});
