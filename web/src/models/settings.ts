import type { Model } from "../api";
import {
  filterOptions,
  imageQualities,
  imageResolutions,
  parameterRatios,
  videoResolutions,
  maxVideoSeconds,
} from "./parameter-options";

import type { ModelSettings } from "./types";
export type { ModelSettings } from "./types";
export type ModelDraft = Model & { settings: ModelSettings };
export type SettingsProps = {
  model: ModelDraft;
  onChange: (patch: Partial<ModelSettings>) => void;
};
export const modelKinds: Record<string, string> = {
  chat: "文本",
  image: "图片",
  video: "视频",
  audio: "音频",
  "3d": "3D",
  upscale: "超分",
  mix: "混剪",
};
// Where a model comes from: the fixed 火山方舟 Seedance / Seedream rows
// (arkvideo: / arkimage:, never changed by 同步上游), the directly called
// chat models (deepseek: / ark:, listed by 对话模型 settings), or the relay.
export const officialModel = (m: Pick<Model, "key">) =>
  /^ark(video|image):/.test(m.key);
export const acceptsRemake = (m: Model) =>
  m.kind === "video" && m.modes?.includes("omni_ref") &&
  (!m.settings?.modes?.length || m.settings.modes.includes("omni_ref")) &&
  m.referenceTypes?.includes("video") && m.settings?.omniReferences?.video !== false;
// 原片复刻 (复刻模式): the relay's recast cards. They only edit a video, need a
// reference picture with every edit, and the server sends their recast_mode.
export const RECAST_MODES: Record<string, string> = { object_swap: "物体替换", motion_transfer: "动作迁移", creative_recast: "创意改写" };
export const recastModes = (m: Pick<Model, "paramsSchema">): string[] => {
  const modes = m.paramsSchema?.recast_modes; // the relay's own word for what the card takes
  return Array.isArray(modes) ? modes.map(String) : [];
};
// AI混剪, rendered on this server (FFmpeg), also fixed.
export const mixModel = (m: Pick<Model, "key">) => m.key === "local:mix";
export function modelSource(m: Pick<Model, "key">) {
  if (officialModel(m)) return "火山方舟官方直连，不随同步上游变化";
  if (mixModel(m)) return "本站服务器剪辑，不随同步上游变化";
  if (/^(deepseek|ark):/.test(m.key)) return "对话模型直连，按服务接入配置列出";
  return "中转站模型目录；同步上游只新增模型，不改已有模型";
}

// Seed Audio, by its key or the modes the relay lists (core/sound_model.go):
// it makes AI混剪's music and effects, translates and separates.
const soundModes = ["omni_dubbing", "tts", "video_translation", "audio_separation"];
export const soundModel = (m: Pick<Model, "key" | "kind"> & { modes?: string[] | null }) =>
  m.kind === "audio" && !m.key.startsWith("tts-") &&
  (/seed-audio/i.test(m.key) || !!m.modes?.some((v) => soundModes.includes(v)));

export const supportedModel = (m: Model) =>
  ["chat", "image", "video"].includes(m.kind) ||
  soundModel(m) ||
  (m.kind === "audio" && m.key.startsWith("tts-")) ||
  mixModel(m);
export const modeLabels: Record<string, string> = {
  t2i: "文生图",
  i2i: "图生图",
  t2v: "文生视频",
  i2v: "图生视频",
  keyframe: "首尾帧",
  omni_ref: "全能参考",
  video_edit: "视频编辑",
  agentic: "智能视频",
  t2a: "音乐生成",
  sfx: "音效生成",
  omni_dubbing: "全能配音",
  tts: "文本朗读",
  video_translation: "视频翻译",
  audio_separation: "声音分离",
  t2_3d: "3D 生成",
  v_upscale: "视频超分",
};
export const qualityLabels: Record<string, string> = {
  low: "低画质",
  medium: "中画质",
  high: "高画质",
};

