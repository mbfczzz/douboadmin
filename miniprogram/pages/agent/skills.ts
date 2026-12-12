import { error } from "../../utils/api";
import { updateSession } from "../../services/agent";
import type { Skill, SessionDetail, SessionRow } from "../../services/agent";
import { skillActions } from "./skill-actions";
import { collect } from "../../utils/compat";

type Page = {
  data: {
    session: SessionDetail | null;
    busy: boolean;
    uploading: boolean;
    starting: boolean;
    choosing: boolean;
    voiceBusy: boolean;
    prompt: string;
    editing: string;
    pinnedSkills: Skill[];
    skills: Skill[];
    skillsOpen: boolean;
    newSkillsOpen: boolean;
  };
  destroyed: boolean;
  skillChange?: number; // the newest change asked (taps in quick succession)
  remakeWasPinned?: boolean;
  pendingSkills?: Promise<void>;
  savingPins?: { project: string; confirmed: string[] };
  inspectRemake?(): void;
  setData(data: Record<string, unknown>): void;
  closeSkills(): Promise<void>;
  toggleSkill(e: WechatMiniprogram.TouchEvent): Promise<void> | undefined;
  openSubtitles(e: WechatMiniprogram.TouchEvent): Promise<void>;
  openSound(e: WechatMiniprogram.TouchEvent): Promise<void>;
  newProject(e: WechatMiniprogram.TouchEvent): Promise<void>;
};

// Older projects appended selections. Keep only the last available one.
function single(ids: string[], all?: Skill[]) {
  for (let i = ids.length - 1; i >= 0; i--) {
    const id = ids[i];
    if (!isVideoTool(id) && (!all || all.some((s) => s.id === id))) return [id];
  }
  return [];
}

export function pinnedOf(s?: SessionRow | null, all?: Skill[]): string[] {
  if (!s) return [];
  const { skill, skills } = s.data;
  return single(skills || (skill && skill !== "general" ? [skill] : []), all);
}

// Reuse the last projects' choices without saving a separate usage history.
const labels: Record<string, string> = {
  remake: "做同款", teardown: "拆解视频", product: "带货视频", portrait: "拍写真",
  optimize: "改提示词", review: "查提示词", poster: "做主图", store: "拍探店",
};
const isVideoTool = (id: string) => id === "subtitles" || id === "remove-subtitles" || id.startsWith("sound-");
export function quickStarts(all: Skill[], projects: SessionRow[]) {
  const options = all.filter((s) => s.output !== "辅助" && s.id !== "general" && !isVideoTool(s.id));
  const recent = Array.from(new Set(collect(projects, (p) => pinnedOf(p, all)))).filter((id) => options.some((s) => s.id === id));
  const ids = new Set([...recent.slice(0, 2), "remake", "teardown", "product", "portrait", ...options.map((s) => s.id)]);
  return collect(Array.from(ids), (id) => {
    const s = options.find((skill) => skill.id === id);
    return s ? [{ id, name: s.name, label: labels[id] || s.name, icon: s.icon }] : [];
  }).slice(0, 4);
}

// Group related skills for display only. Keep the server's order within
// each section and show new categories even on older clients.
const sections = [
  { name: "视频创作", icon: "video-camera", categories: ["通用", "真人出镜", "剧情故事", "知识科普"] },
  { name: "带货与广告", icon: "shop", categories: ["带货转化", "广告质感"] },
  { name: "图片设计", icon: "image", categories: ["图片设计"] },
  { name: "复刻与拆解", icon: "scan", categories: ["复刻同款", "拆解分析"] },
  { name: "视频后期", icon: "cut", categories: ["视频后期"] },
  { name: "文案与辅助", icon: "edit", categories: ["文案提示词", "辅助加工"] },
];

function groupSkills(all: Skill[]) {
  type Option = { id: string; name: string; icon: string; label: string; tool: boolean };
  const groups = sections.map(({ name, icon }) => ({ name, icon, items: [] as Option[] }));
  for (const skill of all) {
    const { id, name, category } = skill;
    const tool = isVideoTool(id);
    const source = tool ? "视频后期" : category || "";
    const section = sections.find((s) => s.categories.includes(source));
    const title = section?.name || source || "通用";
    let group = groups.find((g) => g.name === title);
    if (!group) {
      group = { name: title, icon: "app", items: [] };
      groups.push(group);
    }
    const hint = skill.usage || skill.hint;
    group.items.push({ id, name, icon: skill.icon || "app", label: hint ? name + "，" + hint : name, tool });
  }
  return groups.filter((g) => g.items.length);
}

