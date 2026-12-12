import { error, hasSession } from "../../utils/api";
import { sessionUserId } from "../../services/session";
import { ask } from "../../services/dialog";
import { skills, sessions, createSession, sessionDetail, updateSession, metadataVersion } from "../../services/agent";
import type { Skill, SessionRow, SessionDetail } from "../../services/agent";
import type { ChatMessage } from "../../services/types";
import { editorAsset } from "../../utils/editor-assets";
import type { Labelled } from "./materials";
import { draftFor, materialData, dropDraft } from "./materials";
import { remember, remembered } from "./remember";
import { date } from "../../utils/ui";
import { skillState, pinnedOf, quickStarts } from "./skills";

// A draft's unsent attachments leave its project when the user moves on
// (awaited: once the page shows another project, its list is not this one's).
const drop = (page: unknown) => dropDraft(page as Parameters<typeof dropDraft>[0]);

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

type Page = {
  data: {
    session: SessionDetail | null; skills: Skill[]; projects: ProjectView[]; projectsOpen: boolean;
    prompt: string; materials: Labelled[]; attached: Labelled[];
    messages: ChatMessage[]; voiceBusy?: boolean; starting: boolean; choosing: boolean; uploading: boolean; busy: boolean;
  };
  destroyed: boolean;
  setData(data: Record<string, unknown>): void;
  load(force?: boolean): Promise<void>;
  poll(): void;
  showSession(id: string, switching?: boolean): Promise<void>;
  loadSession(): Promise<void>;
  projectRead?: number;
  account?: string;
  pendingSkills?: Promise<void>;
  openRemake(): Promise<void>;
  titling?: boolean;
};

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
      this.setData({ projects: [], messages: [], prompt: "", projectsOpen: false, skillsOpen: false });
      await this.showSession("");
      await this.load(true);
    }
    this.account = account;
    // Returning from the album fires onShow. A list from before the first
    // upload must not replace the project that upload just created.
    const previous = this.data.session;
    const read = this.projectRead;
    const stale = () => this.destroyed || this.data.session !== previous || this.projectRead !== read || this.account !== account;
    if (!account) {
      const all = await skills(); // signed out: the picker still shows what can be made
      if (!stale()) this.setData({ session: null, projects: [], starts: quickStarts(all, []), skills: all, ...skillHints(all), projectsReady: true, projectsError: "" });
      return;
    }
    const [list, all] = await Promise.all([sessions(), skills()]);
    if (stale()) return;
    this.setData({ projectsReady: true, projectsError: "" });
    const saved = remembered();
    // "new": the user went back to the skill picker and stays there.
    const mine = saved.user === sessionUserId();
    const id = mine && saved.id === "new" ? "" : mine && list.some((s) => s.id === saved.id) ? saved.id! : list[0]?.id;
    this.setData({ projects: list.map((row) => projectView(row, all)), skills: all, ...(this.data.session ? {} : skillHints(all)) });
    await this.showSession(id || "");
  },
  async showSession(this: Page, id: string, switching = false) {
    const mine = this.projectRead = (this.projectRead || 0) + 1;
    if (!id) return this.setData({
      session: null, materials: [], thumbs: {}, files: {}, attached: [], editing: "", mentionOpen: false,
      starts: quickStarts(this.data.skills, this.data.projects), ...skillHints(this.data.skills), ...(this.data.session ? { prompt: "" } : {}),
    });
    const previous = this.data.session;
    const detail = await sessionDetail(id);
    if (this.destroyed || mine !== this.projectRead || this.data.session !== previous || this.pendingSkills) return;
    if (switching && previous?.id !== id) await drop(this);
    if (this.destroyed || mine !== this.projectRead) return;
    remember(id);
    // Re-signed links for the same files would reload every picture on each visit.
    const shown = new Map(this.data.materials.map((m) => [m.id, m]));
    const data = materialData(detail.assets.map((a) => shown.get(a.id) || editorAsset(a)));
    // A draft (its attachments, an edit) stays only within its own project.
    const same = this.data.session?.id === detail.id;
    const draft = same ? draftFor(this.data.materials, data.materials, this.data.attached, this.data.prompt)
      : { attached: [], editing: "", mentionOpen: false, ...(previous || switching ? { prompt: "" } : {}) };
    this.setData({ session: detail, ...skillHints(this.data.skills, detail), ...data, ...draft });
  },
  // 新建: back to the skill picker; the current project stays in the list.
  async startOver(this: Page) {
    if (this.data.voiceBusy || this.data.starting || this.data.choosing) return;
    await drop(this);
    const current = this.data.session;
    if (current) {
      const others = this.data.projects.filter((p) => p.id !== current.id);
      this.setData({ projects: [projectView(current, this.data.skills), ...others] });
    }
    remember("new");
    await this.showSession("");
    this.setData({ messages: [], prompt: "", projectsOpen: false, mentionOpen: false });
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
    void sessions()
      .then((list) => !this.destroyed && this.setData({ projects: list.map((row) => projectView(row, this.data.skills)) }))
      .catch(() => undefined);
  },
  closeProjects(this: Page) {
    this.setData({ projectsOpen: false });
  },
  async switchProject(this: Page, e: WechatMiniprogram.TouchEvent) {
    if (this.data.voiceBusy || this.data.starting || this.data.choosing) return;
    this.setData({ projectsOpen: false });
    await this.pendingSkills;
    if (this.destroyed) return;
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
    this.setData({ projectsOpen: false, starting: true });
    try {
      const row = await createSession(skill.id);
      if (this.destroyed) return;
      await drop(this);
      if (this.destroyed) return;
      remember(row.id);
      // A new project starts with an empty draft (no attachments or edit from the last one).
      const prompt = fresh && this.data.prompt.trim() ? this.data.prompt : skill.starter || "";
      const session = { ...row, assets: [] };
      this.setData({ session, materials: [], thumbs: {}, files: {}, attached: [], editing: "", ...skillHints(this.data.skills, session), prompt, mentionOpen: false });
      this.setData({ projects: [projectView(row, this.data.skills), ...this.data.projects] });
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
      const row = await updateSession(s.id, s.version, { title: plan.title }, s.data.title);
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
  async removeProject(this: Page, e: WechatMiniprogram.TouchEvent) {
    const row = this.data.projects.find((p) => p.id === e.currentTarget.dataset.id);
    if (!row) return;
    const ok = await ask({ title: "删除这个项目？", content: "对话和素材从项目列表移除；已生成的作品、积分记录不受影响。", confirmText: "删除", tone: "danger", icon: "delete" });
    if (!ok || this.destroyed) return;
    try {
      await updateSession(row.id, row.version, { deleted: true });
      const projects = this.data.projects.filter((p) => p.id !== row.id);
      this.setData({ projects, starts: quickStarts(this.data.skills, projects) });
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
