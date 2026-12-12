import { cancelled, chooseReferenceFile, enterPage, error, openTask, request, submitInput, upload } from "../../utils/api";
import type { Asset, Input, Job, Row } from "../../services/types";
import { chooseSource, pickWorks } from "../../utils/work-picker";
import { editorAsset } from "../../utils/editor-assets";
import { playVideo } from "../../utils/play-video";
import type { MixConfig } from "./state";
import { tier } from "./subtitle-data";
import { clamp, defaultBox, frameSize, region, removalInput, resizeBox } from "./removal-data";
import type { Box, Frame } from "./removal-data";

type Options = { asset?: string; job?: string };
type Tap = WechatMiniprogram.TouchEvent;
type Slider = WechatMiniprogram.CustomEvent<{ value: number }>;

Page({
  data: {
    source: null as Row<Asset> | null, config: null as MixConfig | null,
    loading: true, picking: false, fetching: false, busy: false, loadError: "", frameError: "",
    frameWidth: 0, frameHeight: 0, image: "", comparing: false, resolution: "",
    ticks: 1, at: 0, duration: 0, box: defaultBox, partial: false, start: 0, end: 1,
    trackOnly: false, hasTrack: false,
  },
  sourceOptions: {} as Options,
  revision: 0,
  visible: true,
  destroyed: false,
  original: "",
  repaired: "",
  ratio: 0,
  drag: undefined as { x: number; y: number; box: Box } | undefined,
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
  async load() {
    const run = ++this.revision;
    this.setData({ loading: true, loadError: "" });
    try {
      const config = await request<MixConfig>("/mix/config", "GET", undefined, undefined, false);
      if (run !== this.revision) return;
      if (!config.enabled || !config.removeSubtitles || !config.model) throw new Error("视频去字幕暂未开放");
      this.setData({ config, resolution: config.model.resolutions[0] });
      const { job, asset } = this.sourceOptions;
      const saved = job ? (await request<Job>("/jobs/" + encodeURIComponent(job))).input : undefined;
      if (run !== this.revision) return;
      if (saved && !saved.mix?.removeSubtitles) throw new Error("请重新选择原视频");
      const id = saved?.assets[0] || asset;
      if (!id) return;
      const file = await request<Row<Asset>>("/assets/" + encodeURIComponent(id));
      if (run === this.revision) this.setSource(file, saved);
    } catch (e) {
      if (run === this.revision) this.setData({ loadError: (e as Error).message || "读取失败" });
    } finally {
      if (!this.destroyed && (run === this.revision || this.data.source)) this.setData({ loading: false });
    }
  },
  setSource(file: Row<Asset>, saved?: Input) {
    tier(this.data.config!, file);
    const seconds = file.data.duration!, ticks = Math.ceil(seconds * 10);
    const duration = Math.round(seconds * 100) / 100;
    const resolutions = this.data.config!.model!.resolutions;
    const requested = saved?.resolution || this.data.resolution;
    const area = saved?.mix?.removeSubtitles;
    const box = area && !area.trackOnly ? { x: area.x, y: area.y, width: area.width, height: area.height } : defaultBox;
    const start = area && !area.trackOnly ? Math.round(area.start * 10) || 0 : 0;
    const end = area && !area.trackOnly ? Math.round(area.end * 10) || ticks : ticks;
    this.ratio = 0;
    this.setData({
      source: editorAsset(file), duration, ticks, start, end, partial: start > 0 || end < ticks,
      box, image: "", loadError: "", trackOnly: !!area?.trackOnly, hasTrack: false,
      resolution: resolutions.includes(requested) ? requested : resolutions[0],
    });
    void this.readFrame(Math.min(start + 10, Math.floor((start + end) / 2)), false, !area);
  },
  async pick() {
    const d = this.data;
    if (d.busy || d.loading || d.picking || d.fetching) return;
    this.setData({ picking: true });
    try {
      const from = await chooseSource("视频");
      if (!from || this.destroyed) return;
      const row = from === "works" ? (await pickWorks(this, ["video"], 1))[0] : await upload((await chooseReferenceFile("video")).path);
      if (row && !this.destroyed && row.id !== this.data.source?.id) this.setSource(row);
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ picking: false });
    }
  },
  play() {
    if (this.data.source) playVideo(this, this.data.source.data.url, "原视频");
  },
  async readFrame(at: number, compare = false, auto = false) {
    const d = this.data;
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
      this.setData({ image: frame.image, comparing: compare, ...frameSize(this.ratio),
        hasTrack: frame.hasTrack, trackOnly: frame.hasTrack && (auto || d.trackOnly) });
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
    if (d.fetching || !this.original || d.trackOnly || d.busy) return;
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
    if (this.data.fetching || this.data.busy) return;
    const { mode, resolution } = e.currentTarget.dataset;
    if (resolution) this.setData({ resolution });
    if (mode) {
      const { at, start, end, partial } = this.data;
      this.setData({ trackOnly: mode === "track", image: this.original, comparing: false });
      if (mode === "patch" && partial && (at < start || at >= end)) void this.readFrame(start);
    }
  },
  begin(e: Tap) {
    const t = e.touches[0];
    if (!t || this.data.fetching || this.data.busy || this.data.comparing || this.data.trackOnly) return;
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
    if (!this.original || d.busy || d.fetching || d.picking) return;
    try {
      const input = removalInput(d);
      this.setData({ busy: true });
      const job = await submitInput(input, "remove-subtitles");
      if (!this.destroyed && this.visible) openTask(job.id, this);
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ busy: false });
    }
  },
});
