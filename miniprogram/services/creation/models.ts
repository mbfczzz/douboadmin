import type { Model, Row, Asset } from "../../services/types";
import type { EditOptions } from "../hot-import";
import { media } from "../../services/media";
import { referenceSettings, creationMode } from "./references";

import type { ModelChoice } from "../../pages/create/editor-types";

// A dual-enabled model belongs to the edit list, even if this clip is too long.
export const isEditor = (m: Model) => !!m.settings?.remakeVideoEditEnabled && !m.key?.startsWith("arkvideo:");

export function modelChoices(models: Model[], kind: string, feature = ""): ModelChoice[] {
  const remake = feature === "remake" || feature === "video_edit";
  const choices = models
    .filter((model) =>
      model.kind === kind &&
      (kind !== "video" || feature === "video_edit" || model.modes?.length !== 1 || model.modes[0] !== "video_edit") &&
      (feature !== "video_edit" || isEditor(model)) &&
      (feature !== "remake" || !isEditor(model) && model.settings?.remakeReferenceEnabled !== false && referenceSettings(model).allowVideo) &&
      (kind === "chat" || !/^(ark|deepseek):/.test(model.key || "")),
    )
    .map((model) => ({
      ...model,
      preferred: remake && !!model.settings?.remakePreferred,
      // Reuse reference validation only in the edit picker. Submission still requires video_edit.
      ...(feature === "video_edit" && model.modes?.includes("video_edit") && !model.modes.includes("omni_ref")
        ? { modes: [...model.modes, "omni_ref"] } : {}),
      icon: model.icon && !/^(https?:|\/)/i.test(model.icon) ? model.icon : "",
      label: model.name,
      description: model.settings?.description || "",
      estimate: model.settings?.estSeconds
        ? "约 " + model.settings.estSeconds + " 秒"
        : "",
      iconURL:
        model.icon &&
        (/^https?:\/\//i.test(model.icon) || /^\/(?!\/)/.test(model.icon))
          ? media(model.icon)
          : "",
      badges: (model.settings?.badges || []).map((b, i) => ({
        ...b,
        id: String(i),
      })),
    }));
  return remake ? choices.sort((a, b) => +b.preferred - +a.preferred) : choices;
}

// Used before the server's limit is known (core.DefaultPromptChars: 20000 for image, video and chat).
export const defaultPromptChars = (_kind: string) => 20000;
// The ratio nearest a shape (9:16 when unknown): a landscape original is not
// cropped to portrait, nor a 3:4 plan made 16:9.
export function nearestRatio(ratios: string[], shape?: { width: number; height: number }) {
  const fixed = ratios.filter((r) => /^\d+:\d+$/.test(r));
  if (!fixed.length) return "9:16";
  const want = shape?.width && shape.height ? shape.width / shape.height : 9 / 16;
  const gap = (r: string) => {
    const [w, h] = r.split(":").map(Number);
    // A tie (3:4 between 1:1 and 9:16) keeps the orientation.
    return Math.abs(Math.log(w / h / want)) + (Math.sign(w - h) === Math.sign(want - 1) ? 0 : 1e-6);
  };
  return fixed.reduce((best, r) => (gap(r) < gap(best) ? r : best));
}
// A ratio the model lacks becomes its nearest, else its first.
function closeRatio(ratios: string[], ratio: string) {
  const [width, height] = ratio.split(":").map(Number);
  const near = width && height ? nearestRatio(ratios, { width, height }) : "";
  return ratios.includes(near) ? near : ratios[0] || "";
}

const matching = (values: string[], value = "") => values.find((v) => v.toLowerCase() === value.toLowerCase());
const highest = (values: string[], order: string[]) => order.map((key) => matching(values, key)).find(Boolean) || values[0] || "";

// The create editor's settings for a model: the length the user set (the
// slider, a draft, the prompt's, a case's) is kept, else the model's default.
export function editorSettings(model: ModelChoice, data: Parameters<typeof modelSettings>[1] & { durationChosen?: boolean; manualEdit?: boolean }) {
  const settings = modelSettings(model, { ...data, duration: data.durationChosen ? data.duration : 0 });
  if (data.manualEdit) settings.allowVideo = !data.assets?.some(a => a.data.type.startsWith("video/"));
  return settings;
}

export function modelSettings(
  model: ModelChoice,
  current: {
    model?: string;
    resolutionChosen?: boolean;
    qualityChosen?: boolean;
    resolution: string;
    ratio: string;
    duration?: number;
    quality?: string;
    prompt?: string;
    assets?: Row<Asset>[];
  },
) {
  // Up to 120 s (server core.MaxVideoSeconds), as the model offers.
  const durations = [...new Set(model.durations || [])].filter((n) => Number.isInteger(n) && n >= 1 && n <= 120).sort((a, b) => a - b);
  // No length asked for (0): a 按次 model starts at its longest (a longer
  // video costs no more), any other at its shortest. An unsupported length
  // (a draft, a remade video) takes the closest one.
  const wanted = current.duration || (model.perRequest ? durations[durations.length - 1] || 0 : 0);
  const duration = durations.includes(wanted)
    ? wanted
    : durations.reduce((best, n) => (Math.abs(n - wanted) < Math.abs(best - wanted) ? n : best), durations[0] || 0);
  const qualities = model.qualities || [];
  const chosenQuality = matching(qualities, current.quality);
  const keepQuality = !model.settings?.hideQuality && !!chosenQuality &&
    (model.kind !== "image" || (current.model === model.id && current.qualityChosen));
  const prompt = current.prompt || model.settings?.defaultPrompt || "";
  return {
    prompt,
    hasPrompt: !!prompt.trim(),
    maxPromptChars: model.settings?.maxPromptChars || defaultPromptChars(model.kind),
    ...referenceSettings(model),
    durations,
    duration,
    durationIndex: Math.max(0, durations.indexOf(duration)),
    qualities: model.settings?.hideQuality ? [] : qualities,
    qualityNames: qualities.reduce<Record<string, string>>((names, value) => {
      names[value] = ({ low: "低", medium: "中", high: "高" } as Record<string, string>)[value.toLowerCase()] || value;
      return names;
    }, {}),
    qualityChosen: !!keepQuality && model.kind === "image",
    quality: keepQuality
      ? chosenQuality || ""
      : model.kind === "image" ? highest(qualities, ["high", "medium", "low"]) : qualities[0] || "",
    model: model.id,
    modelName: model.label,
    ...resolutionSettings(model, current),
    ratios: model.ratios,
    ratio: model.ratios.includes(current.ratio) ? current.ratio : closeRatio(model.ratios, current.ratio),
  };
}

export function resolutionSettings(
  model: Model,
  current: { model?: string; resolutionChosen?: boolean; resolution: string; assets?: Row<Asset>[] },
) {
  const restricted =
    model.resolutionByMode?.[creationMode(model, current.assets || [])];
  const resolutions =
    restricted === undefined
      ? model.resolutions
      : restricted.filter(
          (v) => !model.resolutions.length || model.resolutions.includes(v),
        );
  const chosen = matching(resolutions, current.resolution);
  const keep = !model.settings?.hideResolution && !!chosen &&
    (model.kind !== "image" || (current.model === model.id && current.resolutionChosen));
  return {
    resolutionChosen: !!keep && model.kind === "image",
    resolutions: model.settings?.hideResolution ? [] : resolutions,
    resolution: keep
      ? chosen || ""
      : model.kind === "image" ? highest(resolutions, ["4k", "2k", "1k"]) : resolutions[0] || "",
    parameterError:
      restricted !== undefined && !resolutions.length
        ? "当前素材对应的生成方式没有可用分辨率，请调整素材或更换模型"
        : "",
  };
}

// Shown when the chosen kind has no model to offer.
export const NO_MODELS = {
  model: "",
  modelName: "暂无可用模型",
  availableModels: [],
  resolutions: [],
  ratios: [],
  durations: [],
  qualities: [],
  allowImage: false,
  allowVideo: false,
  allowAudio: false,
  maxReferences: 0,
  parameterError: "",
  modelError: "当前类型暂无可用模型",
};

// A model's resolutions an edit may use: those the server lists for the video at hand.
export function editSizes(m: Model, options?: EditOptions) {
  const allowed = options?.resolutions?.[m.id]?.map((r) => r.toLowerCase());
  return allowed ? m.resolutions.filter((r) => allowed.includes(r.toLowerCase())) : m.resolutions;
}
