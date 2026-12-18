import { remakeBrief, remakeOriginal } from "../../services/hot-import";
import type { EditOptions } from "../../services/hot-import";
import { modelChoices, modelSettings, nearestRatio } from "../../services/creation/models";
import { referenceError, creationMode, referenceSettings } from "../../services/creation/references";
import { longestVideo } from "../../services/model-names";
import { clipSeconds } from "../../services/reference-clip";
import { chosenSwaps } from "./swap";
import { savedModel } from "../../utils/model-pick";
import type { SwapRow } from "./swap";
import type { Job, Row, Asset, Model, Config } from "../../services/types";

export type AssetView = ReturnType<typeof import("./assets").assetViews>[number];
export type Shape = { width: number; height: number };
export type Settings = { ratio?: string; resolution?: string; duration?: number; quality?: string; method?: string };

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
export const remakeModels = (config: Config, edit = false) => modelChoices(config.models, "video", edit ? "video_edit" : "remake")
  .filter(m => (!edit || m.settings?.remakeVideoEditEnabled === true) && // as the server: on only when set
    !referenceError(m, [ORIGINAL], true)).sort(byKeeping);

export function remakeChoices(config: Config, job: Job, swapRows: SwapRow[], pictureAssets: AssetView[],
  chosen: string, wasEditing: boolean, prefs: Settings, options?: EditOptions) {
  const { swaps, pictures } = pictureSwaps(swapRows, pictureAssets);
  const edit = prefs.method === "video_edit";
  const models = remakeModels(config, edit);
  const seconds = options?.seconds || 0;
  const duration = edit ? seconds : job.input.duration || 0;
  const references = [
    { id: job.resultAssetId!, data: { type: "video/mp4", size: 0, duration } } as Row<Asset>,
    ...pictures.map((id) => pictureAssets.find((a) => a.id === id) || ({ id, data: { type: "image/jpeg", size: 0 } } as Row<Asset>)),
  ] as Row<Asset>[];
  const list = models.filter(m => {
    if (duration > clipSeconds(m) || referenceError(m, references, true)) return false;
    if (!edit) return true;
    if (!config.remakeVideoEdit || !options || seconds <= 0) return false;
    const res = options.resolutions?.[m.id];
    const mb = options.imageSizeMB?.[m.id];
    return !m.key?.startsWith("arkvideo:") && (options.models[m.id] ?? -1) >= pictures.length &&
      m.durations?.includes(seconds) && (!res || m.resolutions.some(r => res.includes(r))) &&
      (!mb || !references.some(a => a.data.size > mb * 1024 * 1024));
  });
  const keep = edit === wasEditing && list.find(m => m.id === chosen);
  const model = keep || savedModel(edit ? "remake-edit" : "remake", list);
  return { swaps, pictures, references, list, model, edit, seconds };
}

export function prepareRemake(job: Job, choice: ReturnType<typeof remakeChoices>,
  prefs: Settings, shape?: Shape, options?: EditOptions) {
  const { swaps, pictures, references, model, edit, seconds: editSeconds } = choice;
  if (!model) throw new Error("请选择可用的复刻模型");
  const original = remakeOriginal(job);
  const available = options?.resolutions?.[model.id];
  const resolutions = available && model.resolutions.filter(r => available.includes(r));
  const settings = modelSettings(edit && resolutions ? { ...model, resolutions } : model, {
    resolution: prefs.resolution || "", quality: prefs.quality, ratio: prefs.ratio || nearestRatio(model.ratios, shape),
    duration: edit ? editSeconds : prefs.duration || Math.round(original.duration) || 5, assets: references,
  });
  if (settings.parameterError) throw new Error(settings.parameterError);
  const seconds = settings.duration || Math.min(longestVideo() || 120, Math.round(original.duration) || 5);
  const limit = Math.min(settings.maxPromptChars, 20000, edit ? options?.promptLimits?.[model.id] || 20000 : 20000);
  const mode = edit ? "video_edit" : creationMode(model, references);
  const binding = JSON.stringify([job.id, job.resultAssetId, mode, seconds, pictures, swaps]);
  const key = JSON.stringify([binding, model.id, limit]);
  return {
    key, binding, model, original, settings, seconds, limit, pictures, swaps, mode, edit,
    brief: async () => {
      const result = await remakeBrief(job.id, seconds, limit, pictures.length, swaps, pictures, edit);
      if (!!result?.edit !== edit) throw new Error("复刻方式已变化，请重新打开任务");
      return result;
    },
  };
}

export type RemakePlan = ReturnType<typeof prepareRemake>;

// 视频编辑 is offered only where the admin turned it on and a model does it.
export const canEdit = (config?: Config) => !!config?.remakeVideoEdit && remakeModels(config, true).length > 0;

export function methodSpec(edit: boolean, editable = true) {
  const labels = editable || edit ? ["视频编辑", "参考复刻"] : ["参考复刻"];
  const index = editable && !edit ? 1 : 0;
  const values = editable || edit ? ["video_edit", "omni_ref"] : ["omni_ref"];
  return { key: "method", label: "复刻方式", values, labels, index, text: labels[index], value: values[index], suffix: "" };
}

export function remakeSpecs(plan: RemakePlan, shape?: Shape, editable = true) {
  const s = plan.settings;
  const ratio = shape?.width && shape.height ? nearestRatio(s.ratios, shape) : s.ratio;
  const specs = [
    { key: "duration", label: "时长", values: plan.edit ? [plan.seconds] : s.durations, value: s.duration, suffix: "秒" },
    { key: "ratio", label: "比例", values: plan.edit ? ["原片比例"] : s.ratios, value: plan.edit ? "原片比例" : ratio, suffix: "" },
    { key: "resolution", label: "清晰度", values: s.resolutions, value: s.resolution, suffix: "" },
    { key: "quality", label: "画质", values: s.qualities, value: s.quality, suffix: "" },
  ].filter((r) => r.values.length && r.value).map((r) => {
    const labels = r.values.map((v) => (r.key === "quality" ? s.qualityNames[String(v)] : String(v)) + r.suffix);
    const index = r.values.findIndex((v) => v === r.value);
    return { ...r, labels, index, text: labels[index] };
  });
  return [methodSpec(plan.edit, editable), ...specs];
}
