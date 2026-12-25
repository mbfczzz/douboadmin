import type { Model } from "./types";
import { isEditor } from "./creation/models";

// 复刻模式: a video edited by a 原片复刻 model (the relay's video-recast
// cards). To the server it is an edit (mode video_edit) sent with a way
// (recastMode); here it is a way of its own beside 编辑模式, and those models
// are listed under it alone. A server from before it names no such model.
export const RECAST_WAYS: Record<string, string> = { object_swap: "物体替换", motion_transfer: "动作迁移", creative_recast: "创意改写" };
export const RECAST_SLOW = "复刻模型生成较慢，一般要等十几到四十分钟";

// Which list a model is in is what /config says of it, everywhere the same.
export const isRecast = (m: Pick<Model, "recastModes">) => !!m.recastModes?.length;
// 复刻模式 shows while one of them is on (the admin's 复刻模式 switch: an editor).
export const recastOn = (models: Model[]) => models.some((m) => m.kind === "video" && isRecast(m) && isEditor(m));
// Its ways: as the server lists them for the video at hand (edit options), if read.
export const recastWays = (m: Pick<Model, "id" | "recastModes">, ways?: Record<string, string[]>) => ways?.[m.id] || m.recastModes || [];
// The way shown as chosen and sent from 创作: the one picked, else the model's first (utils/recast.wxs).
export const chosenWay = (m: Pick<Model, "id" | "recastModes">, picked?: string) =>
  picked && recastWays(m).includes(picked) ? picked : recastWays(m)[0] || "";
// The way a job is sent with: the one asked for, when the model has it (else the server chooses).
export const sentWay = (m: Pick<Model, "id" | "recastModes">, asked?: string, ways?: Record<string, string[]>) =>
  asked && recastWays(m, ways).includes(asked) ? { recastMode: asked } : {};
