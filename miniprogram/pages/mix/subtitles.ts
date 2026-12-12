import { cancelled, chooseReferenceFile, enterPage, error, openTask, request, submitInput, upload } from "../../utils/api";
import type { Asset, Job, Row } from "../../services/types";
import { chooseSource, pickWorks } from "../../utils/work-picker";
import { editorAsset } from "../../utils/editor-assets";
import { playVideo } from "../../utils/play-video";
import { mixState } from "./state";
import type { MixConfig } from "./state";
import { recognize, restoreSubtitles, subtitleInput, tier } from "./subtitle-data";

type Tap = WechatMiniprogram.TouchEvent;
type Options = { asset?: string; job?: string };

Page({
  data: {
    ...restoreSubtitles(),
    source: null as Row<Asset> | null, config: null as MixConfig | null,
    loading: true, loadError: "", busy: false, picking: false, listening: false, notice: "",
    active: 0, resolution: "", duration: 0, preview: "",
    looks: mixState.captionLooks,
    sizes: [{ id: "small", label: "小" }, { id: "normal", label: "中" }, { id: "large", label: "大" }],
    positions: [{ id: "top", label: "上方" }, { id: "middle", label: "居中" }, { id: "bottom", label: "下方" }],
  },
  sourceOptions: {} as Options,
  revision: 0,
  visible: true,
  destroyed: false,
  onLoad(options: Options) {
    this.sourceOptions = options;
    void this.load();
  },
  onShow() {
    this.visible = true;
    enterPage(this);
  },
  onHide() {
    this.visible = false;
    if (this.data.listening) this.stopRecognition();
  },
  onUnload() {
    this.destroyed = true;
    this.revision++;
  },
  async load() {
    const run = ++this.revision;
    this.setData({ loading: true, loadError: "" });
    try {
      const config = await request<MixConfig>("/mix/config", "GET", undefined, undefined, false);
      if (run !== this.revision) return;
      if (!config.enabled || !config.subtitles || !config.model) throw new Error("一键配字幕暂未开放");
      this.setData({ config, resolution: config.model.resolutions[0] });
      const saved = this.sourceOptions.job ? (await request<Job>("/jobs/" + encodeURIComponent(this.sourceOptions.job))).input : undefined;
      if (run !== this.revision) return;
      if (saved && !saved.mix?.subtitles) throw new Error("原任务不是配字幕作品");
      const id = saved?.assets[0] || this.sourceOptions.asset;
      const file = id ? await request<Row<Asset>>("/assets/" + encodeURIComponent(id)) : null;
      if (run !== this.revision) return;
      const settings = restoreSubtitles(saved);
      const resolution = saved?.resolution || config.model.resolutions[0];
      this.setData({ config, resolution, ...settings, preview: settings.lines[0]?.text || settings.script.split("\n")[0] || "" });
      if (file) this.useSource(file);
    } catch (e) {
      if (run === this.revision) this.setData({ loadError: (e as Error).message || "读取失败" });
    } finally {
      if (run === this.revision) this.setData({ loading: false });
    }
  },
  useSource(file: Row<Asset>) {
    tier(this.data.config!, file);
    this.setData({ source: editorAsset(file), duration: Math.round((file.data.duration || 0) * 10) / 10, notice: "", loadError: "" });
  },
  async pick() {
    if (this.data.picking || this.data.busy || this.data.listening || !this.data.config) return;
    this.setData({ picking: true });
    try {
      const from = await chooseSource("视频");
      if (!from || this.destroyed) return;
      const file = from === "works" ? (await pickWorks(this, ["video"], 1))[0] : await upload((await chooseReferenceFile("video")).path);
      if (!file || this.destroyed || file.id === this.data.source?.id) return;
      this.useSource(file);
      this.setData({ lines: [], script: "", manual: true, active: 0, preview: "" });
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ picking: false });
    }
  },
  play() {
    if (this.data.source) playVideo(this, this.data.source.data.url, "原视频");
  },
  stopRecognition() {
    this.revision++;
    this.setData({ listening: false });
  },
  async listen() {
    const id = this.data.source?.id;
    if (!id || this.data.listening || this.data.busy || this.data.picking) return;
    if (this.data.lines.length) return this.setMode(false);
    const run = ++this.revision;
    const active = () => run === this.revision && this.visible && this.data.source?.id === id;
    this.setData({ listening: true, notice: "" });
    try {
      const lines = await recognize(id, active);
      if (!active()) return;
      if (!lines.length) return this.setData({ notice: "没有识别到人声，请手动输入字幕" });
      this.setData({ lines });
      this.setMode(false);
    } catch (e) {
      if (active()) this.setData({ notice: (e as Error).message || "识别失败，请重试" });
    } finally {
      if (active()) this.setData({ listening: false });
    }
  },
  setMode(manual: boolean) {
    const preview = manual ? this.data.script.split("\n")[0] : this.data.lines[0]?.text;
    this.setData({ manual, active: 0, preview: preview || "", notice: "" });
  },
  manualMode() {
    if (this.data.busy || this.data.picking) return;
    this.stopRecognition();
    this.setMode(true);
  },
  editText(e: WechatMiniprogram.Input) {
    const script = e.detail.value;
    this.setData({ script, preview: script.split("\n")[0] });
  },
  selectLine(e: Tap) {
    const active = Number(e.currentTarget.dataset.index);
    this.setData({ active, preview: this.data.lines[active]?.text || "" });
  },
  editLine(e: WechatMiniprogram.Input) {
    const active = Number(e.currentTarget.dataset.index);
    const text = e.detail.value.replace(/[\r\n]+/g, " ");
    this.setData({ active, preview: text, [`lines[${active}].text`]: text });
  },
  choose(e: Tap) {
    const { field, value } = e.currentTarget.dataset;
    if (!this.data.busy && ["size", "style", "position", "resolution"].includes(field)) this.setData({ [field]: value });
  },
  async generate() {
    if (this.data.busy || this.data.picking || this.data.listening) return;
    try {
      const input = subtitleInput(this.data);
      this.setData({ busy: true });
      const job = await submitInput(input, "subtitles");
      if (!this.destroyed && this.visible) openTask(job.id, this);
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ busy: false });
    }
  },
});
