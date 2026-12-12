import { showArt } from "../../utils/ui-art";
import { error, tab, submitInput, openPage } from "../../utils/api";
import type { Job } from "../../services/types";
import type { ChatMessage } from "../../utils/chat";
import { chatMessages } from "../../utils/chat";
import { loadConfig } from "../../utils/config-cache";
import { navBottom } from "../../utils/nav-metrics";
import { createSession } from "../../services/agent";
import type { Skill, SessionDetail } from "../../services/agent";
import type { ProjectView } from "./session";
import { agentModels } from "./models";
import type { ChatModel } from "./models";
import { historyHandlers } from "./history";
import { sentMaterials, planPrompt } from "./plan";
import { editHandlers } from "./edit";
import { chatModel } from "../../services/chat-model";
import { streamHandlers } from "./stream";
import { sessionHandlers, projectView } from "./session";
import { remember } from "./remember";
import { materialHandlers, materialLabels } from "./materials";
import type { Labelled } from "./materials";
import { generateHandlers } from "./generate";
import { mentionHandlers, namedOnly } from "./mention";
import type { AudioLimit } from "./audio";
import { voiceHandlers } from "./voice";
import { skillHandlers, skillState, syncLegacySkills } from "./skills";
import { skillFrames, skillIcons } from "./skill-art";
import { asksForSubtitles, asksToRemoveSubtitles, openSound, openSubtitles, skillUpload, soundCommand, useSkillAction } from "./skill-actions";
import { accountPattern, accountRequest, douyinLink, linkPattern } from "./link";
import { importDraftLink, remakeHandlers, remakeState, selectedRemake } from "./remake";
import { selectedFiles } from "./remake-draft";


