import { subtitleText } from "../../services/video-subtitles";
import { request } from "../../utils/api";
import { modelChoices, defaultPromptChars } from "../../services/creation/models";
import { referenceSettings, referenceError } from "../../services/creation/references";
import type { EditOptions } from "../../services/hot-import";
import type { Model } from "../../services/types";
import type { creationData } from "./state";

type Data = typeof creationData;
type ModePage = {
  data: Data;
  setData(value: Record<string, unknown>): void;
  loadModels(): Promise<void>;
};

export const modes = {
  toggleCaptions(this: ModePage, e: WechatMiniprogram.CustomEvent<{ value: boolean }>) {
    const d = this.data;
    if (d.busy || d.optimizing || d.scriptBusy || !d.prompt.trim()) return;
    const prompt = subtitleText(d.prompt, e.detail.value);
    this.setData({ prompt, removeCaptions: e.detail.value, hasPrompt: !!prompt.trim() });
  },
  mode(this: ModePage, e: WechatMiniprogram.TouchEvent) {
    const d = this.data;
    if (d.uploading || d.restoring || d.busy || d.optimizing) return;
    const manualEdit = e.currentTarget.dataset.kind === "video_edit";
    const kind = manualEdit ? "video" : e.currentTarget.dataset.kind;
    if (kind === d.kind && manualEdit === d.manualEdit) return;
    this.setData({
      kind,
      manualEdit,
      ...(kind === "image" && d.removeCaptions
        ? { removeCaptions: false, prompt: subtitleText(d.prompt, false) }
        : {}),
      sessionId: "",
      maxPromptChars: defaultPromptChars(kind),
      showModels: false,
      resolution: "",
      ratio: kind === "image" ? "1:1" : "9:16",
      ...(manualEdit || d.manualEdit ? { availableModels: [], model: "", durationChosen: false } : {}),
    });
    void this.loadModels();
  },
};

export function original(assets: Data["assets"]) {
  const videos = assets.filter((a) => a.data.type.startsWith("video/"));
  if (videos.length > 1 || assets.some((a) => a.data.type.startsWith("audio/")))
    throw new Error("编辑模式只支持一段原视频和参考图片");
  if (videos.length && videos[0].data.type !== "video/mp4") throw new Error("请使用 MP4 原视频");
  return videos[0];
}

export async function editors(models: Model[], assets: Data["assets"]) {
  const video = original(assets);
  const options =
    video && (await request<EditOptions>("/agent/edit-options/" + encodeURIComponent(video.id)));
  const images = assets.filter((a) => a.data.type.startsWith("image/"));
  const result = [];
  for (const m of modelChoices(models, "video", "video_edit")) {
    if (!m.settings?.remakeVideoEditEnabled || !referenceSettings(m).allowVideo) continue;
    if (assets.length && referenceError(m, assets)) continue;
    const allowed = options?.resolutions?.[m.id];
    const resolutions = allowed
      ? m.resolutions.filter((r) => allowed.some((a) => a.toLowerCase() === r.toLowerCase()))
      : m.resolutions;
    const max = options?.imageSizeMB?.[m.id];
    if (
      options &&
      (!(m.id in options.models) ||
        images.length > options.models[m.id] ||
        !m.durations?.includes(options.seconds) ||
        (allowed && !resolutions.length) ||
        (max && images.some((a) => a.data.size > max * 1024 * 1024)))
    )
      continue;
    result.push({
      ...m,
      resolutions,
      durations: options ? [options.seconds] : [],
      ratios: [],
      referenceTypes: (m.referenceTypes || []).filter((t) => t !== "audio"),
    });
  }
  return result;
}
