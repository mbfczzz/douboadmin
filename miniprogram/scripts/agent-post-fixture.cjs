const { harness } = require("./harness.cjs");

// The Agent's page on a project with finished videos, for what can be done to them in one tap.
const plain = (v) => JSON.parse(JSON.stringify(v));
const tap = (dataset) => ({ currentTarget: { dataset } });
const settle = async () => { for (let i = 0; i < 12; i++) await new Promise(setImmediate); };
// A sheet takes no tap in its first moments (a finger still on its way); these are taps once it has come to rest,
// with what the row's template gives them: its key and the points it shows.
const pickRow = (sheet, key) => { sheet.opened = sheet.painted = 0; sheet.pick(tap({ key, value: sheet.data.items.find((i) => i.key === key)?.value })); };
const shut = (sheet) => { sheet.opened = 0; sheet.close(); };
const config = {
  enabled: true, subtitles: true, removeSubtitles: true, stills: true, model: { id: "ai-mix", resolutions: ["720p"], durations: [10, 60] },
  translateLanguages: ["英语", "日语"], post: { erase: true, hear: true, dub: true, translate: true, separate: true },
  soundSkills: [["redub", "一键重新配音"], ["translate", "视频翻译配音"], ["effects", "AI 配音效"], ["music", "AI 背景音乐"], ["separate", "人声伴奏分离"]]
    .map(([id, name]) => ({ id: "sound-" + id, name, hint: "", icon: "sound" })),
};
const video = (id, input = {}) => ({ id, status: "succeeded", resultAssetId: "asset-" + id, createdAt: "2026-12-24T00:00:00Z", input: { kind: "video", prompt: "拍", sessionId: "p", assets: [], ...input } });
const skills = ["general", "series", "subtitles", "remove-subtitles", "sound-music"].map((id) => ({ id, name: id }));

// The Agent page with these jobs; server answers what a request asks for.
async function open(jobs, server = {}) {
  const h = harness(), p = h.page("agent"), asked = [], sheets = [], errors = [];
  await h.api.signIn();
  const list = jobs.slice();
  h.wx.showToast = ({ title }) => errors.push(title);
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1].split("?")[0], body = o.data && plain(o.data);
    const answer = (data, statusCode = 200) => queueMicrotask(() => o.success({ statusCode, data }));
    if (path !== "/jobs" || o.method === "POST") asked.push([path, body]);
    if (server[path]) { const r = server[path](body); return answer(r.error ? { error: r.error } : r, r.error ? 400 : 200); }
    if (path === "/mix/config") return answer(config);
    if (path === "/config") return answer({ models: [{ id: "chat", kind: "chat", name: "豆包", key: "ark:x" }] });
    if (path === "/jobs/quote") return answer({ units: body.mix?.aiMusic || body.mix?.post?.effects ? 1200 : 0, billingEnabled: true, sufficient: true, availableUnits: 99999 });
    if (path === "/jobs" && o.method === "POST") {
      const job = { id: "new" + asked.length, status: "queued", createdAt: new Date().toISOString(), input: { ...body, ...server.adds, prompt: body.prompt || "加字幕" } };
      list.unshift(job);
      return answer(job);
    }
    if (path === "/jobs") return answer({ items: list, total: list.length, page: 1, size: 12 });
    return answer({});
  };
  const component = h.component("components/choice-sheet");
  p.selectComponent = (id) => (id === "#choice-sheet" ? { open: (o) => (sheets.push(o), component.open(o)), get shown() { return component.shown; } } : null);
  h.pages.push(p);
  p.setData({ skills, session: { id: "p", version: 1, data: { title: "t", skill: "general", assets: [] }, assets: [] },
    ...h.service("../pages/agent/skills").skillState(skills, []), model: "chat" });
  await p.load(true);
  await settle();
  asked.length = 0;
  const pick = async (key) => { await settle(); pickRow(component, key); await settle(); };
  const posted = () => asked.filter(([path]) => path === "/jobs").map(([, body]) => body);
  return { h, p, asked, sheets, component, errors, pick, posted };
}

module.exports = { open, plain, tap, settle, config, video, pickRow, shut };
