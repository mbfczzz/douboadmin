import { request } from "./request";
import { uid } from "./ids";
import type { Job } from "./types";

// 一键复刻 runs as a task in the queue: the server saves the original without
// watermark into the user's materials and breaks it down (hook, shots,
// selling points). Its task page prepares and edits the description in place.

export type Swap = { name: string; kind: string; look: string; ref: string };
export const REMAKE_SOURCE_KEY = "remake-source";

export type RemakeOriginal = { title: string; text: string; duration: number };

// origin: the Agent project it began in and the request there, kept on the
// task so the remake goes back to that project however it is reopened.
// refs: each label the request could name (项目的 图片N / 视频N) and its
// material, so a later reopening finds them though the numbers moved.
export type Origin = { project?: string; note?: string; pictures?: { id: string; label: string }[]; video?: { id: string; label: string } };
const originBody = (o: Origin = {}) => {
  if (!o.project) return {};
  const refs: Record<string, string> = {};
  for (const m of [...(o.pictures || []), ...(o.video ? [o.video] : [])]) refs[m.label] = m.id;
  return { project: o.project, note: o.note || "", refs };
};

export function startRemake(videoId: string, original: RemakeOriginal, pictures: string[], origin?: Origin) {
  return request<Job>("/hot/videos/" + videoId + "/import", "POST", {
    ...originBody(origin),
    purpose: "remake",
    assets: pictures,
    title: original.title,
    text: original.text.slice(0, 500),
    duration: Math.round(original.duration) || 0,
  }, uid());
}

// 一键复刻 from the user's own uploaded video (instead of a Douyin one): the
// same preparation task, without the download.
export function startUploadRemake(videoAssetId: string, original: { title: string; duration: number }, pictures: string[], origin?: Origin) {
  return request<Job>("/remake/upload", "POST", {
    ...originBody(origin),
    video: videoAssetId,
    assets: pictures,
    title: original.title,
    duration: Math.round(original.duration) || 0,
  }, uid());
}

// The task keeps "一键复刻：title" then the caption in its prompt.
export function remakeOriginal(job: Job): RemakeOriginal {
  const [first, ...rest] = (job.input.prompt || "").split("\n");
  return { title: first.replace(/^一键复刻：/, ""), text: rest.join("\n"), duration: job.input.duration || 0 };
}

// Eligible model IDs map to their maximum number of replacement pictures.
export type EditOptions = {
  seconds: number;
  models: Record<string, number>;
  imageSizeMB?: Record<string, number>;
  resolutions?: Record<string, string[]>;
  promptLimits?: Record<string, number>;
  recastModes?: Record<string, string[]>; // 原片复刻: an edit on such a model needs a picture
};

export function editOptions(job: string) {
  return request<EditOptions>("/remake/" + encodeURIComponent(job) + "/edit-options");
}

export type RemakeBrief = { prompt: string; width?: number; height?: number; edit?: boolean };
// pictures: their asset ids in @图片 order, so the server describes who
// each swapped person is.
export function remakeBrief(job: string, seconds: number, limit: number, images: number, swaps: Swap[], pictures: string[] = [], edit = false) {
  const picture = (s: Swap) => Number(s.ref.replace("@图片", ""));
  const body = { job, seconds, limit, images, pictures, swaps: swaps.map((s) => ({ name: s.name, picture: picture(s) })) };
  return request<RemakeBrief>("/remake/prompt", "POST", edit ? { ...body, edit } : body);
}
