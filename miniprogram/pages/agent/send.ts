import { chatModel } from "../../services/chat-model";
import { createSession } from "../../services/agent";
import type { SessionDetail, Skill } from "../../services/agent";
import type { ChatMessage, Job } from "../../services/types";
import { error, submitInput } from "../../utils/api";
import { chatMessages } from "../../utils/chat";
import { sameSources } from "./context-refs";
import { draftFor } from "./draft-labels";
import { finishEdit, saveDraft } from "./drafts";
import type { DraftState } from "./drafts";
import { douyinLink } from "./link";
import type { Labelled } from "./materials";
import { sendText, unsaid } from "./mention";
import { importDraftLink, wantsRemake } from "./remake";
import { remember } from "./remember";
import { projectView } from "./session";
import type { ProjectView } from "./session";
import { syncLegacySkills } from "./skills";

// 发送: the composer's message, or one a finished video's card says for the
// user, each a chat turn of the open project.
type Page = Parameters<typeof importDraftLink>[0] & Parameters<typeof finishEdit>[0] & Parameters<typeof syncLegacySkills>[0] & {
  data: {
    session: SessionDetail | null; skills: Skill[]; projects: ProjectView[]; model: string; limit: number; messages: ChatMessage[];
    attached: Labelled[]; materials: Labelled[]; prompt: string; editing: string; linkSkill: boolean; mentionOpen: boolean;
    busy: boolean; uploading: boolean; starting: boolean; choosing: boolean; voiceBusy: boolean; voiceMode: boolean;
  };
  original?: DraftState;
  history: Job[];
  visit: number;
  follow: boolean;
  chatCeiling?: number;
  saving?: Promise<void>;
  setData(data: Record<string, unknown>): void;
  load(force?: boolean): Promise<void>;
  poll(): void;
  loadModels(): Promise<void>;
  loadSession(): Promise<void>;
  showSession(id: string): Promise<void>;
  refreshChatPrice(delay?: number): Promise<void>;
  quick(e: WechatMiniprogram.TouchEvent): void;
  addMaterial(e: WechatMiniprogram.TouchEvent): Promise<void>;
};
type Turn = { prompt: string; assets: string[]; revises?: string; about?: string };

const LONG_MS = 600000; // a reply stuck this long no longer holds the next one back
const writing = (j: Job) => j.input.kind === "chat" && /queued|running/.test(j.status) && Date.now() - new Date(j.createdAt || 0).getTime() < LONG_MS;

// The next turn is read with the last reply as context, so it waits for it.
function free(page: Page) {
  const { busy, starting, choosing, uploading } = page.data;
  if (busy || starting || choosing) return false;
  const why = page.history.some(writing) ? "上一条还在回复，稍等一下再发" : uploading ? "素材还在上传，稍等一下再发" : "";
  if (why) error(new Error(why));
  return !why;
}

// still: nothing the message was written from has changed; sent: tidy up.
async function submit(page: Page, turn: Turn, pictures: boolean, still: () => boolean, sent: () => void) {
  const chosen = page.data.model;
  let project = page.data.session?.id;
  const inProject = () => !page.destroyed && page.data.session?.id === project;
  const active = () => inProject() && (!chosen || chosen === page.data.model) && still();
  page.setData({ busy: true });
  try {
    const model = await chatModel(chosen);
    if (!active()) return;
    if (model.id !== page.data.model) void page.loadModels(); // signed in again: show the picker
    if (!page.data.session) {
      const row = await createSession("general"); // a first message starts a free project
      if (page.destroyed || page.data.session) return;
      project = row.id;
      remember(row.id, page);
      page.setData({ session: { ...row, assets: [] }, projects: [projectView(row, page.data.skills), ...page.data.projects] });
      await page.load(true); // adopt the new project before its first turn shows
    }
    if (!active()) return;
    if (pictures && !(model.referenceTypes || []).includes("image")) throw new Error(`${model.name} 看不到图片，请换成能识图的模型`);
    const visit = page.visit; // The first message may just have opened its project.
    const job = await submitInput(
      { kind: "chat", model: model.id, prompt: turn.prompt, resolution: "", ratio: "", duration: 0, assets: turn.assets, sessionId: project,
        ...(turn.revises ? { revises: turn.revises } : {}), ...(turn.about ? { about: turn.about } : {}) },
      "agent",
      true,
      { rows: [], notes: [], chatCeiling: page.chatCeiling, active: () => page.visit === visit && active() },
    );
    // Known as sent from here on, whether or not the conversation can be read again: the same words are not sent twice.
    if (!page.destroyed && page.data.session?.id === project && !page.history.some((j) => j.id === job.id)) page.history = [job, ...page.history];
    if (!inProject()) return;
    const added = chatMessages([job]);
    page.follow = true; // a new question follows its reply down
    page.setData({
      messages: [...page.data.messages.filter((m) => !added.some((item) => item.id === m.id)), ...added],
      bottom: "m" + job.id + "a",
      replying: true,
    });
    sent();
    // A work made here that the message speaks of was attached for the user.
    const known = new Set([...turn.assets, ...page.data.materials.map((m) => m.id)]);
    if (job.input.assets?.some((id) => !known.has(id))) void page.showSession(project!).catch(() => undefined);
    await page.load(true);
    page.poll();
  } catch (e) {
    error(e);
    if (/模型已下架/.test((e as Error).message)) void page.loadModels().catch(() => undefined);
    // Deleted on another device: fall back to the remaining projects.
    if (!page.destroyed && /创作项目不存在/.test((e as Error)?.message || "")) void page.loadSession().then(() => page.load(true));
  } finally {
    if (!page.destroyed) page.setData({ busy: false });
  }
}

