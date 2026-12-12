import { error, hasSession } from "../../utils/api";
import { sessionUserId } from "../../services/session";
import { ask } from "../../services/dialog";
import { skills, sessions, createSession, sessionDetail, updateSession } from "../../services/agent";
import type { Skill, SessionRow, SessionDetail } from "../../services/agent";
import type { ChatMessage } from "../../services/types";
import { editorAsset } from "../../utils/editor-assets";
import { materialData, dropDraft } from "./materials";
import { remember, remembered } from "./remember";
import { date } from "../../utils/ui";
import { skillState, pinnedOf } from "./skills";

// A draft's unsent attachments leave its project when the user moves on
// (awaited: once the page shows another project, its list is not this one's).
const drop = (page: unknown) => dropDraft(page as Parameters<typeof dropDraft>[0]);

// The Agent's 创作项目: which one is open (remembered per account), the
// project sheet, starting one from a skill, and deleting one.
// (remember.ts keeps which one.)

// A row in the project sheet: its skills (named) and when it was last used.
export type ProjectView = SessionRow & { skillName: string; when: string };
export const projectView = (row: SessionRow, skills: Skill[]): ProjectView => ({
  ...row,
  skillName: pinnedOf({ ...row, assets: [] }).map((id) => skills.find((s) => s.id === id)?.name).filter(Boolean).join("、") || "自由创作",
  when: row.data.activeAt ? date(row.data.activeAt) : "",
});

// What an open project suggests (skills.ts): its skills above the composer,
// first messages when empty, a skill's own quick revisions for its plans.
const skillHints = (skills: Skill[], s?: SessionDetail | null) => skillState(skills, pinnedOf(s));

type Page = {
  data: { session: SessionDetail | null; skills: Skill[]; projects: ProjectView[]; projectsOpen: boolean; prompt: string; materials: ReturnType<typeof editorAsset>[]; attached: { id: string; fresh?: boolean; mentioned?: boolean }[]; messages: ChatMessage[]; voiceBusy?: boolean };
  destroyed: boolean;
  setData(data: Record<string, unknown>): void;
  load(force?: boolean): Promise<void>;
  poll(): void;
  showSession(id: string): Promise<void>;
  loadSession(): Promise<void>;
  titling?: boolean;
};

export const sessionHandlers = {
  // The open project (or none: the skill picker), with its materials signed.
  async loadSession(this: Page) {
    if (!hasSession()) {
      const all = await skills(); // signed out: the picker still shows what can be made
      if (!this.destroyed) this.setData({ session: null, skills: all, ...skillHints(all), projectsReady: true, projectsError: "" });
      return;
    }
    const [list, all] = await Promise.all([sessions(), skills()]);
    if (this.destroyed) return;
    this.setData({ projectsReady: true, projectsError: "" });
    const saved = remembered();
    // "new": the user went back to the skill picker and stays there.
    const mine = saved.user === sessionUserId();
    const id = mine && saved.id === "new" ? "" : mine && list.some((s) => s.id === saved.id) ? saved.id! : list[0]?.id;
    this.setData({ projects: list.map((row) => projectView(row, all)), skills: all, ...(this.data.session ? {} : skillHints(all)) });
    await this.showSession(id || "");
  },
  async showSession(this: Page, id: string) {
    if (!id) return this.setData({ session: null, materials: [], thumbs: {}, files: {}, attached: [], editing: "", mentionOpen: false, ...skillHints(this.data.skills) });
    const detail = await sessionDetail(id);
    if (this.destroyed) return;
    remember(id);
    // Re-signed links for the same files would reload every picture on each visit.
    const shown = new Map(this.data.materials.map((m) => [m.id, m]));
    const data = materialData(detail.assets.map((a) => shown.get(a.id) || editorAsset(a)));
    // A draft (its attachments, an edit) stays only within its own project.
    const same = this.data.session?.id === detail.id;
    const attached = same ? this.data.attached.flatMap((a) => data.materials.filter((m) => m.id === a.id).map((m) => ({ ...m, fresh: a.fresh, mentioned: a.mentioned }))) : [];
    this.setData({ session: detail, ...skillHints(this.data.skills, detail), ...data, attached, ...(same ? {} : { editing: "", mentionOpen: false }) });
  },
  // 新建: back to the skill picker; the current project stays in the list.
  async startOver(this: Page) {
    if (this.data.voiceBusy) return;
    await drop(this);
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
    this.setData({ projectsOpen: true });
    void sessions()
      .then((list) => !this.destroyed && this.setData({ projects: list.map((row) => projectView(row, this.data.skills)) }))
      .catch(() => undefined);
  },
  closeProjects(this: Page) {
    this.setData({ projectsOpen: false });
  },
  async switchProject(this: Page, e: WechatMiniprogram.TouchEvent) {
    if (this.data.voiceBusy) return;
    this.setData({ projectsOpen: false });
    if (e.currentTarget.dataset.id !== this.data.session?.id) await drop(this);
    try {
      await this.showSession(e.currentTarget.dataset.id);
      await this.load(true);
      this.poll(); // its replies and generations may still be running
    } catch (err) {
      error(err);
    }
  },
  // A skill starts a new project and fills the composer with its opener.
  async newProject(this: Page, e: WechatMiniprogram.TouchEvent) {
    if (this.data.voiceBusy) return;
    const skill = this.data.skills.find((s) => s.id === e.currentTarget.dataset.id);
    if (!skill) return;
    this.setData({ projectsOpen: false });
    await drop(this);
    try {
      const row = await createSession(skill.id);
      if (this.destroyed) return;
      remember(row.id);
      // A new project starts with an empty draft (no attachments or edit from the last one).
      this.setData({ session: { ...row, assets: [] }, materials: [], thumbs: {}, files: {}, attached: [], editing: "", ...skillHints(this.data.skills, { ...row, assets: [] }), prompt: skill.starter || this.data.prompt, mentionOpen: false });
      this.setData({ projects: [projectView(row, this.data.skills), ...this.data.projects] });
      await this.load(true);
      this.poll();
    } catch (err) {
      error(err);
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
      const row = await updateSession(s.id, s.version, { title: plan.title });
      if (this.destroyed || this.data.session?.id !== s.id) return;
      this.setData({ session: { ...this.data.session, version: row.version, data: row.data } });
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
