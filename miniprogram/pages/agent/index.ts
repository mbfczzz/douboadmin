import { reviewHandlers } from "../../utils/plan-review";
import { showArt } from "../../utils/ui-art";
import { error, tab, submitInput } from "../../utils/api";
import type { Job, ChatMessage } from "../../services/types";
import { chatMessages } from "../../utils/chat";
import { navBottom } from "../../utils/nav-metrics";
import { createSession } from "../../services/agent";
import type { Skill, SessionDetail } from "../../services/agent";
import type { ProjectView } from "./session";
import { agentModels } from "./models";
import type { ChatModel } from "./models";
import { historyHandlers } from "./history";
import { patch } from "./patch";
import { planHandlers } from "./review";
import { saveDraft, finishEdit } from "./drafts";
import type { DraftState } from "./drafts";
import { editHandlers } from "./edit";
import { chatModel } from "../../services/chat-model";
import { streamHandlers } from "./stream";
import { sessionHandlers, projectView } from "./session";
import { remember } from "./remember";
import { materialHandlers, draftFor } from "./materials";
import type { Labelled } from "./materials";
import { generateHandlers } from "./generate";
import { mentionHandlers, currentMentions } from "./mention";
import type { AudioLimit } from "./audio";
import { voiceHandlers } from "./voice";
import { skillHandlers, skillState, syncLegacySkills } from "./skills";
import { skillFrames, skillIcons } from "./skill-art";
import { asksForSubtitles, asksToRemoveSubtitles, openSound, openSubtitles, skillUpload, soundCommand, useSkillAction } from "./skill-actions";
import { douyinLink, linkPattern } from "./link";
import { importDraftLink, openRemake, wantsRemake } from "./remake";

