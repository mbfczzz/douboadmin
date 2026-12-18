const { harness } = require("./harness.cjs");
const tick = () => new Promise(setImmediate);

async function prepare({ agent = false, fresh = true, hidden = false, storage = [] } = {}) {
  const h = harness(), dialogs = [], requests = [], videos = [];
  for (const [key, value] of storage) h.storage.set(key, value);
  h.storage.set("douboSession", { userId: "me", token: "active", expiresAt: Date.now()+60000 });
  const task = h.page("task-detail");
  const models = [
    { id: "video", name: "视频", kind: "video", referenceTypes: ["image", "video"],
      modes: ["omni_ref"], ratios: ["9:16"], durations: [5, 10], resolutions: ["720p"] },
    { id: "chat", name: "DeepSeek", kind: "chat" },
  ];
  h.service("../utils/config-cache").loadConfig = async () => ({ models });
  h.service("hot-breakdown").fetchBreakdown = async () => ({
    subjects: [], shots: [{ start: 0, end: 10, action: "转身", scene: "餐厅", camera: "中景" }],
  });
  h.service("reference-clip").referenceClip = async () => "clip";
  h.api.submitInput = async (input) => { videos.push(input); return { id: "video" }; };
  h.service("request").request = async (url, method, input) => {
    if (url === "/remake/upload" || url === "/hot/videos/123/import") return { id: "task" };
    requests.push({ url, method, input });
    if (url === "/remake/prompt") {
      const picture = input.images ? "，参考@图片1" : "";
      return { prompt: "参考@视频1。0–" + input.seconds + "秒：餐厅，人物转身" + picture + "，中景。" };
    }
    throw Error("Unexpected request: " + url);
  };
  h.service("dialog").ask = options => new Promise(resolve => dialogs.push({ options, resolve }));
  if (fresh) {
    const page = h.page("remake");
    h.wx.redirectTo = () => {};
    if (agent) page.entry = { link: "", project: "a", note: "保留台词", pictures: [] };
    page.uploadId = agent ? "" : "source";
    page.setData({ video: { title: "原片", text: "", id: "123" }, seconds: 10 });
    await page.start();
  }
  task.onLoad({ id: "task" });
  if (hidden) task.onHide();
  task.setData({ job: { id: "task", userId: "me", resultAssetId: "orig", status: "succeeded",
    input: { kind: "import", purpose: "remake", sourceId: "source", duration: 10, prompt: "一键复刻：原片", assets: [] } } });
  const open = async () => {
    await Promise.all([task.loadSwaps(), task.loadRemakeModels()]);
    await tick();
  };
  await open();
  return { h, models, task, dialogs, requests, videos, open };
}

function chooseSpec(task, key, index) {
  task.openRemakeSpec({ currentTarget: { dataset: { key } } });
  return task.changeRemakeSpec({ detail: { id: task.data.specMenu.items[index].id } });
}

function splitModels(models) {
  models.push({ ...models[0], id: "reference", settings: { remakeReferenceEnabled: true } });
  models[0].settings = { remakeVideoEditEnabled: true, remakeReferenceEnabled: true };
}

module.exports = { prepare, tick, chooseSpec, splitModels };
