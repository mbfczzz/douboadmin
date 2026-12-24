import { cancelled, error, request } from "../../utils/api";
import type { Asset, Input, Row } from "../../services/types";
import { sourceHandlers, sourceState, loadSource, pickVideo, submitEdit } from "./source";
import { editorAsset } from "../../utils/editor-assets";
import { tier } from "./subtitle-data";
import { clamp, defaultBox, frameSize, modesOf, region, removalInput, resizeBox } from "./removal-data";
import type { Box, Frame, Mode } from "./removal-data";

type Tap = WechatMiniprogram.TouchEvent;
type Slider = WechatMiniprogram.CustomEvent<{ value: number }>;

Page({
  data: {
    ...sourceState,
    picking: "", fetching: false, frameError: "",
    frameWidth: 0, frameHeight: 0, image: "", comparing: false,
    ticks: 1, at: 0, duration: 0, box: defaultBox, partial: false, start: 0, end: 1,
    mode: "patch" as Mode, modes: [] as ReturnType<typeof modesOf>, hasTrack: false,
  },
  ...sourceHandlers,
  original: "",
  repaired: "",
  ratio: 0,
  drag: undefined as { x: number; y: number; box: Box } | undefined,
  onHide() {
    this.visible = false;
    this.drag = undefined;
  },
  onResize() {
    if (this.ratio) this.setData(frameSize(this.ratio));
  },
  onUnload() {
    this.destroyed = true;
    this.revision++;
    this.original = this.repaired = "";
  },
  load() {
    return loadSource(this, "removeSubtitles", config => this.setData({ config }), (file, saved) => this.setSource(file, saved));
  },
  // What was found by itself and is done over is done by hand now.
  setSource(file: Row<Asset>, saved?: Input) {
    const config = this.data.config!;
    tier(config, file);
    const seconds = file.data.duration!, ticks = Math.ceil(seconds * 10);
    const duration = Math.round(seconds * 100) / 100;
    const area = saved?.mix?.removeSubtitles;
    const box = area && !area.trackOnly ? { x: area.x, y: area.y, width: area.width, height: area.height } : defaultBox;
    const start = area && !area.trackOnly ? Math.round(area.start * 10) || 0 : 0;
    const end = area && !area.trackOnly ? Math.round(area.end * 10) || ticks : ticks;
    this.ratio = 0;
    this.setData({
      source: editorAsset(file), duration, ticks, start, end, partial: start > 0 || end < ticks,
      box, image: "", loadError: "", hasTrack: !!area?.trackOnly, modes: modesOf(config, !!area?.trackOnly),
      mode: area?.trackOnly ? "track" : config.post?.erase && !saved ? "auto" : "patch",
    });
    void this.readFrame(Math.min(start + 10, Math.floor((start + end) / 2)), false, !saved);
  },
  async pick() {
    const d = this.data;
    if (d.busy || d.loading || d.picking) return;
    try {
      const row = await pickVideo(this, (picking) => this.setData({ picking }));
      if (row && !this.destroyed && row.id !== this.data.source?.id) this.setSource(row);
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ picking: "" });
    }
  },
  async readFrame(at: number, compare = false, auto = false) {
    const d = this.data, asked = d.mode;
    if (!d.source || d.busy) return;
    const run = ++this.revision;
    if (!compare) {
      this.original = this.repaired = "";
      this.setData({ at, image: "", comparing: false });
    }
    this.setData({ fetching: true, frameError: "" });
    try {
      const frame = await request<Frame>("/mix/subtitle-frame", "POST", {
        assetId: d.source.id, at: at / 10, ...(compare ? { box: region(d) } : {}),
      });
      if (this.revision !== run) return;
      if (!frame.image || !(frame.width > 0 && frame.height > 0)) throw new Error("没有读取到画面");
      if (compare) this.repaired = frame.image;
      else this.original = frame.image;
      this.ratio = frame.width / frame.height;
      const { mode, config } = this.data;
      this.setData({ image: frame.image, comparing: compare, ...frameSize(this.ratio),
        hasTrack: frame.hasTrack, modes: modesOf(config!, frame.hasTrack),
        mode: frame.hasTrack && auto && mode === asked ? "track" : mode === "track" && !frame.hasTrack ? "patch" : mode });
    } catch (e) {
      if (run !== this.revision) return;
      if (compare) error(e);
      else this.setData({ frameError: (e as Error).message || "取帧失败，请重试" });
    } finally {
      if (run === this.revision) this.setData({ fetching: false });
    }
  },
  retryFrame() {
    void this.readFrame(this.data.at);
  },
  compare() {
    const d = this.data;
    if (d.fetching || !this.original || d.mode !== "patch" || d.busy) return;
    if (!this.repaired) return this.readFrame(d.at, true);
    this.setData({ image: d.comparing ? this.original : this.repaired, comparing: !d.comparing });
  },
  change(e: Slider) {
    const d = this.data, field = e.currentTarget.dataset.field, n = e.detail.value;
    if (d.fetching || d.busy) return;
    if (field === "at") return this.readFrame(n);
    if (field === "width" || field === "height") {
      const box = resizeBox(d.box, field === "width" ? n : d.box.width, field === "height" ? n : d.box.height);
      this.repaired = "";
      this.setData({ box, image: this.original, comparing: false });
    }
    if (field === "start" || field === "end") {
      const start = field === "start" ? Math.min(n, d.end - 1) : d.start;
      const end = field === "end" ? Math.max(n, d.start + 1) : d.end;
      this.setData({ start, end });
      if (d.at < start || d.at >= end) void this.readFrame(start);
    }
  },
  toggleTime(e: WechatMiniprogram.CustomEvent<{ value: boolean }>) {
    if (this.data.fetching || this.data.busy) return;
    this.setData({ partial: e.detail.value, start: 0, end: this.data.ticks });
  },
  select(e: Tap) {
    if (this.data.busy) return;
    const { mode } = e.currentTarget.dataset, { at, start, end, partial, fetching } = this.data;
    const repairing = fetching && !!this.original; // a preview no longer asked for
    if (repairing) this.revision++;
    this.setData({ mode, image: this.original, comparing: false, fetching: fetching && !repairing });
    if (mode === "patch" && partial && (at < start || at >= end)) void this.readFrame(start);
  },
  begin(e: Tap) {
    const t = e.touches[0];
    if (!t || this.data.fetching || this.data.busy || this.data.comparing || this.data.mode !== "patch") return;
    this.drag = { x: t.pageX, y: t.pageY, box: this.data.box };
  },
  move(e: Tap) {
    const t = e.touches[0], drag = this.drag, d = this.data;
    if (!t || !drag || d.fetching || d.busy || d.comparing) return;
    const x = clamp(drag.box.x + (t.pageX - drag.x) * 100 / d.frameWidth, 0, 100 - drag.box.width);
    const y = clamp(drag.box.y + (t.pageY - drag.y) * 100 / d.frameHeight, 0, 100 - drag.box.height);
    if (x === d.box.x && y === d.box.y) return;
    this.repaired = "";
    this.setData({ box: { ...drag.box, x, y } });
  },
  finish() {
    this.drag = undefined;
  },
  async generate() {
    const d = this.data;
    if (d.busy || d.picking || (d.mode !== "auto" && (d.fetching || !this.original))) return;
    await submitEdit(this, "remove-subtitles", () => removalInput(this.data));
  },
});
