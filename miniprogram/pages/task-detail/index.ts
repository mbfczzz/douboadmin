import { keepImages, recallRow, rememberRows } from "../../utils/view-cache";
import { saveResults, previewResults } from "./results";
import { ask } from "../../services/dialog";
import { playVideo } from "../../utils/play-video";
import {
  request,
  error,
  jobView,
  enterPage,
  hasSession,
  sessionUserId,
  login,
  openPage,
  switchPageTab,
} from "../../utils/api";
import type { Job, Row, Asset } from "../../services/types";
import { retry } from "./retry";
import { assetViews } from "./assets";
import { remakeHandlers } from "./remake";
import { specHandlers, specState } from "./remake-options";
import { draftHandlers, draftState } from "./remake-draft";
import { swapHandlers } from "./swap";
import { workOver } from "./post";
import { takeRemake } from "../../services/remake-entry";
import type { RemakeEntry } from "../../services/remake-entry";
import type { SwapRow } from "./swap";
import { openProject } from "../../utils/agent-project";

const data = {
  ...draftState,
  ...specState,
  remakeLabels: {} as Record<string, string>,
  candidateCount: 0,
  audioSrc: "", // a reference audio played in the sheet (components/audio-recorder, listening only)
  audioLength: 0,
  job: null as ReturnType<typeof jobView> | null,
  loading: true,
  loadError: "",
  busy: false,
  working: false, // 后期 is being chosen or sent
  assets: [] as ReturnType<typeof assetViews>,
  swaps: [] as SwapRow[], // 一键复刻: which picture replaces which subject
  swapUrls: {} as Record<string, string>, // picture of each swap pick
  swapUploading: -1, // active slot, including slot 0 when no subjects were found
  swapLoaded: false,
  mainKept: "", // the main person, kept while others are swapped
  breakdownMissing: false, // 生成同款 would have only the title to go on
  breakdownUnread: false, // the breakdown could not be read (network)
  breakdownStale: false, // an older breakdown, or one that found nobody: 重新拆解 swaps better
  rebreaking: false,
  remakeModels: [] as { id: string; label: string }[], // 生成同款 can use (model-picker)
  remakeModel: "",
  needsLogin: false,
  signingIn: false,
  assetError: "",
  loadingAssets: false,
  promptOpen: false, // long prompts start folded to five lines
};
export type TaskData = typeof data;

