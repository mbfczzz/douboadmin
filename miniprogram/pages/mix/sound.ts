import { cancelled, chooseReferenceFile, error, request, upload } from "../../utils/api";
import type { Asset, Row } from "../../services/types";
import { sourceHandlers, sourceState, loadSource, pickVideo, submitEdit } from "./source";
import { editorAsset } from "../../utils/editor-assets";
import { choose } from "../../services/choice";
import { recognize, tier } from "./subtitle-data";
import { languageAt, languagesOf, settings, soundCost, soundInput, watchable } from "./sound-data";
import type { RoleLine } from "./sound-data";

type Event = WechatMiniprogram.CustomEvent<{ value: string }>;
type Tap = WechatMiniprogram.TouchEvent;
type Advice = { text: string; start: number; volume: number; hint: string };

Page({
  data: {
    ...sourceState,
    title: "视频声音", processing: "", planning: false,
    model: 0, voices: [] as string[], voice: 0, lines: [] as RoleLine[], language: 0, languages: [] as string[],
    script: "", translation: "", description: "", musicName: "", music: "", stem: "vocal",
    volume: 20, start: 0, marks: [] as { start: number; end: number }[], keep: true, action: "", duration: 0, suggestion: "",
    voiceMode: false, musicMode: false, canMake: false, made: false, full: false, short: false, cost: "", modelNames: [] as string[],
  },
  ...sourceHandlers,
  onHide() {
    this.visible = false;
    if (this.data.planning) this.cancelPlan();
  },
  onUnload() {
    this.destroyed = true;
    this.revision++;
  },
  load() {
    return loadSource(this, "sound", (config, saved) => {
      const action = saved?.mix?.sound?.action || this.sourceOptions.action || "";
      this.setData({ config, ...settings(config, action, saved, !!this.sourceOptions.own) });
    }, file => this.useFile(file));
  },
  useFile(file: Row<Asset>) {
    tier(this.data.config!, file);
    // One AI cannot take whole is done line by line, or by the plain way.
    const duration = file.data.duration!, { musicMode, canMake, short: was } = this.data, short = !musicMode && !watchable(file);
    this.setData({ source: editorAsset(file), short, duration: Math.round(duration * 100) / 100, loadError: "" });
    if (canMake && short !== was) this.by(!short, false);
    else this.price();
  },
  // What was written is not replaced, or left behind, without asking.
  async sure(question: string, yes: string) {
    const answer = await choose(question, [{ key: "yes", title: yes, icon: "refresh" }, { key: "no", title: "保留现在的", icon: "check" }]);
    return answer === "yes" && !this.destroyed;
  },
  async pick(e: Tap) {
    const audio = e.currentTarget.dataset.kind === "audio", d = this.data;
    if (d.processing && !d.planning || d.busy || d.loading) return;
    const written = !audio && !!(d.script.trim() || d.translation.trim() || d.lines.some((l: RoleLine) => l.text.trim()));
    if (written && !(await this.sure("换视频会清空已写的台词", "更换视频"))) return;
    if (this.data.planning) this.cancelPlan(); // asked about the one before
    if (this.data.processing || this.data.busy) return;
    const say = (processing: string) => this.setData({ processing });
    try {
      if (audio) {
        say("正在添加…");
        const file = await chooseReferenceFile("audio");
        if (this.destroyed) return;
        const row = await upload(file.path);
        if (!this.destroyed) this.setData({ music: "asset:" + row.id, musicName: row.data.name || "已上传音频" });
        return;
      }
      const row = await pickVideo(this, say);
      if (!row || this.destroyed || row.id === this.data.source?.id) return;
      tier(this.data.config!, row); // one that cannot be taken leaves what was written
      this.setData({ start: 0, suggestion: "", script: "", translation: "", lines: this.data.lines.map((l: RoleLine) => ({ ...l, text: "" })) });
      this.useFile(row);
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ processing: "" });
    }
  },
  change(e: Event) {
    if (this.data.busy) return;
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
      case "script": this.setData({ script: value }); break; // a 译文 proofread by hand stays until another is asked for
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
    const made = !!e.currentTarget.dataset.made, full = !!e.currentTarget.dataset.full;
    if (this.data.busy || made === this.data.made && full === this.data.full) return;
    if (this.data.planning) this.cancelPlan(); // asked for the way now left
    this.by(made, full);
  },
  // Made by AI (full: along the whole video), or from one's own words or audio.
  by(made: boolean, full: boolean) {
    const { config, action, languages: had, language } = this.data;
    const languages = config ? languagesOf(config, action, made) : [];
    this.setData({ made, full, suggestion: "", languages, language: languageAt(languages, had[language]) });
    this.price();
  },
  line(e: Tap) {
    if (this.data.busy) return;
    const { lines, voices, config } = this.data;
    const i = e.currentTarget.dataset.index;
    if (i != null && lines.length > 2) this.setData({ lines: lines.filter((_: RoleLine, k: number) => k !== Number(i)) });
    if (i == null && lines.length < (config?.maxDialogueLines || 6)) {
      this.setData({ lines: [...lines, { text: "", voice: lines.length % voices.length }] });
    }
  },
  cancelPlan() {
    this.revision++;
    this.setData({ planning: false, processing: "" });
  },
  async plan(e: Tap) {
    const { source, action, script, language, config, description } = this.data;
    if (!source || this.data.processing || this.data.busy) return;
    const { read, draft } = e.currentTarget.dataset; // draft: AI writes the sound's description
    const had = read ? script : draft ? description : action === "translate" ? this.data.translation : "";
    if (had.trim() && !(await this.sure(`替换现在的${read ? "台词" : draft ? "描述" : "译文"}？`, "替换"))) return;
    if (this.data.processing || this.data.busy || this.data.source?.id !== source.id) return;
    const run = ++this.revision;
    const active = () => !this.destroyed && this.visible && this.revision === run && this.data.source?.id === source.id;
    this.setData({ planning: true, processing: read ? "正在识别…" : "正在分析…" });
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
      if (active()) this.setData({ planning: false, processing: "" });
    }
  },
  async generate() {
    if (!this.data.source || this.data.busy || this.data.processing) return;
    await submitEdit(this, "sound", () => soundInput(this.data));
  },
});
