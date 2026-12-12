import { error } from "../../utils/api";
import { updateSession, MAX_SKILLS } from "../../services/agent";
import type { Skill, SessionDetail, SessionRow } from "../../services/agent";
import { skillActions } from "./skill-actions";
import { collect } from "../../utils/compat";

// Each cell of skill-frames.jpg belongs to a skill ID, independent of the
// server's ordering. Inset the crop slightly to keep neighbouring frames out.
const frameRows = [
  ["general", "product", "store", "unboxing", "dramasale"],
  ["talk", "vlog", "drama", "comic", "adfilm"],
  ["showcase", "knowledge", "remake", "remix", "image"],
  ["poster", "portrait", "teardown", "douyin", "optimize"],
  ["review", "copy", "thrifty", "hook", "variants"],
];
export const skillFrames: Record<string, string> = {};
frameRows.forEach((row, y) => row.forEach((id, x) => {
  skillFrames[id] = `left:-${x * 104 + 2}%;top:-${y * 104 + 2}%`;
}));

// A project pins up to MAX_SKILLS across categories. Only related skills
// are used per turn, including those outside the current filter.

type Page = {
  data: {
    session: SessionDetail | null;
    busy: boolean;
    uploading: boolean;
    skills: Skill[];
    skillsOpen: boolean;
    newSkillsOpen: boolean;
    skillFilter: string;
    skillFilters: string[];
    skillGroup: number;
    skillGroups: ReturnType<typeof skillState>["skillGroups"];
  };
  destroyed: boolean;
  skillChange?: number; // the newest change asked (taps in quick succession)
  remakeWasPinned?: boolean;
  pendingSkills?: Promise<void>;
  savingPins?: { project: string; confirmed: string[] };
  inspectRemake?(): void;
  setData(data: Record<string, unknown>): void;
  toggleSkill(e: WechatMiniprogram.TouchEvent): void;
  newProject(e: WechatMiniprogram.TouchEvent): Promise<void>;
};

// What a project uses: its pinned skills, or (from before pinning) the one
// it began with, 自由创作 being none.
export function pinnedOf(s?: SessionRow | null): string[] {
  if (!s) return [];
  if (s.data.skills) return s.data.skills;
  return s.data.skill && s.data.skill !== "general" ? [s.data.skill] : [];
}

// Reuse the last projects' choices without saving a separate usage history.
const labels: Record<string, string> = {
  remake: "做同款", teardown: "拆解视频", product: "带货视频", portrait: "拍写真",
  optimize: "改提示词", review: "查提示词", poster: "做主图", store: "拍探店",
};
export function quickStarts(all: Skill[], projects: SessionRow[]) {
  const options = all.filter((s) => s.output !== "辅助" && s.id !== "general");
  const recent = Array.from(new Set(collect(projects, pinnedOf))).filter((id) => options.some((s) => s.id === id));
  const ids = new Set([...recent.slice(0, 2), "remake", "teardown", "product", "portrait", ...options.map((s) => s.id)]);
  return collect(Array.from(ids), (id) => {
    const s = options.find((skill) => skill.id === id);
    return s ? [{ id, name: s.name, label: labels[id] || s.name, icon: s.icon }] : [];
  }).slice(0, 4);
}

// What a category's skills give (the server keeps one kind a category),
// said beside its name so 视频、图片 and words are told apart.
const OUTPUT: Record<string, string> = {
  视频: "生成视频", 图片: "生成图片", 视频或图片: "视频或图片", 文字: "回复文字", 辅助: "配合其他技能",
};

const some = (lists: (string[] | undefined)[], most: number) => Array.from(new Set(collect(lists, (l) => l || []))).slice(0, most);

