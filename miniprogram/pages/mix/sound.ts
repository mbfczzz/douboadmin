import { cancelled, chooseReferenceFile, enterPage, error, openTask, request, submitInput, upload } from "../../utils/api";
import type { Asset, Job, Row } from "../../services/types";
import { chooseSource, pickWorks } from "../../utils/work-picker";
import { editorAsset } from "../../utils/editor-assets";
import { playVideo } from "../../utils/play-video";
import { recognize, tier } from "./subtitle-data";
import { settings, soundInput } from "./sound-data";
import type { RoleLine } from "./sound-data";
import type { MixConfig } from "./state";

type Event = WechatMiniprogram.CustomEvent<{ value: string }>;
type Tap = WechatMiniprogram.TouchEvent;
type Options = { action?: string; asset?: string; job?: string };
type Advice = { text: string; start: number; volume: number; hint: string };

Page({
  data: {
    source: null as Row<Asset> | null, config: null as MixConfig | null,
    title: "视频声音", loading: true, loadError: "", busy: false, processing: "",
    model: 0, voices: [] as string[], voice: 0, lines: [] as RoleLine[], language: 0,
    script: "", translation: "", description: "", musicName: "", music: "", stem: "vocal",
    volume: 20, start: 0, keep: true, action: "", duration: 0, last: 0, suggestion: "",
    voiceMode: false, musicMode: false, modelNames: [] as string[],
  },
  sourceOptions: {} as Options,
  visible: true,
  destroyed: false,
  revision: 0,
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
    if (this.data.processing === "识别中" || this.data.processing === "分析中") this.cancelPlan();
  },
  onUnload() {
    this.destroyed = true;
    this.revision++;
  },
  async load() {
    const run = ++this.revision;
    this.setData({ loading: true, loadError: "" });
    try {
      const { job, asset, action } = this.sourceOptions;
      const config = await request<MixConfig>("/mix/config", "GET", undefined, undefined, false);
      const saved = job ? (await request<Job>("/jobs/" + encodeURIComponent(job))).input : undefined;
      if (this.revision !== run) return;
      const draft = settings(config, saved?.mix?.sound?.action || action || "", saved);
      this.setData({ config, ...draft });
      const id = saved?.assets[0] || asset;
      if (!id) return;
      const file = await request<Row<Asset>>("/assets/" + encodeURIComponent(id));
      if (run === this.revision) this.useFile(file);
    } catch (e) {
      if (run === this.revision) this.setData({ loadError: (e as Error).message || "加载失败" });
    } finally {
      if (run === this.revision) this.setData({ loading: false });
    }
  },
  useFile(file: Row<Asset>) {
    tier(this.data.config!, file);
    const duration = file.data.duration!;
    this.setData({ source: editorAsset(file), duration: Math.round(duration * 100) / 100,
      last: Math.max(0, Math.ceil(duration * 10) - 1), loadError: "" });
  },
  async pick(e: Tap) {
    if (this.data.processing || this.data.busy || this.data.loading) return;
    this.setData({ processing: "添加中" });
    try {
      if (e.currentTarget.dataset.kind === "audio") {
        const file = await chooseReferenceFile("audio");
        if (this.destroyed) return;
        const row = await upload(file.path);
        if (!this.destroyed) this.setData({ music: "asset:" + row.id, musicName: row.data.name || "已上传音频" });
        return;
      }
      const from = await chooseSource("视频");
      if (!from || this.destroyed) return;
      const row = from === "works" ? (await pickWorks(this, ["video"], 1))[0] : await upload((await chooseReferenceFile("video")).path);
      if (!row || this.destroyed || row.id === this.data.source?.id) return;
      this.useFile(row);
      this.setData({ start: 0, suggestion: "", script: "", translation: "", lines: this.data.lines.map((l: RoleLine) => ({ ...l, text: "" })) });
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ processing: "" });
    }
  },
  play() {
    if (this.data.source) playVideo(this, this.data.source.data.url, "原视频");
  },
  change(e: Event) {
    if (this.data.busy || this.data.processing) return;
    const { field, index } = e.currentTarget.dataset;
    const value = e.detail.value, n = Number(value);
    switch (field) {
      case "model": {
        const voices = this.data.config?.voiceModels?.[n].voices;
        if (!voices?.length) return;
        const lines = this.data.lines.map((l: RoleLine, i: number) => ({ ...l, voice: i % voices.length }));
        this.setData({ model: n, voices, lines, voice: 0 });
        break;
      }
      case "line": this.setData({ [`lines[${index}].text`]: value }); break;
      case "role": this.setData({ [`lines[${index}].voice`]: n }); break;
      case "voice": this.setData({ voice: n }); break;
      case "language": this.setData({ language: n, translation: "" }); break;
      case "script": this.setData({ script: value, translation: "" }); break;
      case "translation": this.setData({ translation: value }); break;
      case "description": this.setData({ description: value, suggestion: "" }); break;
      case "volume": this.setData({ volume: n }); break;
      case "start": this.setData({ start: n / 10 }); break;
      case "keep": this.setData({ keep: !!value }); break;
    }
  },
  stem(e: Tap) {
    if (!this.data.busy) this.setData({ stem: e.currentTarget.dataset.stem });
  },
  line(e: Tap) {
    if (this.data.busy || this.data.processing) return;
    const { lines, voices, config } = this.data;
    const i = e.currentTarget.dataset.index;
    if (i != null && lines.length > 2) this.setData({ lines: lines.filter((_: RoleLine, k: number) => k !== Number(i)) });
    if (i == null && lines.length < (config?.maxDialogueLines || 6)) {
      this.setData({ lines: [...lines, { text: "", voice: lines.length % voices.length }] });
    }
  },
  cancelPlan() {
    this.revision++;
    this.setData({ processing: "" });
  },
  async plan(e: Tap) {
    const { source, action, script, language, config, description } = this.data;
    if (!source || this.data.processing || this.data.busy) return;
    const read = e.currentTarget.dataset.read;
    const run = ++this.revision;
    const active = () => !this.destroyed && this.visible && this.revision === run && this.data.source?.id === source.id;
    this.setData({ processing: read ? "识别中" : "分析中" });
    try {
      if (read) {
        const lines = await recognize(source.id, active);
        if (!active()) return;
        if (!lines.length) throw new Error("未识别到人声，可以手动填写台词");
        this.setData({ script: lines.map((l) => l.text).join("\n"), translation: "" });
        return;
      }
      const result = await request<Advice>("/mix/sound-plan", "POST", {
        action, assetId: source.id, text: action === "translate" ? script : description,
        language: config?.soundLanguages?.[language],
      });
      if (!active()) return;
      if (action === "translate") this.setData({ translation: result.text });
      else this.setData({ start: result.start, volume: result.volume, suggestion: result.hint });
    } catch (e) {
      if (active() && !cancelled(e)) error(e);
    } finally {
      if (active()) this.setData({ processing: "" });
    }
  },
  async generate() {
    if (!this.data.source || this.data.busy || this.data.processing) return;
    try {
      const input = soundInput(this.data);
      this.setData({ busy: true });
      const job = await submitInput(input, "sound");
      if (this.visible && !this.destroyed) openTask(job.id, this);
    } catch (err) {
      if (!this.destroyed && !cancelled(err)) error(err);
    } finally {
      if (!this.destroyed) this.setData({ busy: false });
    }
  },
});
