import { error } from "../../utils/api";
import { updateSession, MAX_SKILLS } from "../../services/agent";
import type { Skill, SessionDetail } from "../../services/agent";

// Skills (as Claude's Skills, 扣子's plugins): all of one kind, browsed by
// category; a project pins up to MAX_SKILLS and each turn uses those that
// fit it (the server tells the Agent how). Pinned ones show in the composer
// (× to unpin), with how to use each in the sheet and an empty project.

type Page = {
  data: { session: SessionDetail | null; skills: Skill[]; skillsOpen: boolean; justPinned?: Skill | null };
  destroyed: boolean;
  skillChange?: number; // the newest change asked (taps in quick succession)
  setData(data: Record<string, unknown>): void;
};

// What a project uses: its pinned skills, or (from before pinning) the one
// it began with, 自由创作 being none.
export function pinnedOf(s?: SessionDetail | null): string[] {
  if (!s) return [];
  if (s.data.skills) return s.data.skills;
  return s.data.skill && s.data.skill !== "general" ? [s.data.skill] : [];
}

// What a category's skills give (the server keeps one kind a category),
// said beside its name so 视频、图片 and words are told apart.
const OUTPUT: Record<string, [string, string]> = {
  视频: ["生成视频", "video"], 图片: ["生成图片", "image"], 视频或图片: ["视频或图片", "both"], 文字: ["回复文字", "text"], 辅助: ["配合其他技能", "assist"],
};

const some = (lists: (string[] | undefined)[], most: number) => Array.from(new Set(lists.flatMap((l) => l || []))).slice(0, most);

// What the page shows for a project's skills (and an empty page's picker).
export function skillState(all: Skill[], pinned: string[] = []) {
  const chosen = pinned.map((id) => all.find((s) => s.id === id)).filter((s): s is Skill => !!s);
  const on: Record<string, boolean> = {};
  chosen.forEach((s) => (on[s.id] = true));
  // Categories in the server's order (by the problem the skills solve).
  const names = Array.from(new Set(all.map((s) => s.category || "通用")));
  const general = all.find((s) => s.id === "general");
  return {
    skillGroups: names.map((name) => {
      const items = all.filter((s) => (s.category || "通用") === name);
      const [out, outClass] = OUTPUT[items[0]?.output || ""] || ["", ""];
      return { name, items, out, outClass };
    }).filter((g) => g.items.length),
    pinnedSkills: chosen,
    pinnedOn: on,
    linkSkill: chosen.some((s) => !!s.link),
    examples: some(chosen.length ? chosen.map((s) => s.examples) : [general?.examples], 4),
    followUps: some(chosen.map((s) => s.followUps), 4),
    skillPlaceholder: chosen.find((s) => s.placeholder)?.placeholder || "",
  };
}

// The change shown at once and saved. Each tap sends the whole list as
// shown then (the last one saved wins); a save brings back only the
// version. One failing puts back the list as it was before it, unless a
// later tap has changed it since.
async function apply(page: Page, skills: string[]) {
  const s = page.data.session;
  if (!s) return;
  const before = pinnedOf(s);
  const mine = (page.skillChange = (page.skillChange || 0) + 1);
  page.setData({ session: { ...s, data: { ...s.data, skills } }, ...skillState(page.data.skills, skills) });
  try {
    const row = await updateSession(s.id, s.version, { skills });
    const now = page.data.session;
    if (!page.destroyed && now?.id === s.id && row.version > now.version) page.setData({ session: { ...now, version: row.version } });
  } catch (e) {
    const now = page.data.session;
    if (page.destroyed || now?.id !== s.id) return;
    if (mine === page.skillChange) page.setData({ session: { ...now, data: { ...now.data, skills: before } }, ...skillState(page.data.skills, before) });
    error(e);
  }
}

export const skillHandlers = {
  openSkills(this: Page) {
    if (this.data.session) this.setData({ skillsOpen: true, justPinned: null });
  },
  closeSkills(this: Page) {
    this.setData({ skillsOpen: false });
  },
  // Pin or unpin; at most MAX_SKILLS together.
  toggleSkill(this: Page, e: WechatMiniprogram.TouchEvent) {
    const s = this.data.session;
    if (!s) return;
    const id = String(e.currentTarget.dataset.id), now = pinnedOf(s);
    if (!now.includes(id) && now.length >= MAX_SKILLS) return void wx.showToast({ title: `最多固定 ${MAX_SKILLS} 个技能，先去掉一个`, icon: "none" });
    // The one just pinned says how it is used (under the cards).
    const pinned = !now.includes(id);
    this.setData({ justPinned: pinned ? this.data.skills.find((k) => k.id === id) || null : this.data.justPinned?.id === id ? null : this.data.justPinned });
    void apply(this, pinned ? [...now, id] : now.filter((x) => x !== id));
  },
};
