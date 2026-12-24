const { test } = require("node:test");
const assert = require("node:assert/strict");
const { fixture, file, later } = require("./agent-ux-fixture.cjs");
const plain = (v) => JSON.parse(JSON.stringify(v));

// 发送: what holds a message back says why, and leaves what was written.
async function composer(model = { id: "chat", name: "DeepSeek", referenceTypes: [] }) {
  const { h, p, files } = await fixture(), sent = [], said = [], calls = [];
  h.wx.showToast = ({ title }) => said.push(title);
  h.service("chat-model").chatModel = async () => model;
  h.api.submitInput = async (input) => (sent.push(input), { id: "j" + sent.length, input, status: "queued", createdAt: new Date().toISOString() });
  for (const name of ["load", "loadModels", "loadSession", "showSession"]) p[name] = async (...args) => void calls.push([name, ...args]);
  p.poll = p.priceLatest = p.refreshChatPrice = p.pricePost = () => {};
  p.setData({ model: model.id, messages: [], limit: 2000 });
  return { h, p, files, sent, said, calls };
}

test("a model that cannot see pictures does not take a message with one; too long a message is not sent either", async () => {
  const blind = await composer({ id: "chat", name: "DeepSeek" }); // one that says nothing of what it can see sees nothing
  blind.p.setData({ prompt: "参考这张图写文案", attached: blind.files });
  await blind.p.send();
  assert.deepEqual([blind.sent.length, blind.said], [0, ["DeepSeek 看不到图片，请换成能识图的模型"]]);
  const { p, files, sent, said } = await composer();
  p.setData({ prompt: "参考这张图写文案", attached: files });
  await p.send();
  assert.deepEqual([sent.length, said, p.data.busy, p.data.prompt, p.data.attached.length], [0, ["DeepSeek 看不到图片，请换成能识图的模型"], false, "参考这张图写文案", 1]);
  p.setData({ attached: [], prompt: "写".repeat(11), limit: 10 });
  await p.send();
  assert.deepEqual([sent.length, said.at(-1), p.data.prompt.length], [0, "超出字数限制，请精简描述", 11]);
  p.setData({ prompt: "写".repeat(10) });
  await p.send();
  assert.deepEqual([sent.length, sent[0].assets, p.data.prompt], [1, [], ""]);
});

test("a model taken off sale reloads the models; a project deleted elsewhere falls back to the ones left", async () => {
  const { h, p, said, calls } = await composer();
  for (const [why, then] of [["模型已下架，请重新选择", ["loadModels"]], ["创作项目不存在", ["loadSession", "load"]], ["网络异常", []]]) {
    calls.length = 0;
    h.api.submitInput = async () => { throw new Error(why); };
    p.setData({ prompt: "你好" });
    await p.send();
    await later();
    assert.deepEqual([said.at(-1), calls.map(([name]) => name), p.data.busy, p.data.prompt], [why, then, false, "你好"], why);
  }
  p.loadModels = async () => { throw new Error("读不到模型"); }; // the models cannot be read again either: one thing is said, not two
  h.api.submitInput = async () => { throw new Error("模型已下架，请重新选择"); };
  const before = said.length;
  await p.send();
  await later();
  assert.deepEqual([said.slice(before), p.data.busy], [["模型已下架，请重新选择"], false]);
});

