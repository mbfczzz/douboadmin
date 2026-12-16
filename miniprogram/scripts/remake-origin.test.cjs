const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const asset = (id, type) => ({ id, data: { type, url: id } });
const project = (ids) => ({ id: "proj", version: 1, data: { title: "t", skill: "general", assets: ids.map((a) => a.id) }, assets: ids });

// Reopened from the queue (nothing handed over in memory), a 一键复刻 from
// the Agent rebuilds its project, the pictures attached then and the
// request, its numbers renamed to what those materials are called now.
test("a remake reopened later goes back to its Agent project with the request, renumbered", async () => {
  const h = harness();
  // 图片1 (p0) was removed from the project since: p2, once 图片3, is 图片2 now.
  h.service("request").request = async () => project([asset("v", "video/mp4"), asset("p1", "image/jpeg"), asset("p2", "image/png")]);
  const { restoreRemakeEntry } = h.service("../pages/task-detail/remake-origin");
  const set = {};
  const page = { destroyed: false, data: { job: { id: "task" } }, setData: (v) => Object.assign(set, v) };
  const origin = { project: "proj", note: "女主换成@图片3，杯子换成@图片1", refs: { "图片3": "p2", "图片1": "p0", "视频1": "v" } };
  await restoreRemakeEntry(page, { id: "task", input: { remakeOrigin: origin } });
  assert.equal(page.entry.project, "proj");
  assert.equal(page.entry.note, "女主换成@图片2，杯子换成@图片0", "a removed picture is not silently another one");
  assert.deepEqual(page.entry.pictures.map((p) => [p.id, p.label]), [["p2", "图片2"]], "only what was attached then");
  assert.equal(page.entry.video.id, "v");
  assert.equal(set.candidateCount, 1);
  // Handed over in memory already: left as it is.
  await restoreRemakeEntry(page, { id: "task", input: { remakeOrigin: { project: "other" } } });
  assert.equal(page.entry.project, "proj");
});

test("a deleted project is left out; a network failure keeps it", async () => {
  const h = harness();
  const { RequestError } = h.service("errors");
  const { restoreRemakeEntry } = h.service("../pages/task-detail/remake-origin");
  const job = { id: "task", input: { remakeOrigin: { project: "proj", note: "换成我" } } };
  h.service("request").request = async () => { throw new RequestError(404, "创作项目不存在或已删除"); };
  const gone = { destroyed: false, data: { job: { id: "task" } }, setData() {} };
  await restoreRemakeEntry(gone, job);
  assert.deepEqual([gone.entry.project, gone.entry.note], [undefined, "换成我"]);
  h.service("request").request = async () => { throw new Error("连接失败"); };
  const offline = { destroyed: false, data: { job: { id: "task" } }, setData() {} };
  await restoreRemakeEntry(offline, job);
  assert.equal(offline.entry.project, "proj", "checked again when it is generated");
});

test("the remake page sends the Agent project, request and its materials with the task", async () => {
  const h = harness();
  const sent = [];
  h.service("request").request = async (path, method, body) => (sent.push([path, body]), { id: "task" });
  const { startUploadRemake, startRemake } = h.service("hot-import");
  await startUploadRemake("vid", { title: "t", duration: 9 }, [], { project: "proj", note: "换成@图片2", pictures: [{ id: "p2", label: "图片2" }], video: { id: "v", label: "视频1" } });
  await startRemake("123", { title: "t", text: "", duration: 9 }, []);
  assert.deepEqual(JSON.parse(JSON.stringify([sent[0][1].project, sent[0][1].note, sent[0][1].refs])), ["proj", "换成@图片2", { "图片2": "p2", "视频1": "v" }]);
  assert.equal(sent[1][1].project, undefined, "from outside the Agent: no project");
});