// What the page shows for a project's skills (and an empty page's picker).
export function skillState(all: Skill[], pinned: string[] = []) {
  const ids = single(pinned, all);
  const chosen = all.find((s) => s.id === ids[0]);
  const general = all.find((s) => s.id === "general");
  const on: Record<string, boolean> = {};
  if (chosen) on[chosen.id] = true;
  return {
    subtitlesAvailable: all.some((s) => s.id === "subtitles"),
    removalAvailable: all.some((s) => s.id === "remove-subtitles"),
    soundSkills: all.filter((s) => s.id.startsWith("sound-")),
    actions: skillActions(all, ids),
    skillGroups: groupSkills(all),
    pinnedSkills: chosen ? [chosen] : [],
    pinnedOn: on,
    linkSkill: !!chosen?.link,
    examples: ((chosen || general)?.examples || []).slice(0, 4),
    followUps: (chosen?.followUps || []).slice(0, 4),
    skillPlaceholder: chosen?.placeholder || "",
  };
}

// Show taps immediately, serialize whole-list writes so a conflict retry
// cannot overwrite a later tap. Roll back to the last acknowledged list.
async function apply(page: Page, skills: string[]) {
  const s = page.data.session;
  if (!s) return;
  const previous = page.pendingSkills;
  const batch = page.savingPins?.project === s.id ? page.savingPins : { project: s.id, confirmed: s.data.skills || pinnedOf(s) };
  page.savingPins = batch;
  const mine = (page.skillChange = (page.skillChange || 0) + 1);
  page.setData({ session: { ...s, data: { ...s.data, skills } }, ...skillState(page.data.skills, skills) });
  try {
    if (previous) await previous;
    const version = page.data.session?.id === s.id ? page.data.session.version : s.version;
    const row = await updateSession(s.id, version, { skills });
    if (row.data && row.data.skills?.join() !== skills.join()) throw new Error("技能未保存，请重新打开项目后再试");
    batch.confirmed = skills;
    const now = page.data.session;
    if (!page.destroyed && now?.id === s.id && row.version > now.version) page.setData({ session: { ...now, version: row.version } });
  } catch (e) {
    const now = page.data.session;
    if (page.destroyed || now?.id !== s.id) return;
    if (mine === page.skillChange) {
      page.setData({ session: { ...now, data: { ...now.data, skills: batch.confirmed } }, ...skillState(page.data.skills, batch.confirmed) });
      error(e);
    }
  } finally {
    if (mine === page.skillChange) {
      page.savingPins = undefined;
      page.pendingSkills = undefined;
    }
  }
}

// An older server may still return several pins. Before sending, make
// its saved list match the one skill displayed by this client.
export function syncLegacySkills(page: Page) {
  const s = page.data.session;
  if (!page.pendingSkills && s?.data.skills && s.data.skills.length > 1) {
    page.pendingSkills = apply(page, pinnedOf(s, page.data.skills));
  }
  return page.pendingSkills;
}

export const skillHandlers = {
  openSkills(this: Page) {
    const d = this.data;
    if (!d.skills.length || d.busy || d.uploading || d.starting || d.choosing || d.voiceBusy) return false;
    this.remakeWasPinned = pinnedOf(d.session, d.skills).includes("remake");
    this.setData({ skillsOpen: true, typing: false });
    return true;
  },
  async closeSkills(this: Page) {
    if (!this.data.skillsOpen) return;
    this.setData({ skillsOpen: false });
    if (this.remakeWasPinned || !pinnedOf(this.data.session, this.data.skills).includes("remake")) return;
    const id = this.data.session?.id;
    await this.pendingSkills;
    if (!this.destroyed && this.data.session?.id === id) this.inspectRemake?.();
  },
  toggleNewSkills(this: Page) {
    this.setData({ newSkillsOpen: !this.data.newSkillsOpen });
  },
  selectSkill(this: Page, e: WechatMiniprogram.TouchEvent) {
    if (e.currentTarget.dataset.pin !== this.data.skillsOpen) return;
    if (["subtitles", "remove-subtitles"].includes(e.currentTarget.dataset.id)) return this.openSubtitles(e);
    if (String(e.currentTarget.dataset.id).startsWith("sound-")) return this.openSound(e);
    if (!this.data.skillsOpen || !this.data.session) {
      if (this.data.skillsOpen) void this.closeSkills();
      return this.newProject(e);
    }
    const { session, prompt, pinnedSkills, editing } = this.data;
    const current = pinnedSkills[0];
    const saved = this.toggleSkill(e);
    if (!saved) return;
    void this.closeSkills();
    // An untouched opener from the previous skill would hide the new hint.
    if (prompt && !editing && current?.starter === prompt) {
      return saved.then(() => {
        const d = this.data;
        if (!this.destroyed && d.session?.id === session?.id && !d.editing && d.prompt === prompt && d.pinnedSkills[0]?.id !== current.id) {
          this.setData({ prompt: "" });
        }
      });
    }
    return saved;
  },
  // Switch directly. Tapping the current skill clears it.
  toggleSkill(this: Page, e: WechatMiniprogram.TouchEvent) {
    const s = this.data.session;
    if (!s || this.data.busy || this.data.uploading) return;
    const id = String(e.currentTarget.dataset.id);
    if (isVideoTool(id) || !this.data.skills.some((skill) => skill.id === id)) return;
    const next = pinnedOf(s, this.data.skills)[0] === id ? [] : [id];
    this.pendingSkills = apply(this, next);
    return this.pendingSkills;
  },
};
