import type { SessionDetail, Skill } from "../../services/agent";
import { douyinLink, ownWords } from "./link";
import { choose } from "../../services/choice";
import { openPage } from "../../utils/navigation";

const video = [
  { id: "remake", label: "一键复刻", value: "" },
  { id: "teardown", label: "反推提示词", value: "按镜头拆解这段视频，反推可直接使用的提示词。" },
  { id: "remix", label: "改风格", value: "保留视频的动作和节奏，给我三个不同的画面风格供选择。" },
];
const image = [
  { id: "portrait", label: "拍写真", value: "用照片中的人物拍一组自然光写真，保留本人的五官和发型。" },
  { id: "poster", label: "做主图", value: "用商品图做一张电商主图，保留包装和商品细节，突出主体。" },
  { id: "product", label: "带货视频", value: "用商品图做一条 15 秒带货视频，先展示使用场景，再拍商品细节。" },
  { id: "store", label: "拍探店", value: "把这些照片串成一条探店视频，按顾客到店的顺序安排镜头。" },
  { id: "image", label: "做海报", value: "用参考图做一张竖版海报，突出主体，顶部留出标题位置。" },
  { id: "unboxing", label: "拍开箱", value: "围绕图中商品做一条开箱视频，从拆包装拍到上手使用。" },
  { id: "dramasale", label: "剧情带货", value: "给图中商品设计一段有反转的小剧情，让商品自然出场。" },
  { id: "showcase", label: "展示产品", value: "用环绕镜头展示图中产品，再拍材质和细节特写。" },
  { id: "adfilm", label: "拍广告", value: "用图中产品拍一条广告，突出材质和光影，最后用产品全景收尾。" },
  { id: "talk", label: "做口播", value: "用照片中的人物做口播，保留本人的五官和发型，口播主题是" },
  { id: "comic", label: "漫画演绎", value: "按图中的漫画分镜做视频，保留原画风和人物造型。" },
  { id: "vlog", label: "拍 Vlog", value: "用这些照片做一段第一人称的日常 Vlog，搭配自然的旁白。" },
];

export const skillUpload: Record<string, string> = {};
image.forEach((a) => (skillUpload[a.id] = "image"));
video.forEach((a) => (skillUpload[a.id] = "video"));

// Put the current skill first. A shortcut switches directly to its skill.
export function skillActions(all: Skill[], pinned: string[]) {
  const choices = (items: typeof video, link = false) => {
    const available = items.filter((a) => all.some((s) => s.id === a.id && (!link || s.link)));
    const fixed = available.filter((a) => pinned.includes(a.id));
    return [...fixed, ...available.filter((a) => !fixed.includes(a))].slice(0, 3);
  };
  const clips = choices(video);
  if (all.some((s) => s.id === "subtitles")) {
    const menu = all.some((s) => s.id === "remove-subtitles");
    clips.splice(2, 0, { id: menu ? "subtitle-menu" : "subtitles", label: menu ? "字幕" : "配字幕", value: "" });
  }
  return { image: choices(image), video: clips, link: choices(video, true) };
}

type Page = {
  data: {
    session: SessionDetail | null; prompt: string; attached: { id: string; label: string; isVideo: boolean }[];
    subtitlesAvailable: boolean;
    removalAvailable: boolean;
    soundSkills: Skill[];
    pinnedOn: Record<string, boolean>; pinnedSkills: Skill[];
    busy: boolean; uploading: boolean; starting: boolean; choosing: boolean; voiceBusy: boolean;
  };
  destroyed: boolean;
  refreshChatPrice?(delay: number): Promise<void>;
  setData(data: Record<string, unknown>): void;
  newProject(e: WechatMiniprogram.TouchEvent): Promise<void>;
  openRemake(): Promise<void>;
  toggleSkill(e: WechatMiniprogram.TouchEvent): Promise<void> | void;
};

// Only direct requests to caption an existing video open the tool. Do not
// intercept creative briefs, questions, or requests for no subtitles.
export function asksForSubtitles(text: string) {
  return /^(?:请)?(?:帮我)?(?:给|为)?(?:这个|这条|这段|刚才的|上一个|上一条)?(?:视频|原片|原视频|作品)?(?:一键|自动)?(?:配|加|添加|生成)(?:上|个)?字幕[。！!]*$/.test(text.replace(/\s/g, ""));
}

// "生成视频不要字幕" must stay a generation request, not an edit.
export function asksToRemoveSubtitles(text: string) {
  const command = text.replace(/\s/g, "").replace(/[。！!]+$/, "").replace(/^(?:请)?(?:帮我)?(?:把|给|为)?/, "")
    .replace(/(?:这个|这条|这段|上一个|刚才的|上一条)?(?:原?视频|原片|作品)(?:里|上|中)?的?/, "");
  return /^(?:一键)?(?:(?:去|去掉|去除|移除|删除)字幕|字幕(?:去掉|去除|移除|删除))$/.test(command);
}

