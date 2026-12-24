import type { Asset, Input, Row } from "../../services/types";
import type { MixConfig } from "./state";
import { points } from "../../services/business";
import { tier } from "./subtitle-data";

// Asked of AI when nothing is described: 配全片 sees the video.
const watched = "按画面里的动作和环境配上声音", scored = "节奏自然、适合这条视频的纯音乐";
export type RoleLine = { text: string; voice: number };
export const actions = ["redub", "cast", "translate", "music", "effects", "separate"];

// What AI can make for this tool: from words, or by taking the whole video.
const maker = (config: MixConfig, action: string) =>
  action === "music" || action === "effects" ? config.soundModel : config.soundTools?.[action];
export const languagesOf = (config: MixConfig, action: string, made: boolean) =>
  (made && action === "translate" && config.translateLanguages) || config.soundLanguages || [];
// Where a language stands in a list; 英语 for one it does not have.
export const languageAt = (list: string[], name = "") => Math.max(0, list.indexOf(list.includes(name) ? name : "英语"));
// A video AI can be given whole: 4 seconds to 6 minutes, 200 MB at most (server core.SoundVideo).
export function watchable(file?: Row<Asset> | null) {
  const seconds = file?.data.duration || 0;
  return seconds >= 4 && seconds <= 360 && (file?.data.size || 0) <= 200 * 1024 * 1024;
}

// own: to put one's own audio in, which AI is not asked for.
export function settings(config: MixConfig, action: string, input?: Input, own = false) {
  const skill = config.soundSkills?.find((s) => s.id === "sound-" + action);
  if (!config.enabled || !config.model || !skill || !actions.includes(action)) throw new Error("该声音工具暂未开放");
  const voiceMode = ["redub", "cast", "translate"].includes(action);
  const musicMode = action === "music" || action === "effects";
  const offer = maker(config, action), canMake = !!offer;
  const mix = input?.mix, saved = mix?.sound;
  const made = canMake && !own && (!mix || !!mix.soundModel); // AI does it unless one's own audio was chosen
  const models = config.voiceModels || [], languages = languagesOf(config, action, made);
  const model = Math.max(0, models.findIndex((m) => m.id === mix?.ttsModel));
  const voices = models[model]?.voices || [];
  if (voiceMode && !voices.length) throw new Error("暂无可用的配音音色");
  const text = input?.prompt || "";
  const lines = action === "cast" && saved ? text.split("\n").map((line, i) => ({
    text: line, voice: Math.max(0, voices.indexOf(saved.voices?.[i] || "")),
  })) : [{ text: "", voice: 0 }, { text: "", voice: voices.length > 1 ? 1 : 0 }];
  return {
    canMake, made, languages, full: made && action === "effects" && (!mix || !!saved?.full),
    title: skill.name.replace(/^AI /, ""), action, voiceMode, musicMode, model, voices, lines,
    modelNames: models.map((m) => m.name),
    voice: Math.max(0, voices.indexOf(saved?.voices?.[0] || "")),
    language: languageAt(languages, saved?.language),
    script: action === "redub" ? text : "", translation: action === "translate" && !made ? text : "",
    stem: saved?.stem || "vocal", keep: mix?.keepOriginalAudio ?? true,
    start: saved?.start || 0, volume: mix ? Math.round(mix.musicVolume * 100) : action === "music" ? 20 : 65,
    music: mix?.music || "", musicName: mix?.music ? "已选原音频" : "",
    description: musicMode && mix?.soundModel && text !== watched && text !== scored ? text : "", suggestion: "",
  };
}

// The most it costs, as the server holds it (core/sound_price.go): by the
// longest it may last, up to 0.1. Settled on what it did. "": nothing made, or free.
export function soundCost(d: Pick<SoundDraft, "config" | "source" | "action" | "made" | "full" | "start">) {
  const { config, action, made, full, start } = d, length = d.source?.data.duration || 0;
  if (!config || !made || !length) return "";
  const model = config.soundModel, single = action === "effects" && !full, watched = full && watchable(d.source);
  const rate = (watched ? model?.watchRate : maker(config, action)?.rate) || 0;
  const seen = action === "translate" || action === "separate" || watched;
  const seconds = single ? model?.effectSeconds || 0 : seen ? length : Math.min(360, Math.ceil((full ? length : length - start) + 3));
  return rate ? points(Math.ceil(rate * seconds * 10 - 1e-6) * 10) : "";
}

type SoundDraft = ReturnType<typeof settings> & { config: MixConfig | null; source: Row<Asset> | null };

export function soundInput(d: SoundDraft): Input {
  const { config, source, action } = d;
  if (!config?.model || !config.enabled || !source || !actions.includes(action)) throw new Error("请先选择视频");
  const track: NonNullable<NonNullable<Input["mix"]>["sound"]> = { action };
  const mix: NonNullable<Input["mix"]> = {
    style: "sound", sound: track, narration: false, captions: false, keepOriginalAudio: false, musicVolume: 0,
  };
  let prompt = d.title;
  if (d.made) mix.soundModel = maker(config, action)?.id;
  if (d.made && !d.musicMode) {
    if (!watchable(source)) throw new Error("AI 处理的视频要在 4 秒到 6 分钟之间、200 MB 以内");
    if (action === "translate") track.language = d.languages[d.language];
    else track.stem = d.stem;
    prompt = action === "translate" ? "翻译成" + track.language : d.stem === "vocal" ? "提取人声" : "提取伴奏";
  } else if (d.voiceMode) {
    const model = config.voiceModels?.[d.model];
    if (!model) throw new Error("请先选择配音模型");
    mix.ttsModel = model.id;
    if (action === "cast") {
      if (d.lines.length < 2 || d.lines.length > (config.maxDialogueLines || 6) || d.lines.some((line) => !line.text.trim())) {
        throw new Error("请填写每句对白并选择音色");
      }
      prompt = d.lines.map((line) => line.text.trim().replace(/[\r\n]+/g, " ")).join("\n");
      track.voices = d.lines.map((line) => model.voices[line.voice]);
    } else {
      if (action === "translate") track.language = config.soundLanguages?.[d.language];
      prompt = (action === "translate" ? d.translation : d.script).trim();
      track.voices = [model.voices[d.voice]];
    }
    if (!prompt) throw new Error(action === "translate" ? "请先翻译，或直接输入译文" : "请先填写台词");
    if (track.voices.some((v) => !v)) throw new Error("请先选择音色");
  } else if (d.musicMode) {
    const sees = d.made && d.full && watchable(source);
    if (d.made && !sees && action === "effects" && !d.description.trim()) throw new Error("请描述想要的音效");
    if (!d.made && !d.music) throw new Error("请先上传要使用的音频");
    if (d.start < 0 || d.start >= (source.data.duration || 0)) throw new Error("声音起点必须在视频内");
    track.start = d.made && d.full ? 0 : d.start;
    if (d.made && d.full) track.full = true;
    mix.keepOriginalAudio = d.keep;
    if (!d.made) mix.music = d.music;
    mix.musicVolume = d.volume / 100;
    prompt = d.description.trim() || (sees ? watched : d.made ? scored : d.title);
  } else {
    track.stem = d.stem;
    prompt = d.stem === "vocal" ? "提取人声" : "提取伴奏";
  }
  if (Array.from(prompt).length > (config.scriptLimit || 1000)) throw new Error("台词太长，请精简后再试");
  return { kind: "mix", model: config.model.id, assets: [source.id], duration: tier(config, source),
    prompt, ratio: "", resolution: config.model.resolutions[0], mix };
}
