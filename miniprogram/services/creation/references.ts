import { editorAsset } from "../../utils/editor-assets";
import { cancelled, chooseReferenceFile, error, upload } from "../../utils/api";
import type { Model, Row, Asset } from "../../services/types";

// API upload and request ceilings; model-specific limits can only narrow them.
const maxAssets = 20,
  maxFileMB = 50;
const labels: Record<string, string> = {
  image: "图片",
  video: "视频",
  audio: "音频",
};
// A video model takes references only through 全能参考 here (no 图生视频
// or 首尾帧): one without it is text-to-video only, and types switched off
// for 全能参考 cannot be added.
const omni = (model: Model) => !(model.modes || []).length || (model.modes || []).includes("omni_ref");
export function referenceSettings(model: Model) {
  const video = model.kind === "video",
    off = model.settings?.omniReferences || {};
  const types = video && !omni(model) ? [] : (model.referenceTypes || []).filter((t) => !video || off[t] !== false);
  return {
    allowImage: types.includes("image"),
    allowVideo: types.includes("video"),
    allowAudio: types.includes("audio"),
    maxReferences: !types.length
      ? 0
      : model.kind === "image"
        ? Math.min(
            maxAssets,
            model.referenceRules?.i2i?.image?.maxCount ||
              model.settings?.maxRefImages ||
              maxAssets,
          )
        : maxAssets,
  };
}

export function creationMode(model: Model, assets: Row<Asset>[]): string {
  const modes = model.modes || [];
  if (model.kind === "image")
    return assets.length
      ? "i2i"
      : modes.includes("t2i") || !modes.length
        ? "t2i"
        : modes[0];
  // Video: text only is 文生视频; any image, video or audio is 全能参考.
  if (!assets.length)
    return modes.includes("t2v") || !modes.length ? "t2v" : modes[0];
  return "omni_ref";
}

// What a model takes of one type in a mode (the 后台 settings, narrowed by
// the model's own rules): how many, how large, how long a video.
function typeLimits(model: Model, mode: string, type: string) {
  const settings = model.settings || {}, rule = model.referenceRules?.[mode]?.[type];
  const prefix = mode === "omni_ref" ? "omniRef" : mode;
  const configured = model.kind === "image" ? settings.maxRefImages : settings.refLimits?.[prefix + "." + type + "Count"];
  const configuredMB = model.kind === "image" ? settings.maxRefImageSizeMB : settings.refLimits?.[prefix + "." + type + "SizeMB"];
  const intrinsic = mode === "i2v" ? 1 : mode === "keyframe" ? 2 : maxAssets;
  return {
    count: Math.min(intrinsic, rule?.maxCount ?? (configured || maxAssets)),
    sizeMB: Math.min(maxFileMB, rule?.maxSizeMB ?? (configuredMB || maxFileMB)),
    seconds: type === "video" ? rule?.maxSeconds || 0 : 0,
  };
}

// How long the reference videos may run together (0: no limit): 火山方舟
// Seedance's own (arkvideo.CheckReferences) and the 后台「参考视频总时长」
// (core.ReferenceVideoTotalError), the shorter of the two.
function videoTotal(model: Model, mode: string) {
  const s = model.settings || {};
  const ark = model.key?.startsWith("arkvideo:") ? model.referenceRules?.[mode]?.video?.maxSeconds || 0 : 0;
  const set = s.referenceVideoTotalEnabled && (s.referenceVideoTotalSeconds || 0) >= 1 ? s.referenceVideoTotalSeconds || 0 : 0;
  return ark && set ? Math.min(ark, set) : ark || set;
}
const videoSeconds = (assets: Row<Asset>[]) => assets.filter((a) => a.data.type.startsWith("video/")).reduce((n, a) => n + (a.data.duration || 0), 0);

// What more of each type the model takes beside the references it has (for
// 从我的作品选择: how many still, how large, how long; for videos also the
// seconds left of a total), as one more would be checked.
export type Room = { count: number; limit: number; sizeMB: number; seconds: number; total: number; left: number }; // count: still, of limit
export function referenceRoom(model: Model, assets: Row<Asset>[], type: "image" | "video"): Room {
  const more = [...assets, { id: "new", data: { type: type + "/pending", size: 0 } } as Row<Asset>];
  const mode = creationMode(model, more), limits = typeLimits(model, mode, type);
  const have = assets.filter((a) => a.data.type.startsWith(type + "/")).length;
  const total = type === "video" ? videoTotal(model, mode) : 0;
  const left = total ? Math.max(0, Math.round((total - videoSeconds(assets)) * 10) / 10) : 0; // the 0.1 s allowed is the picker's
  return { ...limits, limit: limits.count, count: Math.max(0, limits.count - have), total, left };
}

