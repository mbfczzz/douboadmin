import { cancelled, error } from "../../utils/api";
import type { Asset, Row } from "../../services/types";
import { sourceHandlers, sourceState, loadSource, pickVideo, submitEdit } from "./source";
import { editorAsset } from "../../utils/editor-assets";
import { mixState } from "./state";
import { recognize, restoreSubtitles, subtitleInput, tier } from "./subtitle-data";

type Tap = WechatMiniprogram.TouchEvent;

Page({
  data: {
    ...restoreSubtitles(),
    ...sourceState,
    picking: false, listening: false, notice: "",
    active: 0, resolution: "", duration: 0, preview: "",
    looks: mixState.captionLooks,
    sizes: [{ id: "small", label: "小" }, { id: "normal", label: "中" }, { id: "large", label: "大" }],
    positions: [{ id: "top", label: "上方" }, { id: "middle", label: "居中" }, { id: "bottom", label: "下方" }],
  },
  ...sourceHandlers,
  onHide() {
    this.visible = false;
    if (this.data.listening) this.stopRecognition();
  },
  onUnload() {
    this.destroyed = true;
    this.revision++;
  },
  load() {
    return loadSource(this, "subtitles", (config, saved) => {
      const draft = restoreSubtitles(saved);
      const resolution = saved?.resolution || config.model!.resolutions[0];
      this.setData({ config, resolution, ...draft, preview: draft.lines[0]?.text || draft.script.split("\n")[0] || "" });
    }, file => this.useSource(file));
  },
  useSource(file: Row<Asset>) {
    tier(this.data.config!, file);
    this.setData({ source: editorAsset(file), duration: Math.round((file.data.duration || 0) * 10) / 10, notice: "", loadError: "" });
  },
  async pick() {
    if (this.data.picking || this.data.busy || this.data.listening || !this.data.config) return;
    this.setData({ picking: true });
    try {
      const file = await pickVideo(this);
      if (!file || this.destroyed || file.id === this.data.source?.id) return;
      this.useSource(file);
      this.setData({ lines: [], script: "", manual: true, active: 0, preview: "" });
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ picking: false });
    }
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
    await submitEdit(this, "subtitles", () => subtitleInput(this.data));
  },
});
