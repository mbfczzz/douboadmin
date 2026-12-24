import { error, hasSession } from "../../utils/api";
import { sessionUserId } from "../../services/session";
import { ask } from "../../services/dialog";
import { skills, sessions, createSession, sessionDetail, updateSession, metadataVersion } from "../../services/agent";
import type { Skill, SessionRow, SessionDetail } from "../../services/agent";
import type { ChatMessage } from "../../services/types";
import { editorAsset } from "../../utils/editor-assets";
import { freshUrl, noteIssued } from "../../utils/view-cache";
import { draftFor, materialData } from "./materials";
import { remember, remembered } from "./remember";
import { patch } from "./patch";
import { date } from "../../utils/ui";
import { skillState, pinnedOf, quickStarts } from "./skills";

import { saveDraft, resumeDraft, forgetDraft } from "./drafts";

// The Agent's 创作项目: which one is open (remembered per account), the
// project sheet, starting one from a skill, and deleting one.
// (remember.ts keeps which one.)

export type ProjectView = SessionRow & { skillName: string; when: string };
export function projectView(row: SessionRow, skills: Skill[]): ProjectView {
  const [id] = pinnedOf(row, skills);
  return {
    id: row.id, version: row.version, data: row.data,
    skillName: skills.find((s) => s.id === id)?.name || "自由创作",
    when: row.data.activeAt ? date(row.data.activeAt) : "",
  };
}

// What an open project suggests (skills.ts): its skills above the composer,
// first messages when empty, a skill's own quick revisions for its plans.
const skillHints = (skills: Skill[], s?: SessionDetail | null) => skillState(skills, pinnedOf(s, skills));

type Page = Parameters<typeof saveDraft>[0] & {
  data: {
    session: SessionDetail | null; skills: Skill[]; projects: ProjectView[]; projectsOpen: boolean;
    messages: ChatMessage[]; voiceBusy?: boolean; starting: boolean; choosing: boolean; uploading: boolean; busy: boolean;
  };
  destroyed: boolean;
  load(force?: boolean): Promise<void>;
  poll(): void;
  showSession(id: string, switching?: boolean, clearing?: boolean): Promise<void>;
  loadSession(): Promise<void>;
  projectRead?: number;
  sheetRead?: number;
  chatCeiling?: number;
  pendingSkills?: Promise<void>;
  openRemake(): Promise<void>;
  titling?: boolean;
};

const switchingBlocked = (d: Page["data"]) => d.busy || d.voiceBusy || d.starting || d.choosing;
const emptyDraft = () => ({ ...materialData([]), attached: [], editing: "", undoQuick: false, mentionOpen: false });
const usingHome = (d: Page["data"]) => !d.session && (d.prompt || d.starting || d.busy || d.voiceBusy);

