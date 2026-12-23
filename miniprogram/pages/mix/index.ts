import { mixConfig, sourceFile } from "./source";
import { showArtFiles } from "../../utils/ui-art";
import { playVideo } from "../../utils/play-video";
import { error, enterPage, openPage, openTab, sessionUserId } from "../../utils/api";
import type { Row, Asset, Input } from "../../services/types";
import {
  restoreEditorAssets,
  clearEditorAssets,
} from "../../utils/editor-assets";
import { mixState } from "./state";
import { lookChoices, lookPhotos, lookView } from "./looks";
import { cancelPrice, updatePrice } from "./price";
import { addAssets, uploadMusic, restoreMusic } from "./assets";
import { startMix, mixInput } from "./submit";
import { boardHandlers, fileNames, makeBoards, planShots, resumeBoard } from "./boards";
import { openPlans, planSettings } from "./plan-open";
import { savedSounds, scoreHandlers } from "./score";
import { rewriteScript, undoRewrite } from "./rewrite";

Page({
  ...boardHandlers,
  ...scoreHandlers,
  data: mixState,
  assetRevision: 0,
  restoreIds: [] as string[],
  revision: 0,
  restored: false,
  visible: true,
  destroyed: false,
  planJob: "", // a finished 看方案 task, opened from 任务详情
  onLoad(query?: { plans?: string }) {
    this.planJob = query?.plans || "";
  },
  onShow() {
    this.visible = true;
    if (this.data.planOwner && this.data.planOwner !== sessionUserId()) {
      clearEditorAssets(this);
      this.setData({ ...mixState });
    }
    showArtFiles(this, (url) => {
      const lookArt = Object.fromEntries(lookPhotos.map((f) => [f, url(f)]));
      return { "styles[0].image": url("mix-natural"), "styles[1].image": url("mix-fast"), "styles[2].image": url("mix-cinema"),
        lookArt, demo: lookView(this.data.look, lookArt).demo, aiDemo: lookView("", lookArt).demo };
    });
    enterPage(this);
    void this.load();
    const added = wx.getStorageSync("mix-add-asset") as Row<Asset>;
    if (added) {
      wx.removeStorageSync("mix-add-asset");
      if (
        this.data.assets.length < 10 &&
        !this.data.assets.some((a: Row<Asset>) => a.id === added.id)
      )
        this.setData({
          assets: [
            ...this.data.assets,
            { ...added, isImage: added.data.type.startsWith("image/") },
          ],
        });
      const text = wx.getStorageSync("mix-source-text");
      wx.removeStorageSync("mix-source-text");
      if (text && !this.data.script) this.setData({ script: text, auto: false });
    }
    // 再编辑 / 修改后再试 from 任务详情: the job's own choices.
    const draft = wx.getStorageSync("mix-draft") as Input;
    if (draft) {
      this.restored = true;
      wx.removeStorageSync("mix-draft");
      const mix = draft.mix;
      const auto = mix?.style === "auto";
      const on = {
        transcribe: !!mix?.transcribe, arrange: !!mix?.arrange,
        narration: !auto && !!mix?.narration, captions: !auto && !!mix?.captions,
      };
      this.setData({
        ...resumeBoard(draft),
        ...planSettings(draft),
        auto,
        brief: auto ? draft.prompt : "",
        script: auto ? "" : draft.prompt || "",
        autoVoice: !auto || !!mix?.narration,
        autoCaptions: !auto || !!mix?.captions,
        scriptBefore: "",
        ratio: draft.ratio,
        resolution: draft.resolution,
        duration: draft.duration,
        look: mix?.look || "",
        style: auto ? "clean" : mix?.style || "clean",
        keepOriginalAudio: mix?.keepOriginalAudio ?? true,
        ...on, on,
        trim: !!mix?.trim,
        captionStyle: mix?.captionStyle || "classic",
        musicId: mix?.music || "",
        ...savedSounds(mix),
        musicIssue: mix?.music ? "正在核对配乐" : "",
        musicLabel: mixState.musicLabel,
        // A job without music kept 0: its volume starts at the default again.
        musicVolume: mix?.music || mix?.aiMusic || auto ? Math.round((mix?.musicVolume ?? 0.2) * 100) : 20,
        ttsModel: mix?.ttsModel || "",
        selectedVoice: draft.voice || "",
      });
      void this.restoreAssets(draft.assets);
      if (this.planJob) void openPlans(this, this.planJob, draft);
      this.planJob = "";
    }
  },
  create() {
    openTab(this, "/pages/studio/index");
  },
  onHide() {
    this.visible = false;
    this.revision++;
  },
  onUnload() {
    cancelPrice(this);
    this.destroyed = true;
    this.visible = false;
    this.assetRevision++;
    this.revision++;
  },
  // What AI混剪 offers now (GET /mix/config); a choice it no longer has
  // falls back to the first it does.
  async load() {
    const version = ++this.revision;
    try {
      const config = await mixConfig();
      if (version !== this.revision || !this.visible || this.destroyed) return;
      const d = this.data, model = config.model;
      const pick = <T>(list: T[] | undefined, value: T) => (!list?.length || list.includes(value) ? value : list[0]);
      const durations = model?.durations?.length ? model.durations : [d.duration];
      const duration = durations.includes(d.duration) ? d.duration : durations.find((n) => n >= 30) || durations[durations.length - 1];
      const voiceModels = config.voiceModels || [];
      const modelIndex = Math.max(0, voiceModels.findIndex((m) => m.id === d.ttsModel));
      const voices = voiceModels[modelIndex]?.voices || [];
      const transcribe = d.transcribe && !!config.transcribe;
      const arrange = d.arrange && !!config.arrange;
      this.setData({
        auto: !d.config && !d.script && !this.restored ? !!config.autoFilm : d.auto,
        config: { ...config, message: config.message || (config.enabled ? "" : "AI混剪暂未开放") },
        ratio: pick(model?.ratios, d.ratio),
        resolution: pick(model?.resolutions, d.resolution),
        ...lookChoices(config, d.look, d.lookArt),
        lookInView: d.look && config.looks?.includes(d.look) ? "look-" + d.look : "",
        durations,
        duration,
        durationIndex: durations.indexOf(duration),
        scriptLimit: config.scriptLimit || 1000,
        features: mixState.features.filter((f) => (f.field !== "transcribe" || config.transcribe) && (f.field !== "arrange" || config.arrange)),
        transcribe, arrange, trim: d.trim && transcribe,
        count: Math.max(1, ...mixState.counts.filter((n) => n <= d.count && n <= (config.maxVariants || 1))),
        planCount: config.distinctBatch && d.planCount <= (config.maxVariants || 1) ? d.planCount : 1,
        on: { ...d.on, transcribe, arrange },
        modelNames: voiceModels.map((m) => m.name),
        planVoices: voiceModels[0]?.voices || [],
        voiceOptions: ["无配音", ...(voiceModels[0]?.voices || [])],
        modelIndex,
        voices,
        voiceIndex: Math.max(0, voices.indexOf(d.selectedVoice)),
        loadError: "",
      });
      updatePrice(this);
      void restoreMusic(this, version);
    } catch (e) {
      if (version === this.revision && this.visible && !this.destroyed)
        this.setData({ loadError: (e as Error).message });
    } finally {
      if (version === this.revision && this.visible && !this.destroyed)
        this.setData({ loading: false });
    }
  },
  async restoreAssets(ids: string[]) {
    await restoreEditorAssets(this, ids, sourceFile);
    const d = this.data;
    if (!this.destroyed && d.plans.length) this.setData({ planNames: fileNames(d), shots: planShots(d, d.plans[d.plan].board) });
  },
  retryAssets() {
    void this.restoreAssets(this.restoreIds);
  },
  clearAssets() {
    clearEditorAssets(this);
  },
  input(e: WechatMiniprogram.Input) {
    this.setData(this.data.auto ? { brief: e.detail.value } : { script: e.detail.value, scriptBefore: "" });
  },
  async rewrite() {
    await rewriteScript(this);
  },
  undoRewrite() {
    undoRewrite(this);
  },
  option(e: WechatMiniprogram.TouchEvent) {
    if (this.data.planning || (this.data.plans.length && this.data.busy)) return;
    const { field, value } = e.currentTarget.dataset;
    // A look plays at once: its note, photos and (lightly) a tap you feel.
    if (field === "look") wx.vibrateShort?.({ type: "light" });
    this.setData(field === "look" ? lookView(value, this.data.lookArt) : { [field]: value });
    updatePrice(this); // the price follows every choice (asked once each)
  },
  // Settings are local and always adjustable; only actions that need the
  // mix service (adding files, uploading music, starting) say it is not open.
  toggle(e: WechatMiniprogram.CustomEvent<{ value: boolean }>) {
    if (this.data.planning) return;
    const field = e.currentTarget.dataset.field;
    if (field === "choosing" || field.startsWith("auto")) this.setData({ [field]: e.detail.value });
    else this.setFeature(field, e.detail.value);
    // A removed track left the volume at 0: AI 配乐 would not be heard.
    if (field === "autoScore" && !this.data.musicVolume) this.setData({ musicVolume: 20 });
    updatePrice(this);
  },
  flip(e: WechatMiniprogram.TouchEvent) {
    const field = e.currentTarget.dataset.field as string;
    this.setFeature(field, !(this.data as Record<string, unknown>)[field]);
  },
  // 语音转文字 subtitles the videos' own speech: it keeps their sound and
  // never goes with 配音, which replaces it, nor with 按文案配画面.
  setFeature(field: string, on: boolean) {
    const next: Record<string, boolean> = { [field]: on };
    if (field === "narration" && on) Object.assign(next, { keepOriginalAudio: false, transcribe: false });
    if (field === "transcribe" && on) Object.assign(next, { keepOriginalAudio: true, narration: false, arrange: false });
    if ((field === "arrange" && on) || (field === "keepOriginalAudio" && !on)) next.transcribe = false;
    if (!(next.transcribe ?? this.data.transcribe)) next.trim = false; // 去掉停顿和口癖 goes with 语音转文字
    this.setData({ ...next, on: { ...this.data.on, ...next } });
    updatePrice(this);
  },
  closed() {
    if (this.data.config?.enabled) return false;
    const d = this.data;
    error(new Error(d.config?.message || d.loadError || (d.loading ? "正在加载，请稍候" : "AI混剪暂未开放")));
    return true;
  },
  // A length offered, by its place (a chip's data-i, or a slider's value).
  duration(e: { detail?: { value?: number | string }; currentTarget?: { dataset?: { i?: number } } }) {
    if (this.data.planning) return;
    const raw = e.detail?.value ?? e.currentTarget?.dataset?.i;
    const i = Math.min(this.data.durations.length - 1, Math.max(0, Number(raw) || 0));
    this.setData({ durationIndex: i, duration: this.data.durations[i] });
    updatePrice(this);
  },
  volume(e: WechatMiniprogram.SliderChange) {
    this.setData({ musicVolume: e.detail.value });
    updatePrice(this); // no AI 配乐 at 0
  },
  model(e: WechatMiniprogram.PickerChange) {
    const i = Number(e.detail.value), m = this.data.config?.voiceModels?.[i];
    this.setData({ modelIndex: i, ttsModel: m?.id || "", voices: m?.voices || [], voiceIndex: 0, selectedVoice: m?.voices[0] || "" });
    updatePrice(this);
  },
  voice(e: WechatMiniprogram.PickerChange) {
    const i = Number(e.detail.value);
    this.setData({ voiceIndex: i, selectedVoice: this.data.voices[i] || "" });
  },
  chooseMusic() {
    this.setData({ musicId: "", musicIssue: "", musicLabel: mixState.musicLabel, musicVolume: this.data.auto && !(this.data.autoScore && this.data.config?.soundModel) ? 0 : this.data.musicVolume });
    updatePrice(this);
  },
  async add() {
    if (this.data.planning) return;
    if (!this.closed()) await addAssets(this);
  },
  // A tap on a material shows it whole (a video plays).
  peek(e: WechatMiniprogram.TouchEvent) {
    const a = this.data.assets[Number(e.currentTarget.dataset.i)];
    if (!a || this.data.planning) return;
    if (a.isImage) wx.previewImage({ urls: [a.data.url] });
    else playVideo(this, a.data.url, a.data.name);
  },
  remove(e: WechatMiniprogram.TouchEvent) {
    if (this.data.uploading || this.data.planning) return;
    this.setData({
      assets: this.data.assets.filter(
        (a: Row<Asset>) => a.id !== e.currentTarget.dataset.id,
      ),
    });
  },
  async uploadMusic() {
    if (this.data.planning) return;
    if (!this.closed()) await uploadMusic(this);
  },
  hot() {
    openPage(this, { url: "/pages/hot-videos/index" });
  },
  async generate() {
    await startMix(this);
  },
  previewPlans() {
    return makeBoards(this, mixInput(this.data));
  },
  useScript() {
    if (this.data.busy || this.data.rewriting) return;
    this.setData({auto:true,choosing:true,brief:this.data.script || this.data.brief});
    updatePrice(this);
  },
});