export function effectiveModel(m: Model): Model {
  const s = m.settings || {};
  const choose = <T>(all: T[] | null | undefined, selection?: T[]) =>
    selection?.length ? [...selection] : all || [];
  const resolutions = choose(m.resolutions, s.resolutions),
    qualities = choose(m.qualities, s.qualities),
    ratios = choose(m.ratios, s.ratios),
    durations = choose(m.durations, s.durations),
    visual = m.kind === "image" || m.kind === "video";
  return {
    ...m,
    modes: s.modes?.length
      ? (m.modes || []).filter((v) => s.modes!.includes(v))
      : m.modes || [],
    resolutions: visual
      ? filterOptions(
          resolutions,
          m.kind === "video" ? videoResolutions : imageResolutions,
        )
      : resolutions,
    ratios: visual ? filterOptions(ratios, parameterRatios) : ratios,
    qualities:
      m.kind === "image" ? filterOptions(qualities, imageQualities) : qualities,
    durations:
      m.kind === "video"
        ? [...new Set(durations)]
            .filter(
              (v) => Number.isInteger(v) && v >= 1 && v <= maxVideoSeconds,
            )
            .sort((a, b) => a - b)
        : durations,
  };
}

export function modelDraft(m: Model): ModelDraft {
  const e = effectiveModel(m);
  return {
    ...m,
    modes: m.modes || [],
    resolutions: m.resolutions || [],
    ratios: m.ratios || [],
    qualities: m.qualities || [],
    durations: m.durations || [],
    referenceTypes: m.referenceTypes || [],
    settings: {
      ...m.settings,
      ...(acceptsRemake(m) ? { remakeReferenceEnabled: m.settings?.remakeReferenceEnabled ?? true } : {}),
      modes: e.modes,
      resolutions: m.settings?.hideResolution ? [] : e.resolutions,
      ratios: e.ratios,
      qualities: m.settings?.hideQuality ? [] : e.qualities,
      durations: e.durations,
    },
  };
}

// After a version conflict: start from the latest record and re-apply only
// the fields this dialog changed, so other parts edited elsewhere survive.
export function rebaseDraft(
  base: ModelDraft,
  edited: ModelDraft,
  latest: ModelDraft,
): ModelDraft {
  const same = (a: unknown, b: unknown) =>
    JSON.stringify(a) === JSON.stringify(b);
  const out: ModelDraft = { ...latest, settings: { ...latest.settings } };
  const top = out as unknown as Record<string, unknown>,
    settings = out.settings as unknown as Record<string, unknown>;
  for (const [key, value] of Object.entries(edited))
    if (key !== "settings" && !same(value, base[key as keyof ModelDraft]))
      top[key] = value;
  for (const [key, value] of Object.entries(edited.settings))
    if (!same(value, base.settings[key as keyof ModelSettings]))
      settings[key] =
        key === "priceMatrix" || key === "soundPrices" || key === "pricePerRequestByResolution"
          ? mergePriceChanges(base.settings[key], value, latest.settings[key])
          : value;
  if (latest.kind === "video" && !same(base.settings.durations, edited.settings.durations)) {
    // Replay only the toggles. A concurrent removal of a legacy tier is final.
    const before = base.settings.durations || [];
    const chosen = edited.settings.durations || [];
    const merged = new Set(latest.settings.durations);
    for (const n of before) if (!chosen.includes(n)) merged.delete(n);
    for (const n of chosen) if (!before.includes(n)) merged.add(n);
    // Empty means "use upstream defaults". Don't enable those by accident
    // if the two editors removed opposite choices.
    out.settings.durations = merged.size ? [...merged].sort((a, b) => a - b) : latest.settings.durations;
  }
  return out;
}

// Rebase only changed price cells, including explicit zero and cleared cells.
// Other editors' prices and newly added tiers must survive a conflict retry.
function mergePriceChanges(
  base: unknown,
  edited: unknown,
  latest: unknown,
): Record<string, unknown> {
  const object = (v: unknown): Record<string, unknown> =>
    v && typeof v === "object" && !Array.isArray(v)
      ? (v as Record<string, unknown>)
      : {};
  const b = object(base),
    e = object(edited),
    out = { ...object(latest) };
  for (const key of new Set([...Object.keys(b), ...Object.keys(e)])) {
    if (JSON.stringify(b[key]) === JSON.stringify(e[key])) continue;
    if (typeof b[key] === "object" || typeof e[key] === "object")
      out[key] = mergePriceChanges(b[key], e[key], out[key]);
    else if (e[key] === undefined) delete out[key];
    else out[key] = e[key];
  }
  return out;
}
