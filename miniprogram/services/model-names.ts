import type { Model } from "./types";

// The models of the last config read (utils/config-cache writes them): the
// generation confirm names its model from here instead of loading the config
// itself, which would close an import cycle through utils/api. A page that
// generates has always read the config first (its model picker, its price).
let known: Model[] = [];
export const rememberModels = (models?: Model[]) => {
  if (models?.length) known = models;
};
export const knownModels = () => known;
// The longest length the video models make, as configured in 模型管理 (an
// Agent plan or 生成同款 never asks for more); 0 before the config is read.
export const longestVideo = () => known.reduce((max, m) => m.kind === "video" ? Math.max(max, ...(m.durations || [])) : max, 0);