async function openVideoTool(page: Page, path: string, asset: string, recent: string) {
  const d = page.data;
  if (d.busy || d.uploading || d.voiceBusy || d.choosing || d.starting) return;
  page.setData({ skillsOpen: false, projectsOpen: false });
  const videos = d.attached.filter((m) => m.isVideo);
  let id = asset;
  if (!id && videos.length === 1) id = videos[0].id;
  if (!id && videos.length > 1) {
    const chosen = await choose("选择要处理的视频", videos.map((m) => ({ key: m.id, title: m.label, icon: "video-camera" })));
    if (!chosen || page.destroyed) return;
    id = chosen;
  }
  if (!id) id = recent;
  const separator = path.includes("?") ? "&" : "?";
  openPage(page, { url: path + (id ? separator + "asset=" + encodeURIComponent(id) : "") });
}

export async function openSubtitles(this: Page, e?: WechatMiniprogram.TouchEvent, recent = "", remove = false) {
  const data = e?.currentTarget.dataset;
  let id = remove ? "remove-subtitles" : data?.id || "subtitles";
  if (id === "subtitle-menu" && this.data.removalAvailable) {
    id = await choose("处理字幕", [
      { key: "subtitles", title: "一键配字幕", hint: "识别原声，或按画面时间加字幕", icon: "subtitle" },
      { key: "remove-subtitles", title: "视频去字幕", hint: "框选字幕，预览修补效果", icon: "brush" },
    ]);
  }
  if (!id || this.destroyed) return;
  if (id === "remove-subtitles" && this.data.removalAvailable) {
    return openVideoTool(this, "/pages/mix/remove-subtitles", data?.asset || "", recent);
  }
  if (id === "subtitles" && this.data.subtitlesAvailable) await openVideoTool(this, "/pages/mix/subtitles", data?.asset || "", recent);
}

const commands: Record<string, string> = {
  重新配音: "redub", 换配音: "redub", 配音效: "effects", 加音效: "effects", 加背景音乐: "music",
  分离人声和伴奏: "separate", 人声分离: "separate", 翻译配音: "translate", 翻译视频: "translate", 加配乐: "music", 多角色配音: "cast",
};

export function soundCommand(text: string, skills: Skill[]) {
  const value = text.replace(/\s/g, "").replace(/[。！!]+$/, "");
  const verb = value.replace(/^(?:请)?(?:帮我)?(?:给|为)?(?:这个|这条|刚才的|上一条)?(?:视频|原片)?/, "");
  return skills.find((s) => s.name.replace(/\s/g, "") === value || s.id === "sound-" + commands[verb])?.id;
}

export async function openSound(this: Page, e?: WechatMiniprogram.TouchEvent, command = "", recent = "") {
  const skills = this.data.soundSkills;
  if (!skills.length) return;
  const id = command || e?.currentTarget.dataset.id || await choose("编辑视频声音",
    skills.map((s) => ({ key: s.id, title: s.name, hint: s.hint, icon: s.icon })));
  if (!id || this.destroyed || !skills.some((s) => s.id === id)) return;
  await openVideoTool(this, "/pages/mix/sound?action=" + encodeURIComponent(id.slice(6)), e?.currentTarget.dataset.asset || "", recent);
}

// Never send here. A pin must succeed before the new draft is offered.
export async function useSkillAction(this: Page, e: WechatMiniprogram.TouchEvent) {
  const { id, value } = e.currentTarget.dataset;
  if (id === "remake") return this.openRemake();
  if (id === "subtitles" || id === "subtitle-menu") return openSubtitles.call(this, e);
  const { session, prompt, attached, busy, uploading, starting, choosing, voiceBusy, pinnedSkills } = this.data;
  if (busy || uploading || starting || choosing || voiceBusy) return;
  const link = douyinLink(prompt);
  if (value && link && prompt.includes(value)) return;
  if (prompt.trim() && !link && !pinnedSkills.some((s) => s.starter === prompt)) return;
  const ids = attached.map((a) => a.id).join();
  this.setData({ choosing: true });
  try {
    if (!session) await this.newProject(e);
    else if (!this.data.pinnedOn[id]) await this.toggleSkill(e);
    if (this.destroyed || !this.data.pinnedOn[id] || (session && this.data.session?.id !== session.id)) return;
    if (this.data.prompt !== prompt || this.data.attached.map((a) => a.id).join() !== ids) return;
    const draft = link ? [link, ownWords(prompt, ""), value].filter(Boolean).join("\n") : value;
    this.setData({ prompt: draft, undoQuick: false, mentionOpen: false });
    void this.refreshChatPrice?.(250);
  } finally {
    if (!this.destroyed) this.setData({ choosing: false });
  }
}