// Agent: one 创作项目 at a time (session.ts). Replies end with a 创作方案
// card that generates (generate.ts) from the project's materials.
Page({
  ...agentModels,
  ...historyHandlers,
  ...editHandlers,
  ...streamHandlers,
  ...sessionHandlers,
  ...materialHandlers,
  ...generateHandlers,
  ...mentionHandlers,
  ...voiceHandlers,
  ...skillHandlers,
  ...remakeHandlers,
  useSkillAction,
  openSubtitles,
  openSound,
  data: {
    ...remakeState,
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
    accountPattern: accountPattern.source,
    skillUpload,
    skillFrames,
    skillIcons,
    ...skillState([]),
    materials: [] as ReturnType<typeof materialLabels>,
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
    typing: false, // the composer has the keyboard (its outline)
    mentionOpen: false, // "@" typed: the project's materials to reference
    ready: false, // first history load finished (or a cached copy shown)
    // Follow-ups under the latest reply; they fill the composer like starters.
    planPrice: { id: "", text: "", note: "", spec: "" }, // the newest plan's points, what it makes, on 确认生成
    planModels: [] as { id: string; label: string }[], // models that fit it (model-picker)
    planModel: "",
    expanded: {} as Record<string, boolean>, // earlier plans opened to their full card
    attached: [] as Labelled[], // go with the message being written only
    editing: "", // the sent turn being edited (its job id), asked again on send
    files: {} as Record<string, { label: string; thumb: string; video: boolean; audio: boolean }>, // sent messages' attachments
    art: {} as Record<string, string>,
  },
  timer: 0,
  pendingSkills: undefined as Promise<void> | undefined,
  fetching: false,
  failed: false,
  loadVersion: 0,
  destroyed: false,
  historyPage: 1,
  history: [] as Job[],
  historyKey: "",
  partials: {} as Record<string, string>,
  streamId: "",
  streamTimer: 0,
  streamClose: undefined as undefined | (() => void),
  follow: true,
  onShow() {
    this.onResize();
    showArt(this, (art) => ({ art: { product: art.skillProduct, store: art.skillStore, image: art.skillImage, general: art.skillGeneral } }));
    tab(this, 3);
    void this.loadModels().catch(() => undefined);
    // The models (模型管理) cap each plan's length: plans shown before they
    // arrived are shown again as soon as they do (not after the price hint).
    void loadConfig().then(
      () => !this.destroyed && this.history.length && this.setData({ messages: chatMessages(this.history, this.partials) }),
      () => undefined,
    );
    void this.loadSession()
      .catch((e: Error) => !this.destroyed && this.setData({ projectsError: e.message || "加载失败" }))
      .then(() => this.load())
      .then(() => this.poll());
  },
  onResize() {
    const height = wx.getWindowInfo().windowHeight;
    this.setData({ navBottom: navBottom(), compactComposer: !!height && height < 650 });
  },
  onHide() {
    this.loadVersion++;
    this.fetching = false;
    this.setData({ loadingOlder: false });
    clearInterval(this.timer);
    this.stopStream();
  },
  onUnload() {
    this.destroyed = true;
    this.loadVersion++;
    clearInterval(this.timer);
    this.stopStream();
  },
  // A suggestion fills the composer; a Douyin link pasted there stays (a
  // skill's example after the link: 「反推这条视频的提示词」).
  quick(e: WechatMiniprogram.TouchEvent) {
    const value = String(e.currentTarget.dataset.value || ""), link = douyinLink(this.data.prompt);
    const prompt = link && !value.includes(link) ? link + " " + value : value;
    this.setData({ prompt, attached: namedOnly(this.data.attached, prompt), mentionOpen: false });
  },
  // A failed reply puts its question back in the composer, with what it
  // carried, to edit and resend in its place.
  retry(e: WechatMiniprogram.TouchEvent) {
    const id = String(e.currentTarget.dataset.id || "").replace(/a$/, "");
    if (this.history.some((j: Job) => j.id === id)) return this.editMessage({ currentTarget: { dataset: { id: id + "u" } } } as unknown as WechatMiniprogram.TouchEvent);
    const prompt = e.currentTarget.dataset.prompt || "";
    this.setData({ prompt, attached: namedOnly(this.data.attached, prompt), mentionOpen: false });
  },
  // The composer (components/prompt-editor) shows @图片N as its thumbnail;
  // it cannot be focused from here, so a filled-in text waits for a tap.
  focusComposer() {
    this.setData({ typing: true });
  },
  blur() {
    this.setData({ typing: false });
  },
  copy(e: WechatMiniprogram.TouchEvent) {
    wx.setClipboardData({ data: e.currentTarget.dataset.text });
  },
  async send() {
    if (this.data.busy || this.data.voiceBusy || this.data.voiceMode || this.data.starting || this.data.choosing) return;
    let project = this.data.session?.id;
    // The next turn is read with this reply as context, so wait for it
    // (unless it has been stuck for ten minutes: a long plan takes a while).
    const writing = (j: Job) => j.input.kind === "chat" && /queued|running/.test(j.status) && Date.now() - new Date(j.createdAt || 0).getTime() < 600000;
    if (this.history.some(writing)) {
      error(new Error("上一条还在回复，稍等一下再发"));
      return;
    }
    if (this.data.uploading) return error(new Error("素材还在上传，稍等一下再发"));
    const sound = soundCommand(this.data.prompt, this.data.soundSkills);
    const remove = this.data.removalAvailable && asksToRemoveSubtitles(this.data.prompt);
    if (!this.data.editing && (sound || remove || (this.data.subtitlesAvailable && asksForSubtitles(this.data.prompt)))) {
      const last = this.data.messages.slice().reverse().find((m: ChatMessage) => m.gen?.asset);
      if (sound) return this.openSound(undefined, sound, last?.gen?.asset);
      return this.openSubtitles(undefined, last?.gen?.asset, remove);
    }
    const pending = syncLegacySkills(this);
    if (pending) {
      const original = this.data.prompt, pins = this.data.session?.data.skills?.join();
      await pending;
      if (this.destroyed || this.pendingSkills || project !== this.data.session?.id || original !== this.data.prompt || pins !== this.data.session?.data.skills?.join()) return;
      if (this.data.busy || this.data.uploading || this.data.voiceBusy || this.data.voiceMode || this.data.choosing) return;
    }
    // 一键复刻 (a link skill): a pasted Douyin link is read into the project first.
    const account = accountRequest(this.data.pinnedOn, this.data.prompt);
    if (!account && this.data.linkSkill && douyinLink(this.data.prompt) && !(await importDraftLink(this))) return;
    const binding = account ? "" : selectedRemake(this);
    if (binding === null) return;
    const draft = this.data.prompt;
    const files = namedOnly(this.data.attached as Labelled[], binding + draft);
    const attached = binding && this.data.remakeSelection ? selectedFiles(this.data.remakeSelection, files, draft) : files;
    // Attachments alone ask for an analysis of them; audio alone (the Agent
    // does not hear it) needs a word on how to use it.
    const seen = attached.filter((m) => !m.isAudio);
    if (!this.data.prompt.trim() && attached.length && !seen.length) return error(new Error("说说这段音频怎么用，例如做背景音乐或口播"));
    const submitted = binding ? [binding, draft].filter(Boolean).join("\n") :
      draft.trim() ? draft : seen.length ? (seen.some((m) => !m.isImage) ? "分析这个视频" : "分析这张图片") : "";
    if (Array.from(submitted).length > this.data.limit) {
      return error(new Error((binding ? "加上主体替换要求后" : "") + "超出字数限制，请精简描述"));
    }
    if (!submitted) {
      error(new Error("请输入要发送的内容"));
      return;
    }
    this.setData({ busy: true });
    try {
      const model = await chatModel(this.data.model);
      if (this.destroyed || this.data.session?.id !== project || (binding && selectedRemake(this) !== binding)) return;
      if (model.id !== this.data.model) void this.loadModels(); // signed in again: show the picker
      if (!this.data.session) {
        const row = await createSession("general"); // a first message starts a free project
        if (this.destroyed || this.data.session) return;
        project = row.id;
        remember(row.id); // and is the one shown next visit
        this.setData({ session: { ...row, assets: [] }, projects: [projectView(row, this.data.skills), ...this.data.projects] });
        await this.load(true); // adopt the new project before its first turn shows
      }
      // This message's attachments only. Pictures need a model that reads
      // them; videos are watched by 视频理解 for any model. A picture an @
      // brought along is left out for one that does not (its name is enough).
      if (this.destroyed || this.data.session?.id !== project) return;
      const sees = (model.referenceTypes || []).includes("image");
      const assets = attached.filter((m) => sees || !m.mentioned).map((m) => m.id);
      if (!sees && attached.some((m) => m.isImage && !m.mentioned)) throw new Error(`${model.name} 看不到图片，请换成能识图的模型`);
      const job = await submitInput(
        { kind: "chat", model: model.id, prompt: submitted, resolution: "", ratio: "", duration: 0, assets, sessionId: project, ...(this.data.editing ? { revises: this.data.editing } : {}) },
        "agent",
        true, // the composer already shows the price; no dialog per message
      );
      if (this.destroyed || this.data.session?.id !== project) return;
      const added = chatMessages([job]);
      this.follow = true; // a new question follows its reply down
      this.setData({
        messages: [...this.data.messages.filter((m: ChatMessage) => !added.some((item) => item.id === m.id)), ...added],
        bottom: "m" + job.id + "a",
        replying: true,
      });
      if (this.data.prompt === draft || !this.data.prompt.trim()) this.setData({ prompt: "", mentionOpen: false });
      this.setData({ attached: [], editing: "", ...remakeState }); // the next message starts without them
      await this.load(true);
      this.poll();
    } catch (e) {
      error(e);
      // Deleted on another device: fall back to the remaining projects.
      if (!this.destroyed && /创作项目不存在/.test((e as Error)?.message || "")) void this.loadSession().then(() => this.load(true));
    } finally {
      if (!this.destroyed) this.setData({ busy: false });
    }
  },
  // 去编辑页精调: a plan opens in the editor. A plain reply is never taken
  // as a prompt (an answer like "好的，我会确保…" would be generated as is);
  // the user writes their own.
  use(e: WechatMiniprogram.TouchEvent) {
    const plan = (this.data.messages[Number(e.currentTarget.dataset.index)] as ChatMessage | undefined)?.plan;
    if (!plan) return;
    // The plan's materials, renumbered as the editor will number them (the
    // project's 图片3 alone is the editor's @图片1).
    const sent = sentMaterials(planPrompt(plan), this.data.materials);
    wx.setStorageSync("edit-draft", {
      kind: plan.kind,
      model: this.data.planModel, // the card's pick: its lengths and ratios
      // Whole: a revised long prompt keeps its end; the editor shows its own limit.
      prompt: sent.prompt,
      ratio: plan.ratio,
      resolution: plan.resolution || "",
      duration: plan.kind === "image" ? 0 : plan.duration,
      assets: sent.assets.map((a) => a.id),
    });
    openPage(this, { url: "/pages/create/index?kind=" + plan.kind });
  },
});