export const sendHandlers = {
  // A next step on offer: 上传… picks the file, any other is sent at once, or
  // joins what is being written (as does one left for the user to finish).
  async nextStep(this: Page, e: WechatMiniprogram.TouchEvent) {
    const value = String(e.currentTarget.dataset.value || ""), { attached, prompt, editing } = this.data;
    if (!value.startsWith("上传")) return attached.length || prompt.trim() || editing || /[：:…]$/.test(value) ? this.quick(e) : sayAbout(this, value);
    const kind = /音|声/.test(value) ? "audio" : /视频|原片/.test(value) ? "video" : "image";
    await this.addMaterial({ currentTarget: { dataset: { kind } } } as unknown as WechatMiniprogram.TouchEvent);
    const now = this.data.attached, who = /^上传(.+)的新照片$/.exec(value)?.[1];
    if (!this.destroyed && now.length > attached.length && !this.data.prompt.trim()) this.setData({ prompt: who ? who + "换成@" + now[now.length - 1].label : unsaid(this.data, true) });
  },
  async send(this: Page) {
    const { busy, starting, choosing, voiceBusy, voiceMode, mentionOpen, model: chosen } = this.data;
    if (busy || starting || choosing || voiceBusy || voiceMode) return;
    if (mentionOpen) return error(new Error("请先点选要引用的素材"));
    if (!free(this)) return;
    const project = this.data.session?.id;
    const pending = syncLegacySkills(this);
    if (pending || this.saving) {
      const { prompt, attached, session, editing } = this.data;
      const pins = session?.data.skills?.join();
      try {
        await Promise.all([pending, this.saving]);
      } catch {
        return; // The failed material write reports the error.
      }
      if (this.destroyed || this.pendingSkills || this.saving || project !== this.data.session?.id || editing !== this.data.editing) return;
      const expected = draftFor(attached, this.data.attached, attached, prompt);
      if (expected.attached.length !== attached.length || this.data.attached.length !== attached.length)
        return error(new Error("素材已变更，请核对后发送"));
      if ((expected.prompt ?? prompt) !== this.data.prompt || pins !== this.data.session?.data.skills?.join()) return;
      if (this.data.busy || this.data.uploading || this.data.voiceBusy || this.data.voiceMode || this.data.choosing) return;
    }
    if (wantsRemake(this)) return this.openRemake();
    if (this.data.linkSkill && douyinLink(this.data.prompt) && !(await importDraftLink(this))) return;
    if (chosen && chosen !== this.data.model) return error(new Error("模型已切换，请重新发送"));
    const { prompt: draft, editing, attached } = this.data;
    const old = editing ? this.history.find((j) => j.id === editing && j.input.sessionId === project)?.input : undefined;
    const submitted = sendText(this.data, old);
    if (!submitted) return;
    const unchanged = sameSources(this.data, submitted);
    if (Array.from(submitted).length > this.data.limit) return error(new Error("超出字数限制，请精简描述"));
    const still = () => attached.length === this.data.attached.length && unchanged(this.data) &&
      attached.every((m, i) => m.id === this.data.attached[i].id && m.label === this.data.attached[i].label);
    const turn = { prompt: submitted, assets: attached.map((m) => m.id), revises: editing, about: old?.about };
    await submit(this, turn, attached.some((m) => m.isImage), still, () => {
      if (this.data.editing) return finishEdit(this);
      const prompt = this.data.prompt === draft ? "" : this.data.prompt;
      this.setData({ prompt, attached: [], undoQuick: false, mentionOpen: false });
      saveDraft(this);
      void this.refreshChatPrice(250);
    });
  },
};

// Said for the user by a finished video's card; what they were writing stays.
export async function sayAbout(page: Page, prompt: string, about = "") {
  if (page.data.session && free(page)) await submit(page, { prompt, assets: [], about }, false, () => true, () => undefined);
}