export function referenceError(
  model: Model,
  assets: Row<Asset>[],
  submitting = false,
): string {
  const settings = model.settings || {};
  if (assets.length > maxAssets) return `最多添加 ${maxAssets} 个参考素材`;
  const counts: Record<string, number> = {};
  for (const asset of assets) {
    const type = asset.data.type.split("/")[0];
    if (model.kind === "image" && type !== "image")
      return "图片创作只支持参考图片，请移除视频或音频";
    if (!(model.referenceTypes || []).includes(type))
      return `此模型不支持参考${labels[type] || "素材"}，请移除或更换模型`;
    counts[type] = (counts[type] || 0) + 1;
  }
  const mode = creationMode(model, assets);
  const prefix = mode === "omni_ref" ? "omniRef" : mode;
  if ((model.modes || []).length && !(model.modes || []).includes(mode))
    return "此模型不支持当前素材组合，请移除素材或更换模型";
  if (
    submitting &&
    ((mode === "keyframe" && counts.image !== 2) ||
      (mode === "i2v" && counts.image !== 1) ||
      (["i2i", "omni_ref"].includes(mode) && !assets.length))
  )
    return mode === "keyframe"
      ? "请添加首帧和尾帧两张图片"
      : "请先添加模型要求的参考素材";
  for (const type of Object.keys(counts)) {
    const rule = model.referenceRules?.[mode]?.[type];
    if (submitting && rule?.minCount && counts[type] < rule.minCount)
      return `此模型至少需要 ${rule.minCount} 个参考${labels[type]}`;
    const { count: countLimit, sizeMB: sizeLimit } = typeLimits(model, mode, type);
    if (counts[type] > countLimit)
      return countLimit ? `此模型最多支持 ${countLimit} 个参考${labels[type]}` : `此模型不支持参考${labels[type]}，请移除或更换模型`;
    if (
      model.kind === "video" &&
      prefix === "omniRef" &&
      settings.omniReferences?.[type] === false
    )
      return `此模型未开启全能参考${labels[type]}`;
    if (
      assets.some(
        (a) =>
          a.data.type.startsWith(type + "/") &&
          a.data.size > sizeLimit * 1024 * 1024,
      )
    )
      return `参考${labels[type]}不能超过 ${sizeLimit} MB`;
    // A longer reference video is refused on submit (the same rule, worded alike).
    const seconds = type === "video" ? rule?.maxSeconds || 0 : 0;
    const videos = assets.filter((a) => a.data.type.startsWith("video/"));
    const long = seconds ? videos.findIndex((a) => (a.data.duration || 0) > seconds) : -1;
    if (long >= 0)
      return `参考视频${long + 1} 时长 ${Math.ceil((videos[long].data.duration || 0) * 10) / 10} 秒，${model.name} 最长只能参考 ${seconds} 秒，请剪短后再提交`;
    // Too short a clip fails at the model after being priced (refused on submit too).
    const least = type === "video" ? rule?.minSeconds || 0 : 0;
    const short = least ? videos.findIndex((a) => a.data.duration !== undefined && a.data.duration > 0 && a.data.duration < least - 0.05) : -1;
    if (short >= 0)
      return `参考视频${short + 1} 只有 ${Math.floor((videos[short].data.duration || 0) * 10) / 10} 秒，至少需要 ${least} 秒，请换一段更长的视频`;
    // 火山方舟 Seedance counts the videos together (arkvideo.CheckReferences).
    if (seconds && model.key?.startsWith("arkvideo:") && videos.reduce((n, a) => n + (a.data.duration || 0), 0) > seconds + 0.1)
      return `${model.name} 的参考视频总时长不能超过 ${seconds} 秒`;
    const set = type === "video" && settings.referenceVideoTotalEnabled ? settings.referenceVideoTotalSeconds || 0 : 0;
    const sum = videos.reduce((n, a) => n + (a.data.duration || 0), 0);
    if (set >= 1 && sum > set + 0.1) return `参考视频合计 ${Math.ceil(sum * 10) / 10} 秒，超过此模型的 ${set} 秒上限`;
    if (type === "audio") {
      // 火山方舟 Seedance 2.0 takes audio only beside a picture or video (on submit: one may come next).
      if (submitting && rule?.withOthers && !counts.image && !counts.video) return `${model.name} 参考音频时需同时引用图片或视频`;
      const problem = audioLengthError(model.name, rule, assets);
      if (problem) return problem;
    }
  }
  return "";
}

