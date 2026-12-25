import { reviewHandlers } from "../../utils/plan-review";
import { showArt } from "../../utils/ui-art";
import { tab } from "../../utils/api";
import type { Job, ChatMessage } from "../../services/types";
import { chatMessages } from "../../utils/chat";
import { navBottom } from "../../utils/nav-metrics";
import type { Skill, SessionDetail } from "../../services/agent";
import type { ProjectView } from "./session";
import { agentModels } from "./models";
import type { ChatModel } from "./models";
import { historyHandlers } from "./history";
import { patch } from "./patch";
import { planHandlers } from "./review";
import { saveDraft } from "./drafts";
import type { DraftState } from "./drafts";
import { editHandlers } from "./edit";
import { streamHandlers } from "./stream";
import { sessionHandlers } from "./session";
import { materialHandlers } from "./materials";
import type { Labelled } from "./materials";
import { generateHandlers } from "./generate";
import { mentionHandlers } from "./mention";
import type { AudioLimit } from "./audio";
import { voiceHandlers } from "./voice";
import { skillHandlers, skillState } from "./skills";
import { skillFrames, skillIcons } from "./skill-art";
import { openSound, openSubtitles, skillUpload, useSkillAction } from "./skill-actions";
import { linkPattern } from "./link";
import { openRemake } from "./remake";
import { sendHandlers } from "./send";
import { postHandlers } from "./post";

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
  ...sendHandlers,
  ...postHandlers,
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
    polishId: "", // the video 一键精修 is on
    postPrice: { id: "", text: "", note: "" }, // the newest 后期 plan's, on 确认处理
    working: "", // the finished video a tap has just sent to be worked over
    planModels: [] as { id: string; label: string }[], // models that fit it (model-picker)
    planModel: "",
    planModes: {} as Record<string, string>,
    recastOn: false, // 复刻模式 is on offer (a 原片复刻 model is published)
    modeText: {} as Record<string, string>,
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
});