test("a card's words wait for the reply being written and for files on their way, and never go twice", async () => {
  const { h, p, sent, said } = await composer();
  const { sayAbout } = h.service("../pages/agent/send");
  const writing = (minutes) => ({ id: "c", status: "running", createdAt: new Date(Date.now() - minutes * 60000).toISOString(), input: { kind: "chat" } });
  p.history = [writing(1)];
  await sayAbout(p, "接着这条视频往下拍", "v");
  p.history = [];
  p.setData({ uploading: true });
  await sayAbout(p, "接着这条视频往下拍", "v");
  assert.deepEqual([sent.length, said], [0, ["上一条还在回复，稍等一下再发", "素材还在上传，稍等一下再发"]]);
  p.setData({ uploading: false, prompt: "写到一半" });
  for (const held of ["busy", "starting", "choosing"]) { // already doing something the user asked for: nothing is said
    p.setData({ [held]: true });
    await sayAbout(p, "接着这条视频往下拍", "v");
    p.setData({ [held]: false });
  }
  assert.deepEqual([sent.length, said.length], [0, 2]);
  p.history = [writing(11)]; // a reply stuck this long no longer holds the next one back
  await Promise.all([sayAbout(p, "接着这条视频往下拍", "v"), sayAbout(p, "接着这条视频往下拍", "v")]);
  assert.deepEqual(plain([sent.map((i) => [i.kind, i.prompt, i.about, i.assets]), p.data.prompt, p.data.busy]), [[["chat", "接着这条视频往下拍", "v", []]], "写到一半", false]);
  p.setData({ session: null });
  await sayAbout(p, "接着这条视频往下拍", "v"); // said of a video of a project: there is none
  assert.equal(sent.length, 1);
});

test("a first message starts a project once; one opened meanwhile is not written into", async () => {
  const first = await composer();
  const row = { id: "N", version: 1, data: { skill: "general", title: "新项目", assets: [] } };
  first.h.service("agent").createSession = async () => row;
  first.p.setData({ session: null, projects: [], prompt: "做一条探店视频" });
  await first.p.send();
  assert.deepEqual(plain([first.sent.map((i) => i.sessionId), first.p.data.session.id, first.p.data.projects.map((x) => x.id)]), [["N"], "N", ["N"]]);

  const raced = await composer();
  raced.h.service("agent").createSession = async () => (raced.p.setData({ session: { ...row, id: "other", assets: [] } }), row);
  raced.p.setData({ session: null, prompt: "做一条探店视频" });
  await raced.p.send();
  assert.deepEqual([raced.sent.length, raced.p.data.session.id, raced.p.data.busy, raced.p.data.prompt], [0, "other", false, "做一条探店视频"]);

  const switched = await composer(); // another model chosen while the project was made: its price was never shown
  switched.h.service("agent").createSession = async () => (switched.p.setData({ model: "another" }), row);
  switched.p.setData({ session: null, projects: [], prompt: "做一条探店视频" });
  await switched.p.send();
  assert.deepEqual([switched.sent.length, switched.p.data.session.id, switched.p.data.busy, switched.p.data.prompt], [0, "N", false, "做一条探店视频"]);
});

test("what the server attached for the user is read into the project, once", async () => {
  const { h, p, calls } = await composer();
  h.api.submitInput = async (input) => ({ id: "j", status: "queued", createdAt: new Date().toISOString(), input: { ...input, assets: ["made-here"] } });
  p.setData({ prompt: "把刚才这张图做成视频" });
  await p.send();
  assert.deepEqual(calls.filter(([name]) => name === "showSession"), [["showSession", "A"]]);
  calls.length = 0;
  p.history = []; // its reply has come
  p.setData({ prompt: "再来一次", materials: [...p.data.materials, { ...file("made-here"), label: "图片2" }] });
  await p.send();
  assert.deepEqual([calls.filter(([name]) => name === "showSession"), p.data.prompt], [[], ""]);

  const said = [];
  h.wx.showToast = ({ title }) => said.push(title);
  p.showSession = async () => { throw new Error("读不到项目"); }; // the message went: failing to read the project again is not its failure
  p.history = [];
  p.setData({ prompt: "第三次", materials: p.data.materials.slice(0, -1) });
  await p.send();
  await later();
  assert.deepEqual([said, p.data.prompt, p.data.busy], [[], "", false]);
});

test("a message that went is known as sent even when the conversation cannot be read again: the same words do not go twice", async () => {
  const { h, p, sent, said } = await composer();
  const { sayAbout } = h.service("../pages/agent/send");
  p.load = async () => { throw new Error("对话加载失败"); }; // the reply is on its way, the list could not be read
  await sayAbout(p, "接着这条视频往下拍", "v");
  await sayAbout(p, "接着这条视频往下拍", "v"); // tapped again: nothing new was seen
  assert.deepEqual([sent.length, said.at(-1), p.history.length, p.data.busy], [1, "上一条还在回复，稍等一下再发", 1, false]);
});