Page({
  ...remakeHandlers,
  ...specHandlers,
  ...draftHandlers,
  ...swapHandlers,
  data,
  id: "",
  entry: undefined as RemakeEntry | undefined,
  timer: 0,
  fetching: false,
  retry,
  workOver,
  destroyed: false,
  visible: true,
  remakeVisit: 0,
  onLoad(o: Record<string, string>) {
    this.id = o.id;
    this.entry = takeRemake(o.id);
    this.setData({ candidateCount: this.entry?.pictures.length || 0 });
    // Opened from the queue or works list: show that row now, then refresh.
    const known = recallRow<ReturnType<typeof jobView>>(o.id);
    if (known) this.setData({ job: jobView(known), loading: false });
  },
  onShow() {
    this.visible = true;
    enterPage(this);
    void this.load();
    this.startPolling();
  },
  startPolling() {
    clearInterval(this.timer);
    if (
      hasSession() &&
      !["succeeded", "failed"].includes(this.data.job?.status || "")
    )
      this.timer = setInterval(() => void this.load(), 3000);
  },
  async signIn() {
    if (this.data.signingIn) return;
    this.setData({ signingIn: true });
    try {
      await login("tasks");
      await this.load();
      this.startPolling();
    } catch (e) {
      error(e);
    } finally {
      if (!this.destroyed) this.setData({ signingIn: false });
    }
  },
  onHide() {
    this.visible = false;
    this.remakeVisit++;
    clearInterval(this.timer);
  },
  onUnload() {
    this.visible = false;
    this.destroyed = true;
    clearInterval(this.timer);
  },
  requireLogin() {
    clearInterval(this.timer);
    this.resetRemake();
    this.setData({ ...draftState, ...specState, needsLogin: true, loading: false, loadError: "", job: null,
      assets: [], assetError: "", swaps: [], swapLoaded: false, audioSrc: "", remakeLabels: {} });
  },
  async load() {
    if (!hasSession()) return this.requireLogin();
    const owner = sessionUserId();
    if (this.data.job?.userId && this.data.job.userId !== owner) this.requireLogin();
    if (this.fetching) return;
    this.fetching = true;
    try {
      const j = await request<Job>("/jobs/" + this.id);
      if (this.destroyed) return;
      if (owner !== sessionUserId() || j.id !== this.id || j.userId && j.userId !== owner) return this.requireLogin();
      const final = (status?: string) => status === "succeeded" || status === "failed";
      const wasFinal = final(this.data.job?.status);
      const [job] = keepImages(this.data.job ? [this.data.job] : [], [jobView(j)]);
      rememberRows([job]); // 分享 opens with these same links
      this.setData({
        job, // the result already playing keeps its URL
        loading: false,
        loadError: "",
        needsLogin: false,
      });
      if (final(j.status))
        clearInterval(this.timer);
      else if (wasFinal) this.startPolling(); // shown as done, but retried since
      if (
        (j.input.assets || []).length &&
        !this.data.swapLoaded &&
        !this.data.assets.length &&
        !this.data.assetError
      )
        await this.loadAssets();
      if (!this.data.assetError) void this.loadSwaps();
      void this.loadRemakeModels().catch(() => undefined); // its 生成同款 model choice
    } catch (e) {
      if (this.destroyed) return;
      if (!hasSession() || owner !== sessionUserId()) this.requireLogin();
      else this.setData({ loading: false, needsLogin: false, loadError: (e as Error).message });
    } finally {
      this.fetching = false;
    }
  },
  async loadAssets() {
    if (!this.data.job || this.data.loadingAssets) return;
    const owner = sessionUserId(), id = this.id;
    const current = () => !this.destroyed && this.data.job?.id === id && owner === sessionUserId();
    this.setData({ loadingAssets: true, assetError: "" });
    try {
      const ids: string[] = this.data.job.input.assets;
      const rows = await Promise.all(ids.map(assetId => request<Row<Asset>>("/assets/" + assetId)));
      if (rows.some((row, i) => row.id !== ids[i])) throw Error("素材编号不符");
      if (current())
        this.setData({
          assets: assetViews(rows),
        });
    } catch {
      if (current()) {
        if (!hasSession()) this.requireLogin();
        else this.setData({ assetError: "参考素材暂时无法加载，点击重试" });
      }
    } finally {
      if (!this.destroyed) {
        this.setData({ loadingAssets: false });
        if (!this.data.assetError && !this.fetching) void this.loadSwaps();
      }
    }
  },
  previewAsset(e: WechatMiniprogram.TouchEvent) {
    const assets: ReturnType<typeof assetViews> = this.data.assets;
    const urls = assets.filter((a) => a.isImage).map((a) => a.data.url);
    const current = String(e.currentTarget.dataset.url || "");
    if (urls.includes(current)) wx.previewImage({ urls, current });
  },
  // A reference (a tile under 参考素材 or a chip in the prompt): images open
  // the gallery, videos play, audio plays in the sheet.
  previewChip(e: WechatMiniprogram.TouchEvent) {
    const assets: ReturnType<typeof assetViews> = this.data.assets;
    const a = assets.find((x) => x.id === e.currentTarget.dataset.id);
    if (a?.isVideo) playVideo(this, a.data.url, a.label);
    else if (a?.kind === "audio") this.setData({ audioSrc: a.data.url, audioLength: a.data.duration || 0 });
    else if (a) this.previewAsset({ currentTarget: { dataset: { url: a.data.url } } } as unknown as WechatMiniprogram.TouchEvent);
  },
  closeAudio() {
    this.setData({ audioSrc: "" });
  },
  togglePrompt() {
    this.setData({ promptOpen: !this.data.promptOpen });
  },
  copyPrompt() {
    const prompt = this.data.job?.input.prompt;
    if (prompt) wx.setClipboardData({ data: prompt, success: () => wx.showToast({ title: "已复制提示词", icon: "none" }) });
  },
  openTemplate() {
    const id = this.data.job?.input.templateId;
    if (id) openPage(this, { url: "/pages/template-detail/index?id=" + encodeURIComponent(id) });
  },
  edit() {
    const { input, redo } = this.data.job || {};
    if (!input) return;
    if (redo) return openPage(this, { url: redo });
    if (input.templateId && !input.prompt)
      return openPage(this, { url: "/pages/template-detail/index?id=" + encodeURIComponent(input.templateId) });
    const plan = input.purpose === "mixplan", mix = input.kind === "mix" || plan;
    wx.setStorageSync(mix ? "mix-draft" : "edit-draft", input);
    const plans = plan && this.data.job!.status === "succeeded" ? "?plans=" + encodeURIComponent(this.data.job!.id) : "";
    openPage(this, { url: mix ? "/pages/mix/index" + plans : "/pages/create/index" });
  },
  continueCreate() {
    const { input, redo = "" } = this.data.job || {}, tool = redo.split("?")[0], action = input?.mix?.sound?.action;
    if (input?.mix && (input.sessionId || input.mix.post && !tool)) {
      if (input.sessionId) openProject(input.sessionId); // where it was made, not whichever project was open last
      return switchPageTab(this, "/pages/agent/index");
    }
    if (tool) return openPage(this, { url: tool + (action ? "?action=" + encodeURIComponent(action) : "") });
    const kind = input?.kind;
    openPage(this, { url: kind === "mix" || input?.purpose === "mixplan" ? "/pages/mix/index" : "/pages/create/index?kind=" + (kind === "image" ? "image" : "video") });
  },
  save(e?: WechatMiniprogram.CustomEvent<{ index?: number }>) {
    return saveResults(this, e?.detail?.index);
  },
  preview(e?: WechatMiniprogram.CustomEvent<{ index?: number }>) {
    return previewResults(this, e?.detail?.index || 0);
  },
  share() {
    if (!this.data.job || this.data.job.deleted) return;
    openPage(this, { url: "/pages/share/index?id=" + this.id });
  },
  // 截帧: a picture of this video, to make the next one from.
  still() {
    const job = this.data.job;
    if (job?.resultAssetId && !job.deleted) openPage(this, { url: "/pages/mix/still?asset=" + encodeURIComponent(job.resultAssetId) });
  },
  async remove() {
    if (this.data.busy) return;
    const confirmed = await ask({
      title: "删除这个作品？",
      rows: [{ label: "作品", value: "不再展示" }, { label: "分享链接", value: "失效" }, { label: "订单和积分记录", value: "保留" }],
      confirmText: "删除",
      tone: "danger",
      icon: "delete",
    });
    if (!confirmed) return;
    this.setData({ busy: true });
    try {
      await request("/works/" + this.id, "DELETE");
      await this.load();
      wx.showToast({ title: "已删除", icon: "success" });
    } catch (e) {
      error(e);
    } finally {
      this.setData({ busy: false });
    }
  },
});
