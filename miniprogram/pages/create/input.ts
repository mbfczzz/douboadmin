import type { Input, Model } from "../../services/types";
import type { EstimateInput } from "../../services/estimate";
import type { creationData } from "./state";
import { creationMode } from "../../services/creation/references";

// The mode the submission will use (creationInput), so 火山方舟 prices
// pictures and reference videos in the estimate as the confirmation does.
export function pricingInput(data: typeof creationData): EstimateInput {
  const chosen = (data.availableModels || []).find((m) => m.id === data.model); // not every caller lists models
  return {
    ...(chosen && data.kind === "video" ? { mode: creationMode(chosen, data.assets) } : {}),
    kind: data.kind,
    model: data.model,
    resolution: data.resolution,
    quality: data.quality,
    ratio: data.ratio,
    duration: data.kind === "video" ? data.duration : 0,
    ...(data.assets.length ? { assets: data.assets.map((asset) => asset.id) } : {}),
  };
}
export function creationInput(data: typeof creationData, model: Model): Input {
  return {
    ...pricingInput(data),
    ...(data.sessionId ? { sessionId: data.sessionId } : {}),
    prompt: data.prompt,
    mode: creationMode(model, data.assets),
    assets: data.assets.map((asset) => asset.id),
    ...(data.feature ? { feature: data.feature } : {}),
  };
}