import type { ReferenceEditor as Editor } from "../../pages/create/editor-types";
export function selectedModel(page: Editor) {
  return page.data.availableModels.find((m) => m.id === page.data.model);
}

export async function addReference(page: Editor, kind: string) {
  if (
    page.data.uploading ||
    page.data.restoring ||
    page.data.busy ||
    page.data.modelsLoading ||
    page.data.modelError
  )
    return;
  const model = selectedModel(page);
  if (!model || !(model.referenceTypes || []).includes(kind)) {
    error(new Error("当前模型不支持此参考素材"));
    return;
  }
  const revision = page.assetRevision;
  page.setData({ uploading: true });
  try {
    const candidate = {
      id: "new",
      data: { type: kind + "/pending", size: 0 },
    } as Row<Asset>;
    let problem = referenceError(model, [...page.data.assets, candidate]);
    if (problem) throw new Error(problem);
    page.setData({ assetsOpen: false });
    const file = await chooseReferenceFile(kind as "image" | "video" | "audio");
    if (revision !== page.assetRevision) return;
    candidate.data.size = file.size;
    // A video longer than the model takes is refused before it uploads.
    if ("duration" in file && file.duration) candidate.data.duration = file.duration;
    const beforeUpload = selectedModel(page);
    // Returning from the system picker can refresh config concurrently; do not discard the selection merely for loading.
    if (!beforeUpload || page.data.modelError)
      throw new Error("模型配置已更新，请重新选择模型");
    problem = referenceError(beforeUpload, [...page.data.assets, candidate]);
    if (problem) throw new Error(problem);
    const row = await upload(file.path);
    if (revision !== page.assetRevision) return;
    const current = selectedModel(page);
    if (!current) throw new Error("模型配置已更新，请重新选择模型");
    problem = referenceError(current, [...page.data.assets, row]);
    if (problem) throw new Error(problem);
    page.setData({
      assets: [...page.data.assets, editorAsset(row)],
    });
    page.refreshParameters?.();
  } catch (e) {
    if (revision === page.assetRevision && !cancelled(e)) error(e);
  } finally {
    if (revision === page.assetRevision) page.setData({ uploading: false });
  }
}

// Reference audio (the server's audioLengthsError, worded alike): each at
// least minSeconds and at most maxSeconds, all together at most maxSeconds
// (0.3 s more: an MP3 measures a little longer than it sounds).
// Audio whose length is not known yet (before it uploads) passes.
export function audioLengthError(name: string, rule: { maxSeconds?: number; minSeconds?: number } | undefined, assets: Row<Asset>[]) {
  const max = rule?.maxSeconds || 0, least = rule?.minSeconds || 0;
  const lengths = assets.filter((a) => a.data.type.startsWith("audio/")).map((a) => a.data.duration || 0);
  const round = (n: number) => Math.ceil(n * 10) / 10;
  for (let i = 0; i < lengths.length; i++) {
    if (lengths[i] && least && lengths[i] < least) return `参考音频${i + 1} 只有 ${Math.floor(lengths[i] * 10) / 10} 秒，${name} 的参考音频至少 ${least} 秒`;
    if (lengths[i] && max && lengths[i] > max + 0.3) return `参考音频${i + 1} 时长 ${round(lengths[i])} 秒，${name} 最长只能参考 ${max} 秒，请剪短后再提交`;
  }
  const total = lengths.reduce((n, d) => n + d, 0);
  if (max && total > max + 0.3) return `参考音频总时长 ${round(total)} 秒，${name} 的参考音频加起来不能超过 ${max} 秒`;
  return "";
}

// How long a new recording may be: what the model takes in all, less the
// audio already added; and its shortest.
export function audioRoom(model: Model, assets: Row<Asset>[]) {
  const rule = model.referenceRules?.omni_ref?.audio;
  const used = assets.filter((a) => a.data.type.startsWith("audio/")).reduce((n, a) => n + (a.data.duration || 0), 0);
  return { max: Math.floor(Math.max(0, (rule?.maxSeconds || 15) - used)), min: rule?.minSeconds || 2 };
}
