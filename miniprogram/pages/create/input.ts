import { original } from "./video-edit";
import type { Input, Model } from "../../services/types";
import type { EstimateInput } from "../../services/estimate";
import type { creationData } from "./state";
import { creationMode } from "../../services/creation/references";
import { chosenWay, sentWay } from "../../services/recast";

// The mode the submission will use (creationInput), so 火山方舟 prices
// pictures and reference videos in the estimate as the confirmation does.
export function pricingInput(data: typeof creationData): EstimateInput {
  const chosen = (data.availableModels || []).find((m) => m.id === data.model); // not every caller lists models
  const video = data.manualEdit && original(data.assets);
  const ids = data.assets.map((asset) => asset.id);
  return {
    ...(data.manualEdit
      ? { mode: "video_edit" }
      : chosen && data.kind === "video"
        ? { mode: creationMode(chosen, data.assets) }
        : {}),
    kind: data.kind,
    model: data.model,
    resolution: data.resolution,
    quality: data.quality,
    ratio: data.manualEdit ? "" : data.ratio,
    duration: data.kind === "video" ? data.duration : 0,
    ...(data.assets.length
      ? { assets: video ? [video.id, ...ids.filter((id) => id !== video.id)] : ids }
      : {}),
  };
}
export function creationInput(data: typeof creationData, model: Model): Input {
  if (data.manualEdit) {
    if (!original(data.assets)) throw new Error("请先添加一段 MP4 原视频");
    const input = pricingInput(data);
    const origin = data.sessionId ? { sessionId: data.sessionId } : { feature: "video_edit" };
    return { ...input, ...origin, assets: input.assets!, prompt: data.prompt, ...(data.recast ? sentWay(model, chosenWay(model, data.recastWay)) : {}) };
  }
  return {
    ...pricingInput(data),
    ...(data.sessionId ? { sessionId: data.sessionId } : {}),
    prompt: data.prompt,
    mode: creationMode(model, data.assets),
    assets: data.assets.map((asset) => asset.id),
    ...(data.feature ? { feature: data.feature } : {}),
  };
}