// Agent: one 创作项目 at a time (session.ts). Replies end with a 创作方案
// card that generates (generate.ts) from the project's materials.
Page({
  ...reviewHandlers,
  ...agentModels,
  ...historyHandlers,
  ...editHandlers,
  ...streamHandlers,
  ...sessionHandlers,
  ...materialHandlers,
  ...generateHandlers,
  ...planHandlers,
  ...mentionHandlers,
  ...voiceHandlers,
  ...skillHandlers,
  openRemake,
  useSkillAction,
  openSubtitles,
  openSound,
  data: {
    navBottom: 68,
    compactComposer: false,
    models: [] as ChatModel[], // chat models to talk to (DeepSeek / 豆包)
    model: "",
    current: null as ChatModel | null, // shown on the model pill
    modelsOpen: false,
    modelPrices: {} as Record<string, string>, // per model, filled when the picker opens
    sees: false, // the chosen chat model reads pictures
    priceHint: "",
    session: null as SessionDetail | null,
    projects: [] as ProjectView[],
    projectsOpen: false,
    newSkillsOpen: false,
    projectsReady: false, // projects and skills have loaded once
    projectsError: "",
    skills: [] as Skill[],
    // The project's skills (skills.ts): those pinned, the picker by category.
    skillsOpen: false,
    starting: false,
    choosing: false,
    linkPattern,
    skillUpload,
    skillFrames,
    skillIcons,
    ...skillState([]),
    materials: [] as Labelled[],
    thumbs: {} as Record<string, string>, // "图片1" -> its picture, for plan cards
    uploading: false,
    voiceReady: false, // 按住说话 can be offered (the server's recognition is set up)
    voiceMode: false,
    voiceBusy: false, // held or turning into text: the toggle waits (the words would be lost)
    audio: null as AudioLimit, // what a reference audio may be (the longest a video model takes); null: no 音频 button
    // 录音 / 试听 (components/audio-recorder): listening only when recordMax is 0.
    recordOpen: false,
    recordMax: 15,
    recordMin: 2,
    recordSrc: "",
    recordLength: 0,
    generating: false,
    prompt: "",
    limit: 20000, // characters one message may have: the chosen model's (模型管理) once loaded; the default before
    messages: [] as ChatMessage[],
    busy: false,
    replying: false, // a reply is being written: the send button stops it
    bottom: "",
    hasOlder: false,
    loadingOlder: false,
    historyError: "",
    undoQuick: false,
    typing: false, // the composer has the keyboard (its outline)
    mentionOpen: false, // "@" typed: this message's attachments
    ready: false, // first history load finished (or a cached copy shown)
    // Follow-ups under the latest reply; they fill the composer like starters.
    planPrice: { id: "", text: "", note: "", spec: "" }, // the newest plan's points, what it makes, on 确认生成
    planModels: [] as { id: string; label: string }[], // models that fit it (model-picker)
    planModel: "",
    manualPlan: "",
    subtitlePick: { id: "", remove: false },
    expanded: {} as Record<string, boolean>, // earlier plans opened to their full card
    attached: [] as Labelled[], // go with the message being written only
    editing: "", // the sent turn being edited (its job id), asked again on send
    files: {} as Record<string, { label: string; thumb: string; video: boolean; audio: boolean }>, // sent messages' attachments
    art: {} as Record<string, string>,
  },
  timer: 0,
  priceKey: "",
  priceRun: 0,
  priceTimer: 0,
  chatCeiling: undefined as number | undefined,
  original: undefined as DraftState | undefined,
  pendingSkills: undefined as Promise<void> | undefined,
  fetching: false,
  failed: false,
  loadVersion: 0,
  destroyed: false,
  visible: true,
  historyPage: 1,
  history: [] as Job[],
  historyKey: "",
  visit: 0,
  partials: {} as Record<string, string>,
  streamId: "",
  streamTimer: 0,
  streamClose: undefined as undefined | (() => void),
  follow: true,
  onShow() {
    this.visible = true;
    this.onResize();
    showArt(this, (art) => ({ art: { product: art.skillProduct, store: art.skillStore, image: art.skillImage, general: art.skillGeneral } }));
    tab(this, 3);
    // The models (模型管理) cap each plan's length: plans shown before they
    // arrived are shown again as soon as they do (not after the price hint).
    const history = this.history;
    void this.loadModels(() => {
      if (this.visible && history !== this.history && this.history.length)
        patch(this, { messages: chatMessages(this.history, this.partials) });
    }).catch(() => undefined);
    void this.loadSession()
      .catch((e: Error) => !this.destroyed && this.setData({ projectsError: e.message || "加载失败" }))
      .then(() => { if (this.visible && !this.destroyed) return this.load(false, true); })
      .then(() => { if (this.visible && !this.destroyed) this.poll(); });
  },
  onResize() {
    const height = wx.getWindowInfo().windowHeight;
    patch(this, { navBottom: navBottom(), compactComposer: !!height && height < 650 });
  },
  onHide() {
    saveDraft(this);
    clearTimeout(this.priceTimer);
    this.visible = false;
    this.visit++;
    this.priceRun++;
    this.loadVersion++;
    this.fetching = false;
    this.setData({ loadingOlder: false, mentionOpen: false, modelsOpen: false });
    clearInterval(this.timer);
    this.stopStream();
  },
  onUnload() {
    saveDraft(this);
    clearTimeout(this.priceTimer);
    this.destroyed = true;
    this.loadVersion++;
    clearInterval(this.timer);
    this.stopStream();
  },
  // A failed reply puts its question back in the composer, with what it
  // carried, to edit and resend in its place.
  retry(e: WechatMiniprogram.TouchEvent) {
    const id = String(e.currentTarget.dataset.id || "").replace(/a$/, "");
    if (this.history.some((j: Job) => j.id === id)) return this.editMessage({ currentTarget: { dataset: { id: id + "u" } } } as unknown as WechatMiniprogram.TouchEvent);
    const prompt = e.currentTarget.dataset.prompt || "";
    this.quick({ currentTarget: { dataset: { value: prompt } } } as unknown as WechatMiniprogram.TouchEvent);
  },
  // The composer (components/prompt-editor) shows @图片N as its thumbnail;
  // it cannot be focused from here, so a filled-in text waits for a tap.
  focusComposer() {
    this.setData({ typing: true, mentionOpen: false });
  },
  blur() {
    this.setData({ typing: false });
  },
  copy(e: WechatMiniprogram.TouchEvent) {
    wx.setClipboardData({ data: e.currentTarget.dataset.text });
  },
  async send() {
    if (this.data.busy || this.data.voiceBusy || this.data.voiceMode || this.data.starting || this.data.choosing) return;
    if (this.data.mentionOpen) return error(new Error("请先点选要引用的素材"));
    let project = this.data.session?.id;
    // The next turn is read with this reply as context, so wait for it
    // (unless it has been stuck for ten minutes: a long plan takes a while).
    const writing = (j: Job) => j.input.kind === "chat" && /queued|running/.test(j.status) && Date.now() - new Date(j.createdAt || 0).getTime() < 600000;
    if (this.history.some(writing)) return error(new Error("上一条还在回复，稍等一下再发"));
    if (this.data.uploading) return error(new Error("素材还在上传，稍等一下再发"));
    const sound = soundCommand(this.data.prompt, this.data.soundSkills);
    const remove = this.data.removalAvailable && asksToRemoveSubtitles(this.data.prompt);
    if (!this.data.editing && (sound || remove || (this.data.subtitlesAvailable && asksForSubtitles(this.data.prompt)))) {
      const last = this.data.messages.slice().reverse().find((m: ChatMessage) => m.gen?.asset);
      if (sound) return this.openSound(undefined, sound, last?.gen?.asset);
      return this.openSubtitles(undefined, last?.gen?.asset, remove);
    }
    const chosen = this.data.model;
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
    const draft = this.data.prompt;
    const previous = this.data.editing ? this.history.find((j: Job) => j.id === this.data.editing && j.input.sessionId === project) : undefined;
    if (!currentMentions(this.data, previous?.input)) return;
    const attached = this.data.attached as Labelled[];
    // Attachments alone ask for an analysis of them; audio alone (the Agent
    // does not hear it) needs a word on how to use it.
    const seen = attached.filter((m) => !m.isAudio);
    if (!this.data.prompt.trim() && attached.length && !seen.length) return error(new Error("说说这段音频怎么用，例如做背景音乐或口播"));
    const submitted = draft.trim() ? draft : seen.length ? (seen.some((m) => !m.isImage) ? "分析这个视频" : "分析这张图片") : "";
    if (!submitted) return error(new Error("请输入要发送的内容"));
    if (Array.from(submitted).length > this.data.limit) return error(new Error("超出字数限制，请精简描述"));
    const inProject = () => !this.destroyed && this.data.session?.id === project;
    const active = () => inProject() && (!chosen || chosen === this.data.model) && attached.length === this.data.attached.length &&
      attached.every((m, i) => m.id === this.data.attached[i].id && m.label === this.data.attached[i].label);
    this.setData({ busy: true });
    try {
      const model = await chatModel(chosen);
      if (!active()) return;
      if (model.id !== this.data.model) void this.loadModels(); // signed in again: show the picker
      if (!this.data.session) {
        const row = await createSession("general"); // a first message starts a free project
        if (this.destroyed || this.data.session) return;
        project = row.id;
        remember(row.id, this);
        this.setData({ session: { ...row, assets: [] }, projects: [projectView(row, this.data.skills), ...this.data.projects] });
        await this.load(true); // adopt the new project before its first turn shows
      }
      if (!active()) return;
      const sees = (model.referenceTypes || []).includes("image");
      const assets = attached.map((m) => m.id);
      if (!sees && attached.some((m) => m.isImage)) throw new Error(`${model.name} 看不到图片，请换成能识图的模型`);
      const visit = this.visit; // The first message may just have opened its project.
      const job = await submitInput(
        { kind: "chat", model: model.id, prompt: submitted, resolution: "", ratio: "", duration: 0, assets, sessionId: project, ...(this.data.editing ? { revises: this.data.editing } : {}) },
        "agent",
        true,
        { rows: [], notes: [], chatCeiling: this.chatCeiling, active: () => this.visit === visit && active() },
      );
      if (!inProject()) return;
      const added = chatMessages([job]);
      this.follow = true; // a new question follows its reply down
      this.setData({
        messages: [...this.data.messages.filter((m: ChatMessage) => !added.some((item) => item.id === m.id)), ...added],
        bottom: "m" + job.id + "a",
        replying: true,
      });
      if (this.data.editing) finishEdit(this);
      else {
        const prompt = this.data.prompt === draft ? "" : this.data.prompt;
        this.setData({ prompt, attached: [], undoQuick: false, mentionOpen: false });
        saveDraft(this);
        void this.refreshChatPrice(250);
      }
      await this.load(true);
      this.poll();
    } catch (e) {
      error(e);
      if (/模型已下架/.test((e as Error).message)) void this.loadModels().catch(() => undefined);
      // Deleted on another device: fall back to the remaining projects.
      if (!this.destroyed && /创作项目不存在/.test((e as Error)?.message || "")) void this.loadSession().then(() => this.load(true));
    } finally {
      if (!this.destroyed) this.setData({ busy: false });
    }
  },
});