export const sessionHandlers = {
  // An attachment write can also return another device's skill change.
  syncedSkill(this: Page, s: SessionDetail) {
    const old = this.data.session;
    if (!old) return {};
    if (this.pendingSkills || old.version > s.version) {
      s.data.skills = old.data.skills;
      return {};
    }
    return pinnedOf(old).join() === pinnedOf(s).join() ? {} : skillHints(this.data.skills, s);
  },
  // The open project (or none: the skill picker), with its materials signed.
  async loadSession(this: Page) {
    const account = hasSession() ? sessionUserId() : "";
    if ((this.account && account !== this.account) || (!account && this.data.session)) {
      // Clear the previous user's private draft even if the next read fails.
      this.original = undefined;
      this.homeDraftKey = undefined;
      this.setData({
        projectsReady: false, projects: [], messages: [], prompt: "", projectsOpen: false, skillsOpen: false,
        projectsError: "", priceHint: "", modelPrices: {}, modelsOpen: false,
      });
      await this.showSession("", false, true);
      await this.load(true);
    }
    this.account = account;
    // Returning from the album fires onShow. A list from before the first
    // upload must not replace the project that upload just created.
    const previous = this.data.session;
    const read = this.projectRead = (this.projectRead || 0) + 1;
    const stale = () => this.destroyed || this.data.session !== previous || this.projectRead !== read || this.account !== account;
    const projects = account ? sessions() : Promise.resolve<SessionRow[]>([]);
    const result = await Promise.all([projects, skills()]).catch(err => {
      if (!stale()) throw err;
    });
    if (!result || stale()) return;
    const [list, all] = result;
    patch(this, {
      projectsReady: true, projectsError: "", projects: list.map(row => projectView(row, all)), skills: all,
      ...(!previous ? { starts: quickStarts(all), ...skillHints(all) } : {}),
    });
    // Returning from login can race a card tap or the first message.
    if (!account || usingHome(this.data)) return;
    const saved = remembered();
    // "new": the user went back to the skill picker and stays there.
    const mine = saved.user === sessionUserId();
    const id = mine && saved.id === "new" ? "" : mine && list.some((s) => s.id === saved.id) ? saved.id! : list[0]?.id;
    await this.showSession(id || "");
  },
  async showSession(this: Page, id: string, switching = false, clearing = false) {
    const mine = this.projectRead = (this.projectRead || 0) + 1;
    if (!id) {
      this.chatCeiling = 0;
      patch(this, {
        session: null, projectsError: "", ...emptyDraft(),
        starts: quickStarts(this.data.skills), ...skillHints(this.data.skills),
        ...(!clearing && (this.data.session || !this.data.prompt) ? resumeDraft(this, "new", []) : {}),
      });
      if (!clearing) void this.refreshChatPrice?.(150);
      return;
    }
    const previous = this.data.session;
    const stale = () => this.destroyed || mine !== this.projectRead || this.data.session !== previous ||
      this.pendingSkills || (!switching && usingHome(this.data));
    const detail = await sessionDetail(id).catch(err => {
      if (!stale()) throw err;
    });
    if (!detail || stale()) return;
    if (previous?.id !== id && switching) saveDraft(this);
    remember(id);
    // Re-signed links for the same files would reload every picture on each visit.
    const shown = new Map(this.data.materials.map((m) => [m.id, m]));
    const data = materialData(detail.assets.map(a => {
      const old = shown.get(a.id);
      if (old && freshUrl(old.data.url)) return old;
      const asset = editorAsset(a);
      noteIssued(asset.data.url);
      return asset;
    }));
    // A draft (its attachments, an edit) stays only within its own project.
    const same = previous?.id === detail.id;
    if (!same) this.chatCeiling = 0;
    const draft = same ? draftFor(this.data.attached, data.materials, this.data.attached, this.data.prompt)
      : resumeDraft(this, detail.id, data.materials);
    const delta = patch(this, { session: detail, ...skillHints(this.data.skills, detail), ...data, ...draft });
    if (!same || delta.attached || "prompt" in delta) void this.refreshChatPrice?.(150);
  },
  // 新建: back to the skill picker; the current project stays in the list.
  async startOver(this: Page) {
    if (switchingBlocked(this.data)) return;
    saveDraft(this);
    this.original = undefined;
    const current = this.data.session;
    if (current) {
      const others = this.data.projects.filter((p) => p.id !== current.id);
      this.setData({ projects: [projectView(current, this.data.skills), ...others] });
    }
    remember("new");
    await this.showSession("");
    this.setData({ messages: [], projectsOpen: false });
    await this.load(true);
  },
  // A first load that failed: the picker offers to try again.
  retryProjects(this: Page) {
    this.setData({ projectsError: "" });
    void this.loadSession()
      .then(() => this.load(true))
      .then(() => this.poll())
      .catch((e: Error) => !this.destroyed && this.setData({ projectsError: e.message || "加载失败" }));
  },
  openProjects(this: Page) {
    if (this.data.starting || this.data.choosing) return;
    this.setData({ projectsOpen: true, newSkillsOpen: !this.data.projects.length });
    const read = this.sheetRead = (this.sheetRead || 0) + 1;
    void sessions().then(list => {
      if (this.destroyed || !this.data.projectsOpen || this.sheetRead !== read) return;
      this.setData({ projects: list.map(row => projectView(row, this.data.skills)) });
    }).catch(() => undefined);
  },
  closeProjects(this: Page) {
    this.setData({ projectsOpen: false });
  },
  async switchProject(this: Page, e: WechatMiniprogram.TouchEvent) {
    if (switchingBlocked(this.data)) return;
    this.setData({ projectsOpen: false });
    if (this.pendingSkills) await this.pendingSkills;
    if (this.destroyed || switchingBlocked(this.data)) return;
    try {
      await this.showSession(e.currentTarget.dataset.id, true);
      await this.load(true);
      this.poll(); // its replies and generations may still be running
    } catch (err) {
      error(err);
    }
  },
  // A skill starts a new project and fills the composer with its opener.
  async newProject(this: Page, e: WechatMiniprogram.TouchEvent) {
    if (this.data.voiceBusy || this.data.starting || this.data.uploading || this.data.busy) return;
    const skill = this.data.skills.find((s) => s.id === e.currentTarget.dataset.id);
    if (!skill) return;
    if (skill.id === "remake") return this.openRemake();
    const fresh = !this.data.session;
    // A card tap supersedes any project detail still loading behind it.
    this.projectRead = (this.projectRead || 0) + 1;
    this.setData({ projectsOpen: false, starting: true });
    try {
      const row = await createSession(skill.id);
      if (this.destroyed) return;
      if (!fresh) saveDraft(this);
      this.original = undefined;
      remember(row.id, fresh ? this : undefined);
      this.chatCeiling = 0;
      // A new project starts with an empty draft (no attachments or edit from the last one).
      const prompt = fresh && this.data.prompt.trim() ? this.data.prompt : skill.starter || "";
      const session = { ...row, assets: [] };
      this.setData({ session, ...emptyDraft(), ...skillHints(this.data.skills, session), prompt });
      void this.refreshChatPrice?.(150);
      const others = this.data.projects.filter(p => p.id !== row.id);
      this.setData({ projects: [projectView(row, this.data.skills), ...others] });
      await this.load(true);
      this.poll();
    } catch (err) {
      error(err);
    } finally {
      if (!this.destroyed) this.setData({ starting: false });
    }
  },
  // A project still named after its skill takes its first plan's title,
  // so the project sheet does not fill with identical names.
  async autoTitle(this: Page) {
    const s = this.data.session;
    const plan = this.data.messages.find((m) => m.plan)?.plan;
    // Still named after a skill (the one it began with, before a switch).
    if (!s || !plan || !this.data.skills.some((k) => k.name === s.data.title) || this.titling) return;
    this.titling = true;
    try {
      const row = await updateSession(s.id, s.version, { title: plan.film || plan.title }, s.data.title);
      if (this.destroyed || this.data.session?.id !== s.id || row.version <= this.data.session.version) return;
      const data = { ...this.data.session.data, title: row.data.title };
      this.setData({ session: { ...this.data.session, version: metadataVersion(this.data.session, row), data } });
      this.setData({ projects: this.data.projects.map((p) => (p.id === row.id ? projectView(row, this.data.skills) : p)) });
    } catch {
      // a rename race (version) is harmless: the next visit tries again
    } finally {
      this.titling = false;
    }
  },
  async renameProject(this: Page, e: WechatMiniprogram.TouchEvent) {
    const row = this.data.projects.find((p) => p.id === e.currentTarget.dataset.id);
    if (!row || this.titling) return;
    const account = sessionUserId();
    this.titling = true;
    try {
      const result = await wx.showModal({ title: "重命名项目", editable: true, content: row.data.title, placeholderText: "输入项目名称", confirmText: "保存" });
      if (!result.confirm || this.destroyed || account !== sessionUserId()) return;
      const title = (result.content || "").trim();
      if (!title || Array.from(title).length > 30) return error(new Error("项目名称需为 1–30 个字"));
      if (title === row.data.title) return;
      const saved = await updateSession(row.id, row.version, { title }, row.data.title);
      if (this.destroyed || account !== sessionUserId()) return;
      const current = this.data.session;
      if (current?.id === row.id && current.version <= saved.version) {
        this.setData({ session: { ...current, version: metadataVersion(current, saved), data: { ...current.data, title: saved.data.title } } });
      }
      this.setData({ projects: this.data.projects.map((p) => p.id === row.id ? projectView(saved, this.data.skills) : p) });
      if (saved.data.title !== title) error(new Error("项目名称已变化，请核对后重试"));
    } catch (e) {
      if (!this.destroyed) error(e);
    } finally {
      this.titling = false;
    }
  },
  async removeProject(this: Page, e: WechatMiniprogram.TouchEvent) {
    const row = this.data.projects.find((p) => p.id === e.currentTarget.dataset.id);
    if (!row) return;
    const ok = await ask({ title: "删除这个项目？", content: "对话和素材从项目列表移除；已生成的作品、积分记录不受影响。", confirmText: "删除", tone: "danger", icon: "delete" });
    if (!ok || this.destroyed) return;
    try {
      await updateSession(row.id, row.version, { deleted: true });
      forgetDraft(row.id);
      const projects = this.data.projects.filter((p) => p.id !== row.id);
      this.setData({ projects });
      if (this.data.session?.id === row.id) {
        await this.showSession(projects[0]?.id || "");
        await this.load(true);
        this.poll();
      }
    } catch (err) {
      error(err);
    }
  },
};
