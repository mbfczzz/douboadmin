import type { SessionDetail, Skill } from "../../services/agent";
import { douyinLink, ownWords } from "./link";
import { choose } from "../../services/choice";
import { toolPage } from "../../services/video-tools";
import { openPage } from "../../utils/navigation";
import type { ChatMessage } from "../../services/types";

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
  if (all.some((s) => s.id === "subtitles")) clips.splice(2, 0, { id: "post", label: "后期", value: "" }); // open here (post.ts workOver)
  return { image: choices(image), video: clips, link: choices(video, true) };
}

type Page = {
  data: {
    session: SessionDetail | null; messages: ChatMessage[]; prompt: string; attached: { id: string; label: string; isVideo: boolean }[];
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
  workOver(asset: string): Promise<void>;
  quick(e: WechatMiniprogram.TouchEvent): void;
  toggleSkill(e: WechatMiniprogram.TouchEvent): Promise<void> | void;
};

const attachedVideo = async (page: Page) => {
  const videos = page.data.attached.filter((m) => m.isVideo);
  if (videos.length < 2) return videos[0]?.id || "";
  return choose("选择要处理的视频", videos.map((m) => ({ key: m.id, title: m.label, icon: "video-camera" })));
};

// A tool's page (技能 → 视频后期), with the video attached or made last; when
// that one came of the same tool, as it was set up.
async function openVideoTool(page: Page, path: string) {
  const d = page.data;
  if (d.busy || d.uploading || d.voiceBusy || d.choosing || d.starting) return;
  page.setData({ skillsOpen: false, projectsOpen: false });
  const chosen = await attachedVideo(page);
  if (chosen === null || page.destroyed) return;
  const made = d.messages.slice().reverse().find((m) => m.gen?.asset && (!chosen || m.gen.asset === chosen))?.gen;
  const again = made?.redo?.startsWith(path + "?job=") ? made.redo : "";
  openPage(page, { url: toolPage(again || path, chosen || made?.asset, d.session?.id) });
}

export async function openSubtitles(this: Page, e: WechatMiniprogram.TouchEvent) {
  const id = e.currentTarget.dataset.id;
  if (id === "remove-subtitles" && this.data.removalAvailable) await openVideoTool(this, "/pages/mix/remove-subtitles");
  if (id === "subtitles" && this.data.subtitlesAvailable) await openVideoTool(this, "/pages/mix/subtitles");
}

export async function openSound(this: Page, e: WechatMiniprogram.TouchEvent) {
  const id = String(e.currentTarget.dataset.id);
  if (this.data.soundSkills.some((s) => s.id === id)) await openVideoTool(this, "/pages/mix/sound?action=" + encodeURIComponent(id.slice(6)));
}

// Never send here. A pin must succeed before the new draft is offered.
export async function useSkillAction(this: Page, e: WechatMiniprogram.TouchEvent) {
  const { id, value } = e.currentTarget.dataset;
  if (id === "remake") return this.openRemake();
  if (id === "frame") return this.quick(e);
  if (id === "post") {
    const asset = await attachedVideo(this);
    if (asset && !this.destroyed) await this.workOver(asset);
    return;
  }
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
