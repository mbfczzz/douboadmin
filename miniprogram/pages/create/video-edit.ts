import { request } from "../../utils/api";
import { modelChoices, defaultPromptChars, editSizes } from "../../services/creation/models";
import { referenceSettings, referenceError } from "../../services/creation/references";
import type { EditOptions } from "../../services/hot-import";
import type { Model } from "../../services/types";
import type { creationData } from "./state";
import { isRecast, recastWays } from "../../services/recast";

type Data = typeof creationData;
type ModePage = {
  data: Data;
  setData(value: Record<string, unknown>): void;
  loadModels(): Promise<void>;
};

export const modes = {
  mode(this: ModePage, e: WechatMiniprogram.TouchEvent) {
    const d = this.data;
    if (d.uploading || d.restoring || d.busy || d.optimizing) return;
    const tab = e.currentTarget.dataset.kind, recast = tab === "recast"; // 复刻模式 edits an original too
    const manualEdit = recast || tab === "video_edit";
    const kind = manualEdit ? "video" : tab;
    if (kind === d.kind && manualEdit === d.manualEdit && recast === d.recast) return;
    this.setData({
      kind,
      manualEdit,
      recast,
      sessionId: "",
      agentReference: false,
      maxPromptChars: defaultPromptChars(kind),
      showModels: false,
      resolution: "",
      ratio: kind === "image" ? "1:1" : "9:16",
      ...(manualEdit || d.manualEdit ? { availableModels: [], model: "", durationChosen: false } : {}),
    });
    void this.loadModels();
  },
  // 复刻模式: how the chosen model is to work (物体替换 / 动作迁移).
  chooseWay(this: ModePage, e: WechatMiniprogram.TouchEvent) {
    if (!this.data.busy && !this.data.modelsLoading) this.setData({ recastWay: e.currentTarget.dataset.value });
  },
};

export function original(assets: Data["assets"]) {
  const videos = assets.filter((a) => a.data.type.startsWith("video/"));
  if (videos.length > 1 || assets.some((a) => a.data.type.startsWith("audio/")))
    throw new Error("编辑模式只支持一段原视频和参考图片");
  if (videos.length && videos[0].data.type !== "video/mp4") throw new Error("请使用 MP4 原视频");
  return videos[0];
}

// The models of 编辑模式, or of 复刻模式 (recast: the 原片复刻 models alone).
export async function editors(models: Model[], assets: Data["assets"], recast = false) {
  const video = original(assets);
  const options =
    video && (await request<EditOptions>("/agent/edit-options/" + encodeURIComponent(video.id)));
  const images = assets.filter((a) => a.data.type.startsWith("image/"));
  const result = [];
  for (const m of modelChoices(models, "video", "video_edit")) {
    if (!referenceSettings(m).allowVideo || isRecast(m) !== recast) continue;
    if (assets.length && referenceError(m, assets)) continue;
    const resolutions = editSizes(m, options);
    const max = options?.imageSizeMB?.[m.id];
    if (
      options &&
      (!(m.id in options.models) ||
        images.length > options.models[m.id] ||
        !m.durations?.includes(options.seconds) ||
        (options.resolutions?.[m.id] && !resolutions.length) ||
        (max && images.some((a) => a.data.size > max * 1024 * 1024)))
    )
      continue;
    // The counter shows what the server will take, not the 20000 of other videos.
    const own = m.settings?.maxPromptChars, taken = options?.promptLimits?.[m.id];
    result.push({
      ...m,
      settings: taken ? { ...m.settings, maxPromptChars: Math.min(own || taken, taken) } : m.settings,
      recastModes: recastWays(m, options?.recastModes),
      resolutions,
      durations: options ? [options.seconds] : [],
      ratios: [],
      referenceTypes: (m.referenceTypes || []).filter((t) => t !== "audio"),
    });
  }
  return result;
}
