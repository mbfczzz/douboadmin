import { remakeBrief, remakeOriginal } from "../../services/hot-import";
import { modelChoices, modelSettings, nearestRatio } from "../../services/creation/models";
import { referenceError, creationMode, referenceSettings } from "../../services/creation/references";
import { longestVideo } from "../../services/model-names";
import { lengthProblem } from "../../services/reference-clip";
import { chosenSwaps } from "./swap";
import type { SwapRow } from "./swap";
import type { Job, Row, Asset, Model, Config } from "../../services/types";

export type AssetView = ReturnType<typeof import("./assets").assetViews>[number];
export type Shape = { width: number; height: number };
export type Settings = { ratio?: string; resolution?: string; duration?: number; quality?: string };

function pictureSwaps(rows: SwapRow[], assets: AssetView[]) {
  const pictures = assets.filter((a) => a.isImage).map((a) => a.id);
  return rows.length ? chosenSwaps(rows) : { swaps: [], pictures };
}

// The video models that can take the original video (the 生成同款 choices).
const ORIGINAL = { id: "original", data: { type: "video/mp4", size: 0 } } as Row<Asset>;
// Strongest at keeping swapped people and products first: the official
// Seedance models (方舟 direct, "arkvideo:"; their request marks the pictures
// as reference images, where a relay may take one as the opening frame),
// then models that take pictures alongside the original, the most pictures
// first (else the admin's order).
const keepsSwaps = (m: Model) =>
  (m.key?.startsWith("arkvideo:") ? 1000 : 0) + (referenceSettings(m).allowImage ? 100 : 0) + Math.min(m.referenceRules?.omni_ref?.image?.maxCount || 0, 99);
const byKeeping = (a: Model, b: Model) => keepsSwaps(b) - keepsSwaps(a);
export const remakeModels = (config: Config) => modelChoices(config.models, "video").filter((m) => !referenceError(m, [ORIGINAL], true)).sort(byKeeping);

export function prepareRemake(config: Config, job: Job, swapRows: SwapRow[], pictureAssets: AssetView[], chosen: string, prefs: Settings, shape?: Shape) {
  const { swaps, pictures } = pictureSwaps(swapRows, pictureAssets);

  const models = modelChoices(config.models, "video").sort(byKeeping);
  const references = [
    { id: job.resultAssetId!, data: { type: "video/mp4", size: 0 } } as Row<Asset>,
    ...pictures.map((id) => pictureAssets.find((a) => a.id === id) || ({ id, data: { type: "image/jpeg", size: 0 } } as Row<Asset>)),
  ] as Row<Asset>[];
  const picked = models.find((m) => m.id === chosen);
  if (picked && referenceError(picked, references, true)) throw new Error(`${picked.name} 不能同时带上原视频和这些图片，请换个模型或少放几张图`);
  const model = picked || models.find((m) => !referenceError(m, references, true));
  if (!model) throw new Error(pictures.length ? "暂无同时支持原视频和这些图片的模型，请减少图片或联系管理员" : "暂无支持参考视频的模型，无法生成同款");
  const original = remakeOriginal(job);
  const tooLong = lengthProblem(original.duration, model, config.models);
  if (tooLong) throw new Error(tooLong);
  const settings = modelSettings(model, {
    resolution: prefs.resolution || "", quality: prefs.quality, ratio: prefs.ratio || nearestRatio(model.ratios, shape),
    duration: prefs.duration || Math.round(original.duration) || 5, assets: references,
  });
  if (settings.parameterError) throw new Error(settings.parameterError);
  const seconds = settings.duration || Math.min(longestVideo() || 120, Math.round(original.duration) || 5);
  const limit = Math.min(settings.maxPromptChars, 20000);
  const key = JSON.stringify([job.id, job.resultAssetId, seconds, limit, pictures, swaps]);
  return { key, model, original, settings, seconds, limit, pictures, swaps, mode: creationMode(model, references),
    brief: () => remakeBrief(job.id, seconds, limit, pictures.length, swaps, pictures) };
}

export type RemakePlan = ReturnType<typeof prepareRemake>;

export function remakeSpecs(plan: RemakePlan, shape?: Shape) {
  const s = plan.settings;
  const ratio = shape?.width && shape.height ? nearestRatio(s.ratios, shape) : s.ratio;
  return [
    { key: "duration", label: "时长", values: s.durations, value: s.duration, suffix: "秒" },
    { key: "ratio", label: "比例", values: s.ratios, value: ratio, suffix: "" },
    { key: "resolution", label: "清晰度", values: s.resolutions, value: s.resolution, suffix: "" },
    { key: "quality", label: "画质", values: s.qualities, value: s.quality, suffix: "" },
  ].filter((r) => r.values.length && r.value).map((r) => {
    const labels = r.values.map((v) => (r.key === "quality" ? s.qualityNames[String(v)] : String(v)) + r.suffix);
    const index = r.values.findIndex((v) => v === r.value);
    return { ...r, labels, index, text: labels[index] };
  });
}
