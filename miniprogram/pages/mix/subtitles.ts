import { cancelled, error } from "../../utils/api";
import type { Asset, Input, Row } from "../../services/types";
import { sourceHandlers, sourceState, loadSource, pickVideo, submitEdit } from "./source";
import { editorAsset } from "../../utils/editor-assets";
import { choose } from "../../services/choice";
import { mixState } from "./state";
import { recognize, restoreSubtitles, savedLines, subtitleInput, tier } from "./subtitle-data";
import type { Line } from "./subtitle-lines";
import { insertLine, lineAt, moveEdge, spread, textLines } from "./subtitle-lines";

type Tap = WechatMiniprogram.TouchEvent;

Page({
  data: {
    ...restoreSubtitles(),
    ...sourceState,
    lines: [] as Line[], active: -1, focus: -1, at: 0, seconds: 0, preview: "", shown: 0,
    pasting: false, script: "",
    picking: false, listening: false, notice: "", resolution: "",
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
      this.setData({ config, resolution: saved?.resolution || config.model!.resolutions[0], ...restoreSubtitles(saved) });
    }, (file, saved) => this.useSource(file, saved));
  },
  useSource(file: Row<Asset>, saved?: Input) {
    tier(this.data.config!, file);
    const seconds = Math.floor((file.data.duration || 0) * 100) / 100;
    this.setData({ source: editorAsset(file), seconds, notice: "", loadError: "", pasting: false, script: "" });
    this.show(savedLines(saved, seconds), 0);
  },
  // The lines as they now are, at a moment: what the picture shows then.
  show(lines: Line[], at: number, active = lineAt(lines, at), focus = -1) {
    this.setData({ lines, at, active, focus, preview: lines[lineAt(lines, at)]?.text || "",
      shown: lines.filter((l) => l.text.trim()).length });
  },
  async pick() {
    if (this.data.picking || this.data.busy || this.data.listening || !this.data.config) return;
    this.setData({ picking: true });
    try {
      const file = await pickVideo(this);
      if (file && !this.destroyed && file.id !== this.data.source?.id) this.useSource(file);
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ picking: false });
    }
  },
  scrub(e: WechatMiniprogram.CustomEvent<{ at: number }>) {
    // The chosen line stays chosen: its edges are set from the picture found.
    const { at } = e.detail, { lines, active } = this.data, here = lineAt(lines, at);
    this.setData({ at, active: active < 0 ? here : active, focus: -1, preview: lines[here]?.text || "" });
  },
  // Lines worked on are not replaced without asking.
  async mayReplace() {
    if (!this.data.shown) return true;
    const answer = await choose("替换现在的 " + this.data.shown + " 句字幕？", [{ key: "yes", title: "替换", icon: "refresh" }, { key: "no", title: "保留现在的", icon: "check" }]);
    return answer === "yes" && !this.destroyed;
  },
  stopRecognition() {
    this.revision++;
    this.setData({ listening: false });
  },
  async listen() {
    const id = this.data.source?.id;
    if (!id || this.data.listening || this.data.busy || this.data.picking || !(await this.mayReplace())) return;
    if (this.data.listening || this.data.busy || this.data.source?.id !== id) return; // while asked
    const run = ++this.revision;
    const active = () => run === this.revision && this.visible && this.data.source?.id === id;
    this.setData({ listening: true, notice: "", pasting: false });
    try {
      const lines = await recognize(id, active);
      if (!active()) return;
      if (!lines.length) return this.setData({ notice: "没有识别到人声，可以拖到要出字幕的画面，自己加一句" });
      this.show(lines, lines[0].start);
    } catch (e) {
      if (active()) this.setData({ notice: (e as Error).message || "识别失败，请重试" });
    } finally {
      if (active()) this.setData({ listening: false });
    }
  },
  paste() {
    if (!this.data.busy && !this.data.listening) this.setData({ pasting: !this.data.pasting, notice: "" });
  },
  editScript(e: WechatMiniprogram.Input) {
    this.setData({ script: e.detail.value });
  },
  async place() {
    const texts = textLines(this.data.script);
    if (!texts.length) return error(new Error("请先粘贴台词，每行一句"));
    if (!(await this.mayReplace())) return;
    this.setData({ pasting: false, script: "" });
    this.show(spread(texts, this.data.seconds), 0);
  },
  add() {
    if (this.data.busy || this.data.listening) return;
    try {
      const { lines, active } = insertLine(this.data.lines, this.data.at, this.data.seconds);
      this.setData({ pasting: false, notice: "" });
      this.show(lines, this.data.at, active, active);
    } catch (e) {
      error(e);
    }
  },
  selectLine(e: Tap | WechatMiniprogram.CustomEvent<{ index: number }>) {
    const i = Number(e.currentTarget.dataset.index ?? (e.detail as { index?: number }).index);
    const line = this.data.lines[i], { at } = this.data;
    // The picture goes to the line, unless it is there already.
    if (line) this.show(this.data.lines, at >= line.start && at < line.end ? at : line.start, i, this.data.focus);
  },
  editLine(e: WechatMiniprogram.Input) {
    const i = Number(e.currentTarget.dataset.index), text = e.detail.value.replace(/[\r\n]+/g, " ");
    this.show(this.data.lines.map((l: Line, k: number) => (k === i ? { ...l, text } : l)), this.data.at, i, this.data.focus);
  },
  // An edge a tenth earlier or later, or at the picture now shown.
  edge(e: Tap) {
    const { index, side, step } = e.currentTarget.dataset, { lines, at, seconds, busy } = this.data;
    const line = lines[index];
    if (!line || busy) return;
    const field = side === "end" ? "end" : "start";
    const now = field === "end" && seconds - at < 0.2 ? seconds : at; // the slider's last stop is the end
    const moved = moveEdge(lines, index, field, step ? line[field] + Number(step) : now, seconds);
    this.show(moved, at, index);
  },
  removeLine(e: Tap) {
    if (!this.data.busy) this.show(this.data.lines.filter((_: Line, i: number) => i !== Number(e.currentTarget.dataset.index)), this.data.at);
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
