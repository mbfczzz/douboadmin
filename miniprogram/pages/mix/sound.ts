import { cancelled, chooseReferenceFile, error, request, upload } from "../../utils/api";
import type { Asset, Row } from "../../services/types";
import { sourceHandlers, sourceState, loadSource, pickVideo, submitEdit } from "./source";
import { editorAsset } from "../../utils/editor-assets";
import { recognize, tier } from "./subtitle-data";
import { languagesOf, settings, soundCost, soundInput } from "./sound-data";
import type { RoleLine } from "./sound-data";

type Event = WechatMiniprogram.CustomEvent<{ value: string }>;
type Tap = WechatMiniprogram.TouchEvent;
type Advice = { text: string; start: number; volume: number; hint: string };

Page({
  data: {
    ...sourceState,
    title: "视频声音", processing: "",
    model: 0, voices: [] as string[], voice: 0, lines: [] as RoleLine[], language: 0, languages: [] as string[],
    script: "", translation: "", description: "", musicName: "", music: "", stem: "vocal",
    volume: 20, start: 0, marks: [] as { start: number; end: number }[], keep: true, action: "", duration: 0, suggestion: "",
    voiceMode: false, musicMode: false, canMake: false, made: false, full: false, cost: "", modelNames: [] as string[],
  },
  ...sourceHandlers,
  onHide() {
    this.visible = false;
    if (this.data.processing === "识别中" || this.data.processing === "分析中") this.cancelPlan();
  },
  onUnload() {
    this.destroyed = true;
    this.revision++;
  },
  load() {
    return loadSource(this, "sound", (config, saved) => {
      const action = saved?.mix?.sound?.action || this.sourceOptions.action || "";
      this.setData({ config, ...settings(config, action, saved) });
    }, file => this.useFile(file));
  },
  useFile(file: Row<Asset>) {
    tier(this.data.config!, file);
    const duration = file.data.duration!;
    this.setData({ source: editorAsset(file), duration: Math.round(duration * 100) / 100, loadError: "" });
    this.price();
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
      const row = await pickVideo(this);
      if (!row || this.destroyed || row.id === this.data.source?.id) return;
      this.useFile(row);
      this.setData({ start: 0, suggestion: "", script: "", translation: "", lines: this.data.lines.map((l: RoleLine) => ({ ...l, text: "" })) });
      this.price();
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ processing: "" });
    }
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
      case "keep": this.setData({ keep: !!value }); break;
    }
  },
  scrub(e: WechatMiniprogram.CustomEvent<{ at: number }>) {
    if (this.data.busy || this.data.processing) return;
    this.setData({ start: e.detail.at });
    this.price();
  },
  // What it costs, and the stretch of the video it sounds over: music to the end, an effect as long as it may last.
  price() {
    const { start, duration, action, config, made } = this.data;
    const last = action === "music" ? duration : Math.min(duration, start + (made && config?.soundModel?.effectSeconds || 1));
    this.setData({ cost: soundCost(this.data), marks: [{ start, end: last }] });
  },
  stem(e: Tap) {
    if (!this.data.busy) this.setData({ stem: e.currentTarget.dataset.stem });
  },
  source(e: Tap) {
    const { made, full } = e.currentTarget.dataset;
    const { busy, processing, config, action, language } = this.data;
    if (busy || processing || !config) return;
    const languages = languagesOf(config, action, !!made);
    this.setData({ made: !!made, full: !!full, suggestion: "", languages, language: language < languages.length ? language : 0 });
    this.price();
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
    const { read, draft } = e.currentTarget.dataset; // draft: AI writes the sound's description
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
        action: draft || action, assetId: source.id, text: action === "translate" ? script : description,
        language: config?.soundLanguages?.[language],
      });
      if (!active()) return;
      if (draft) this.setData({ description: result.text });
      else if (action === "translate") this.setData({ translation: result.text });
      else this.setData({ start: result.start, volume: result.volume, suggestion: result.hint });
      this.price();
    } catch (e) {
      if (active() && !cancelled(e)) error(e);
    } finally {
      if (active()) this.setData({ processing: "" });
    }
  },
  async generate() {
    if (!this.data.source || this.data.busy || this.data.processing) return;
    await submitEdit(this, "sound", () => soundInput(this.data));
  },
});
