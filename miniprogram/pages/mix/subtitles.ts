import { cancelled, error } from "../../utils/api";
import type { Asset, Input, Row } from "../../services/types";
import { sourceHandlers, sourceState, loadSource, pickVideo, submitEdit } from "./source";
import { editorAsset } from "../../utils/editor-assets";
import { choose } from "../../services/choice";
import { navBottom } from "../../utils/nav-metrics";
import { collect } from "../../utils/compat";
import { mixState } from "./state";
import { recognize, restoreSubtitles, savedLines, shownLines, subtitleInput, tier } from "./subtitle-data";
import type { Line } from "./subtitle-lines";
import { insertLine, lineAt, moveEdge, parts, spread, textLines } from "./subtitle-lines";

type Tap = WechatMiniprogram.TouchEvent;

// What the picture shows at a moment: a long line comes a part at a time.
const seenAt = (lines: Line[], at: number) => {
  const line = lines[lineAt(lines, at)], all = line ? parts(line) : [];
  return (all.find((p) => at < p.end) || all[all.length - 1])?.text || "";
};

Page({
  data: {
    ...restoreSubtitles(),
    ...sourceState,
    lines: [] as Line[], active: -1, focus: -1, at: 0, seconds: 0, preview: "", shown: 0,
    pasting: false, script: "", top: 0,
    picking: "", listening: false, notice: "",
    looks: mixState.captionLooks,
    sizes: [{ id: "small", label: "小" }, { id: "normal", label: "中" }, { id: "large", label: "大" }],
    positions: [{ id: "top", label: "上方" }, { id: "middle", label: "居中" }, { id: "bottom", label: "下方" }],
  },
  ...sourceHandlers,
  placed: 0, // when pasted lines were last put on the timeline
  onHide() {
    this.visible = false;
    if (this.data.listening) this.stopRecognition();
  },
  onUnload() {
    this.destroyed = true;
    this.revision++;
  },
  load() {
    this.setData({ top: navBottom() });
    return loadSource(this, "subtitles", (config, saved) => this.setData({ config, ...restoreSubtitles(saved) }),
      (file, saved) => this.useSource(file, saved));
  },
  useSource(file: Row<Asset>, saved?: Input) {
    tier(this.data.config!, file);
    this.stopRecognition(); // of the video before
    const seconds = Math.floor((file.data.duration || 0) * 100) / 100;
    this.setData({ source: editorAsset(file), seconds, notice: "", loadError: "", pasting: false, script: "" });
    const lines = savedLines(saved, seconds);
    this.show(lines, lines[0]?.start || 0);
    if (saved?.mix?.post && !lines.length) void this.listen(); // put on as heard, and still known
  },
  // The lines as they now are, at a moment: what the picture shows then.
  show(lines: Line[], at: number, active = lineAt(lines, at), focus = -1) {
    this.setData({ lines, at, active, focus, preview: seenAt(lines, at),
      shown: lines.filter((l) => l.text.trim()).length });
  },
  async pick() {
    if (this.data.picking || this.data.busy || !this.data.config) return;
    // The lines are of the video there now: another starts without them, which is said first.
    const { shown } = this.data, leave = [{ key: "yes", title: "更换视频", icon: "swap" }, { key: "no", title: "保留现在的", icon: "check" }];
    if (shown && (await choose("换视频会清空现在的 " + shown + " 句字幕", leave)) !== "yes") return;
    if (this.destroyed || this.data.picking || this.data.busy) return;
    try {
      const file = await pickVideo(this, (picking) => this.setData({ picking }));
      if (!file || this.destroyed || file.id === this.data.source?.id) return;
      this.useSource(file);
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ picking: "" });
    }
  },
  scrub(e: WechatMiniprogram.CustomEvent<{ at: number }>) {
    // The chosen line stays chosen while the video is looked through.
    const { at } = e.detail, { lines, active } = this.data;
    this.setData({ at, active: active < 0 ? lineAt(lines, at) : active, focus: -1, preview: seenAt(lines, at) });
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
    if (!id || this.data.listening || this.data.busy || !(await this.mayReplace())) return;
    if (this.data.listening || this.data.busy || this.data.source?.id !== id) return; // while asked
    const run = ++this.revision;
    const active = () => run === this.revision && this.visible && this.data.source?.id === id;
    this.setData({ listening: true, notice: "", pasting: false });
    try {
      const lines = shownLines(await recognize(id, active));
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
    this.show(collect(spread(texts, this.data.seconds), parts), 0);
    this.placed = Date.now();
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
    // The line being typed in is the one that has the keyboard: a line removed above it does not hand the cursor to another.
    const focus = e.type === "focus" ? i : this.data.focus;
    if (line) this.show(this.data.lines, at >= line.start && at < line.end ? at : line.start, i, focus);
  },
  leaveLine(e: Tap) {
    if (this.data.focus === Number(e.currentTarget.dataset.index)) this.setData({ focus: -1 });
  },
  // Only this line's words are set: writing every line back while one is typed in makes the cursor jump.
  editLine(e: WechatMiniprogram.Input) {
    const i = Number(e.currentTarget.dataset.index), text = e.detail.value.replace(/[\r\n]+/g, " ");
    const line = this.data.lines[i];
    if (!line || line.text === text) return;
    const lines = this.data.lines.map((l: Line, k: number) => (k === i ? { ...l, text } : l));
    this.setData({ [`lines[${i}].text`]: text, active: i, preview: seenAt(lines, this.data.at), shown: lines.filter((l: Line) => l.text.trim()).length });
  },
  // An edge a tenth earlier or later. The picture goes with it: where the line now comes on, or the last of it before it goes.
  edge(e: Tap) {
    const { index, side, step } = e.currentTarget.dataset, { lines, seconds, busy } = this.data;
    const line = lines[index];
    if (!line || busy) return;
    const field = side === "end" ? "end" : "start";
    const moved = moveEdge(lines, index, field, line[field] + Number(step), seconds), now = moved[index];
    this.show(moved, field === "start" ? now.start : Math.max(now.start, Math.round((now.end - 0.1) * 10) / 10), index);
  },
  removeLine(e: Tap) {
    if (!this.data.busy) this.show(this.data.lines.filter((_: Line, i: number) => i !== Number(e.currentTarget.dataset.index)), this.data.at);
  },
  choose(e: Tap) {
    const { field, value } = e.currentTarget.dataset;
    if (!this.data.busy && ["size", "style", "position"].includes(field)) this.setData({ [field]: value });
  },
  async generate() {
    if (this.data.busy || this.data.picking || this.data.listening) return;
    if (Date.now() - this.placed < 600) return; // 合成字幕 takes the place of 排到时间轴: a second tap of that finger is not it
    await submitEdit(this, "subtitles", () => subtitleInput(this.data));
  },
});