// What the page shows for a project's skills (and an empty page's picker).
export function skillState(all: Skill[], pinned: string[] = []) {
  const chosen = pinned.map((id) => all.find((s) => s.id === id)).filter((s): s is Skill => !!s);
  const on: Record<string, boolean> = {};
  chosen.forEach((s) => (on[s.id] = true));
  // Categories in the server's order (by the problem the skills solve).
  const names = Array.from(new Set(all.map((s) => s.category || "通用")));
  const general = all.find((s) => s.id === "general");
  const filters = ["视频", "图片", "文字", "辅助"].filter((type) => all.some((s) => s.output?.includes(type)));
  return {
    actions: skillActions(all, chosen.map((s) => s.id)),
    skillFilters: filters.length > 1 ? ["全部", ...filters] : [],
    skillGroups: names.map((name) => {
      const items = all.filter((s) => (s.category || "通用") === name);
      const type = items[0].output || "";
      const out = OUTPUT[type] || "";
      const selected = items.filter((s) => on[s.id]).map((s) => s.name).join("、");
      const preview = items.slice(0, 2).map((s) => s.name).join("、") + (items.length > 2 ? "等" : "");
      return { name, items, out, type, selected, preview };
    }),
    pinnedSkills: chosen,
    pinnedOn: on,
    linkSkill: chosen.some((s) => !!s.link),
    examples: some(chosen.length ? chosen.map((s) => s.examples) : [general?.examples], 4),
    followUps: some(chosen.map((s) => s.followUps), 4),
    skillPlaceholder: chosen.find((s) => s.placeholder)?.placeholder || "",
  };
}

// Show taps immediately, serialize whole-list writes so a conflict retry
// cannot overwrite a later tap. Roll back to the last acknowledged list.
async function apply(page: Page, skills: string[]) {
  const s = page.data.session;
  if (!s) return;
  const previous = page.pendingSkills;
  const batch = page.savingPins?.project === s.id ? page.savingPins : { project: s.id, confirmed: pinnedOf(s) };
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

export const skillHandlers = {
  openSkills(this: Page) {
    if (!this.data.session) return;
    this.remakeWasPinned = pinnedOf(this.data.session).includes("remake");
    const selected = this.data.skillGroups.findIndex((group) => group.selected);
    this.setData({ skillsOpen: true, skillFilter: "", skillGroup: Math.max(selected, 0) });
  },
  filterSkills(this: Page, e: WechatMiniprogram.TouchEvent) {
    const filter = e.currentTarget.dataset.filter;
    const { skillFilter, skillFilters, skillGroups } = this.data;
    if (!skillFilters.includes(filter)) return;
    const next = filter === "全部" ? "" : filter;
    if (next === skillFilter) return;
    const index = skillGroups.findIndex((group) => !next || group.type === next);
    this.setData({ skillFilter: next, skillGroup: index });
  },
  async closeSkills(this: Page) {
    if (!this.data.skillsOpen) return;
    this.setData({ skillsOpen: false });
    if (this.remakeWasPinned || !pinnedOf(this.data.session).includes("remake")) return;
    const id = this.data.session?.id;
    await this.pendingSkills;
    if (!this.destroyed && this.data.session?.id === id) this.inspectRemake?.();
  },
  toggleNewSkills(this: Page) {
    this.setData({ newSkillsOpen: !this.data.newSkillsOpen });
  },
  toggleSkillGroup(this: Page, e: WechatMiniprogram.TouchEvent) {
    const index = Number(e.currentTarget.dataset.index);
    if (!this.data.skillGroups[index]) return;
    this.setData({ skillGroup: this.data.skillGroup === index ? -1 : index });
  },
  selectSkill(this: Page, e: WechatMiniprogram.TouchEvent) {
    if (e.currentTarget.dataset.pin !== this.data.skillsOpen) return;
    if (this.data.skillsOpen) return this.toggleSkill(e);
    return this.newProject(e);
  },
  // Pin or unpin; at most MAX_SKILLS together.
  toggleSkill(this: Page, e: WechatMiniprogram.TouchEvent) {
    const s = this.data.session;
    if (!s || this.data.busy || this.data.uploading) return;
    const id = String(e.currentTarget.dataset.id);
    const available = new Set(this.data.skills.map((skill) => skill.id));
    if (!available.has(id)) return;
    // A removed skill (e.g. 账号拆解 with imports off) cannot occupy an
    // invisible slot. Drop it on the next explicit change, never on load.
    const now = pinnedOf(s).filter((key) => available.has(key));
    if (!now.includes(id) && now.length >= MAX_SKILLS) return void wx.showToast({ title: `最多固定 ${MAX_SKILLS} 个技能，先去掉一个`, icon: "none" });
    this.pendingSkills = apply(this, now.includes(id) ? now.filter((x) => x !== id) : [...now, id]);
    return this.pendingSkills;
  },
};
