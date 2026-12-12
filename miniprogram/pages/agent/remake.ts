import { error, openPage } from "../../utils/api";
import { isNavigating } from "../../utils/navigation";
import { choose } from "../../services/choice";
import { passRemake } from "../../services/remake-entry";
import { douyinLink, ownWords, readLink } from "./link";
import { named } from "./mention";
import type { Labelled } from "./materials";

type Page = Parameters<typeof readLink>[0] & {
  data: {
    prompt: string; pinnedOn: Record<string, boolean>; editing: string;
    voiceBusy: boolean; voiceMode: boolean;
    current: { watches?: boolean; key?: string; name: string } | null;
  };
  visible: boolean;
  selectComponent?(id: string): { close?(): void } | null;
};

// Non-remake chat skills still read links into the conversation.
export async function importDraftLink(page: Page) {
  const { current: m, prompt } = page.data;
  if (m && !m.watches && !/^(deepseek|ark):/.test(m.key || "")) {
    error(new Error(`${m.name} 不能看视频，请换用 DeepSeek 或豆包后再复刻`));
    return false;
  }
  page.setData({ uploading: true });
  try {
    const rest = await readLink(page, prompt);
    if (page.destroyed || !rest) return false;
    page.setData({ prompt: rest });
    return true;
  } catch (err) {
    if (!page.destroyed) error(err);
    return false;
  } finally {
    if (!page.destroyed) page.setData({ uploading: false });
  }
}

// Preserve old projects with a pinned remake, and explicit new remake
// commands. A quoted draft or an analysis request must remain in chat.
export function wantsRemake(page: Page) {
  const { pinnedOn, editing, prompt, attached } = page.data;
  if (editing || /只检查|只诊断|分析|反推|提示词|为什么|怎么|如何|能不能|可以吗|不(?:要|用)?复刻|拆解|发布文案|写.{0,5}标题/.test(prompt)) return false;
  if (!pinnedOn.remake && Object.keys(pinnedOn).length) return false;
  const source = attached.some((a) => a.isVideo) || douyinLink(prompt) || /[@＠]视频\d+/.test(prompt);
  if (pinnedOn.remake && source) return true;
  return /^(?:请|帮我|请帮我)?一键复刻[。！!\s]*$/.test(prompt.trim()) ||
    !!source && /(?:一键复刻|复刻这|帮我复刻|做个同款|做同款)/.test(prompt);
}

function references(page: Page) {
  const { attached, materials, prompt } = page.data;
  const files = new Map<string, Labelled>();
  for (const m of attached) if (!m.mentioned || named(prompt, m.label)) files.set(m.id, m);
  for (const m of materials) if (named(prompt, m.label)) files.set(m.id, m);
  return Array.from(files.values());
}

export async function openRemake(this: Page) {
  const d = this.data;
  if (this.destroyed || isNavigating(this) || d.busy || d.uploading || d.voiceBusy || d.voiceMode || d.starting || d.choosing) return;
  const { session, prompt } = d;
  const files = references(this);
  const link = douyinLink(prompt);
  const videos = files.filter((m) => m.isVideo);
  const pictures = files.filter((m) => m.isImage);
  if (files.some((m) => m.isAudio)) return error(new Error("一键复刻支持原视频和替换图片，请先移除音频"));
  const sources = videos.map((m) => ({ key: m.id, title: m.label, icon: "video-camera", thumb: m.data.thumbnailUrl }));
  if (link) sources.push({ key: "link", title: "抖音链接", icon: "link", thumb: "" });
  this.selectComponent?.("#composer")?.close?.();
  this.setData({ choosing: true, skillsOpen: false, projectsOpen: false, mentionOpen: false });
  try {
    const pick = sources.length > 1 ? await choose("选择要复刻的原视频", sources) : sources[0]?.key;
    if (sources.length && !pick) return;
    if (this.destroyed || !this.visible || this.data.session?.id !== session?.id || this.data.prompt !== prompt ||
      references(this).map((a) => a.id).join() !== files.map((a) => a.id).join()) return;
    const video = videos.find((v) => v.id === pick);
    const words = d.pinnedSkills?.some((s) => s.starter === prompt) ? "" : ownWords(prompt, "");
    const note = /^(?:请|帮我|请帮我)?(?:一键)?(?:复刻(?:这个|这条|这段)?(?:视频)?|做个?同款)[。！!]*$/.test(words) ? "" : words;
    const url = "/pages/remake/index";
    const token = session || video || link || note || pictures.length
      ? passRemake({ project: session?.id, video, link: pick === "link" ? link : "", pictures, note }) : "";
    openPage(this, { url: token ? url + "?entry=" + token : url });
  } finally {
    if (!this.destroyed) this.setData({ choosing: false });
  }
}
