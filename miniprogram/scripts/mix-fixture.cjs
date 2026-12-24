const { harness } = require("./harness.cjs");

// The pages of 字幕, 去字幕 and 声音, opened on a video of an Agent project.
const plain = (v) => JSON.parse(JSON.stringify(v));
const tap = (dataset) => ({ currentTarget: { dataset } });
const settle = async () => { for (let i = 0; i < 12; i++) await new Promise(setImmediate); };
const skill = (action, name) => ({ id: "sound-" + action, name });
const config = {
  enabled: true, subtitles: true, removeSubtitles: true, stills: true, toolSeconds: 360, scriptLimit: 1000, post: { hear: true, erase: true, dub: true },
  model: { id: "ai-mix", resolutions: ["720p", "1080p"], durations: [10, 15, 60] }, soundLanguages: ["英语", "日语"], translateLanguages: ["日语", "英语"],
  soundSkills: [skill("music", "AI 背景音乐"), skill("separate", "人声伴奏分离"), skill("translate", "视频翻译配音"),
    skill("cast", "多角色配音"), skill("effects", "AI 配音效")], arrange: true, transcribe: true, maxDialogueLines: 4,
  soundModel: { id: "seed", rate: 0.05, watchRate: 0.24, effectSeconds: 10 }, soundTools: { separate: { id: "sep", rate: 0.02 }, translate: { id: "tra", rate: 0.2 } },
  voiceModels: [{ id: "tts", name: "配音", voices: ["女声", "男声"] }],
};
const video = (duration = 12.5) => ({ id: "v", version: 1, data: { type: "video/mp4", size: 9, duration, width: 1080, height: 1920, url: "/m/v.mp4" } });
const frame = { width: 1080, height: 1920, hasTrack: false };
const heard = [{ text: "你终于来了。", start: 1, end: 3 }, { text: "我等了你很久。", start: 4, end: 6 }];

// server: what this server's /mix/config has otherwise (an older one lacks some of it).
async function open(file, options, { from = "pages/agent/index", saved, source = video(), refuse, server } = {}) {
  const h = harness(), p = h.page("mix", file), sent = [], back = [], asked = [], plans = [];
  await h.api.signIn();
  h.wx.navigateBack = () => back.push(1);
  h.wx.showToast = ({ title }) => asked.push(title);
  h.wx.showActionSheet = (o) => o.success({ tapIndex: 0 }); // a question asked on a sheet: its first answer, unless a test says otherwise
  h.wx.request = (o) => {
    const path = o.url.split("/api")[1], body = o.data && plain(o.data);
    const answer = (data, statusCode = 200) => queueMicrotask(() => o.success({ statusCode, data }));
    asked.push(path);
    if (path === "/mix/config") return answer({ ...config, ...server });
    if (path === "/assets/v") return answer(source);
    if (path === "/jobs/old") return answer({ id: "old", status: "succeeded", input: saved });
    if (path === "/mix/transcript") return answer({ status: "done", lines: heard });
    if (path === "/mix/subtitle-frame") return answer({ ...frame, image: body.box ? "repaired" : "original" });
    if (path === "/mix/sound-plan") return (plans.push(body), answer({ text: "写好的", start: 2.5, volume: 40, hint: "从开门处开始" }));
    if (path === "/jobs/quote") return answer({ units: 0, billingEnabled: true, sufficient: true });
    if (path !== "/jobs") return answer({});
    sent.push(body);
    return refuse?.(body) ? answer({ error: "创作项目不存在" }, 400) : answer({ id: "made", status: "queued", input: body });
  };
  h.pages.push({ route: from }, p);
  p.onLoad(options);
  await settle();
  return { h, p, sent, back, asked, plans };
}

module.exports = { open, plain, tap, settle, video };
