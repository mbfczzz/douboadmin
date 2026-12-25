import { planChoice, planInput, planPrompt, sentMaterials, projectNames } from "./plan";
import { savedModel } from "../../utils/model-pick";
import { editModels, editInput, noEditWhy } from "./edit-mode";
import type { Edit } from "./edit-mode";
import type { Model, Input, Plan, Row, Asset } from "../../services/types";
import { recastWays, RECAST_SLOW } from "../../services/recast";

// Both paths use the single MP4 actually referenced by this plan.
// Manual selection skips the intent check, never the source checks.
export function autoEditPlan<T extends Plan>(plan: T, request: string, materials: Row<Asset>[], manual = false) {
  if (plan.kind !== "video" || !manual && /参考复刻|参考模式|重拍|重新拍|重新生成|只用文字分镜|(?:不想|不要|不用|无需|别|不)(?:编辑|复刻|换脸|换人|替换|更换)/.test(request)) return;
  const intent = /复刻|同款|编辑.{0,8}(?:视频|原片)|视频编辑|换脸|换人|替换|更换|换成|换为|换掉/;
  const sent = sentMaterials(planPrompt(plan), materials);
  const videos = sent.assets.filter(a => a.data.type.startsWith("video/"));
  if (sent.missing.length || videos.length !== 1 || videos[0].data.type !== "video/mp4" ||
      sent.assets.some(a => a.data.type.startsWith("audio/"))) return;
  const hasImage = sent.assets.some(a => a.data.type.startsWith("image/"));
  if (!manual && !hasImage && !plan.editVideo && !plan.faceSwap && !intent.test(request) && !intent.test(plan.title || "")) return;
  const name = projectNames(materials)[videos[0].id];
  if (plan.editVideo && plan.editVideo !== name) return;
  return {...plan, editVideo:name};
}

// A selected mode is binding even for a model that supports both.
// manual: 编辑模式, or 复刻模式 (recast, with 原片复刻 models alone);
// before: the model of the drama's part before this one.
export function pickPlanModel(plan: Plan, models: Model[], materials: Row<Asset>[], picked: string, edit?: Edit, refused: Record<string, string> = {}, manual = false, before = "", recast = false) {
  if (manual) {
    const fits = editModels(plan, models, materials, edit, Object.keys(refused), recast);
    // A plan made for a way of 复刻模式 opens on a model that has it.
    const asked = plan.recast && fits.find(m => recastWays(m, edit?.options.recastModes).includes(plan.recast!));
    const model = fits.find(m => m.id === picked) || asked || fits[0];
    return { fits, model, manual, recast, reason: Object.values(refused)[0] };
  }
  const remembered = before || savedModel("agent-" + plan.kind, models.filter((m) => m.kind === plan.kind))?.id;
  return { ...planChoice(plan, models, materials, picked, remembered), manual, recast: false };
}
export type PlanPick = ReturnType<typeof pickPlanModel>;

export function pickedInput(plan: Plan, models: Model[], materials: Row<Asset>[], session: string, pick: PlanPick, edit?: Edit): Input {
  const model = pick.model;
  if (!pick.manual) return planInput(plan, models, materials, session, model?.id);
  const input = edit && model && editInput(plan, model, materials, session, edit);
  if (!input) throw new Error(!plan.editVideo ? "请在方案中引用一段 MP4 原视频" :
    pick.reason || noEditWhy(plan, models, materials, edit, pick.recast) || (pick.recast ? "当前素材暂无可用的复刻模型" : "当前素材暂无可用的编辑模型"));
  return input;
}

export function editNote(plan: Plan, input: Input, recast = false) {
  if (input.mode !== "video_edit") return !plan.faceSwap ? "" : plan.prefer === "ref" ? "参考模式会照着原片重新生成，人脸和细节不保证完全一致" : "参考模式会重新生成画面，人脸替换可能不成功";
  return recast ? RECAST_SLOW : "";
}
