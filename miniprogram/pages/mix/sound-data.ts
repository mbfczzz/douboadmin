import type { Asset, Input, Row } from "../../services/types";
import type { MixConfig } from "./state";
import { tier } from "./subtitle-data";

export type RoleLine = { text: string; voice: number };
export const actions = ["redub", "cast", "translate", "music", "effects", "separate"];

export function settings(config: MixConfig, action: string, input?: Input) {
  const skill = config.soundSkills?.find((s) => s.id === "sound-" + action);
  if (!config.enabled || !config.model || !skill || !actions.includes(action)) throw new Error("该声音工具暂未开放");
  const voiceMode = ["redub", "cast", "translate"].includes(action);
  const musicMode = action === "music" || action === "effects";
  const mix = input?.mix, saved = mix?.sound;
  const models = config.voiceModels || [], languages = config.soundLanguages || [];
  const model = Math.max(0, models.findIndex((m) => m.id === mix?.ttsModel));
  const voices = models[model]?.voices || [];
  if (voiceMode && !voices.length) throw new Error("暂无可用的配音音色");
  const text = input?.prompt || "";
  const lines = action === "cast" && saved ? text.split("\n").map((line, i) => ({
    text: line, voice: Math.max(0, voices.indexOf(saved.voices?.[i] || "")),
  })) : [{ text: "", voice: 0 }, { text: "", voice: voices.length > 1 ? 1 : 0 }];
  return {
    title: skill.name, action, voiceMode, musicMode, model, voices, lines,
    modelNames: models.map((m) => m.name),
    voice: Math.max(0, voices.indexOf(saved?.voices?.[0] || "")),
    language: Math.max(0, languages.indexOf(saved?.language || "英语")),
    script: action === "redub" ? text : "", translation: action === "translate" ? text : "",
    stem: saved?.stem || "vocal", keep: mix?.keepOriginalAudio ?? true,
    start: saved?.start || 0, volume: mix ? Math.round(mix.musicVolume * 100) : action === "music" ? 20 : 65,
    music: mix?.music || "", musicName: mix?.music ? "已选原音频" : "",
    description: "", suggestion: "",
  };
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
  if (d.voiceMode) {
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
    if (!prompt || track.voices.some((v) => !v)) throw new Error("请确认台词和音色");
  } else if (d.musicMode) {
    if (!d.music) throw new Error("请先上传要使用的音频");
    if (d.start < 0 || d.start >= (source.data.duration || 0)) throw new Error("声音起点必须在视频内");
    track.start = d.start;
    mix.keepOriginalAudio = d.keep;
    mix.music = d.music;
    mix.musicVolume = d.volume / 100;
    prompt = d.description.trim() || d.title;
  } else {
    track.stem = d.stem;
    prompt = d.stem === "vocal" ? "提取人声" : "提取伴奏";
  }
  if (Array.from(prompt).length > (config.scriptLimit || 1000)) throw new Error("台词太长，请精简后再试");
  return { kind: "mix", model: config.model.id, assets: [source.id], duration: tier(config, source),
    prompt, ratio: "", resolution: config.model.resolutions[0], mix };
}
