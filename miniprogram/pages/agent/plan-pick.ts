import { planChoice, planInput, planPrompt, sentMaterials, projectNames } from "./plan";
import { savedModel } from "../../utils/model-pick";
import { editModels, editInput, withEditModels, noEditWhy } from "./edit-mode";
import type { Edit } from "./edit-mode";
import type { Model, Input, Plan, Row, Asset } from "../../services/types";

// Manual editing may use an ordinary video plan, but only the MP4
// explicitly referenced in that plan. Never grab another project file.
export function manualPlan<T extends Plan>(plan: T, materials: Row<Asset>[]): T {
  if (plan.editVideo) return plan;
  const video = sentMaterials(planPrompt(plan), materials).assets.filter(a => a.data.type.startsWith("video/"));
  if (video.length !== 1 || video[0].data.type !== "video/mp4") return plan;
  return { ...plan, editVideo: projectNames(materials)[video[0].id] };
}

// Only a video actually referenced by the plan counts. Other files in the
// same project must not turn an ordinary generation into an edit.
export function autoEditPlan<T extends Plan>(plan:T, request:string, materials:Row<Asset>[]) {
  if (plan.kind !== "video" || /参考复刻|参考模式|重拍|重新拍|重新生成|只用文字分镜|(?:不想|不要|不用|无需|别|不)(?:编辑|复刻|换脸|换人|替换|更换)/.test(request)) return;
  const intent = /复刻|同款|编辑.{0,8}(?:视频|原片)|视频编辑|换脸|换人|替换|更换|换成|换为|换掉/;
  const sent = sentMaterials(planPrompt(plan), materials);
  const videos = sent.assets.filter(a => a.data.type.startsWith("video/"));
  if (sent.missing.length || videos.length !== 1 || videos[0].data.type !== "video/mp4" ||
      sent.assets.some(a => a.data.type.startsWith("audio/"))) return;
  const hasImage = sent.assets.some(a => a.data.type.startsWith("image/"));
  if (!hasImage && !plan.editVideo && !plan.faceSwap && !intent.test(request) && !intent.test(plan.title || "")) return;
  const name = projectNames(materials)[videos[0].id];
  if (plan.editVideo && plan.editVideo !== name) return;
  return {...plan, editVideo:name};
}

// 确认生成's model: the one picked on the plan's card, else the one fitting
// the plan best (planFit), the one last picked for this kind when it fits as
// well. 编辑模式 (an edit plan whose video a model can edit): those models
// first, one of them chosen unless the card chose another. refused: models
// whose edit of this plan the server turned down, and why.
export function pickPlanModel(plan: Plan, models: Model[], materials: Row<Asset>[], picked: string, edit?: Edit, refused: Record<string, string> = {}, manual = false) {
  const editable = editModels(plan, models, materials, edit, Object.keys(refused));
  if (manual) {
    const fits = withEditModels([], editable);
    const model = fits.find(m => m.id === picked) || fits[0];
    return { fits, model, editable, manual };
  }
  const remembered = savedModel("agent-" + plan.kind, models.filter((m) => m.kind === plan.kind))?.id;
  const base = planChoice(plan, models, materials, picked, remembered);
  if (!editable.length) return { ...base, editable };
  const fits = withEditModels(base.fits, editable);
  const model = fits.find((m) => m.id === picked) || editable.find((m) => m.id === remembered) || editable[0];
  return { fits, model, editable };
}
export type PlanPick = ReturnType<typeof pickPlanModel>;

// What 确认生成 sends: an edit when the chosen model can make it, else the
// plan made from its references as before (an edit plan says why).
export function pickedInput(plan: Plan, models: Model[], materials: Row<Asset>[], session: string, pick: PlanPick, edit?: Edit): Input {
  const model = pick.model;
  const input = edit && model && pick.editable.some((m) => m.id === model.id) ? editInput(plan, model, materials, session, edit) : undefined;
  if (!input && "manual" in pick && pick.manual) {
    throw new Error(!plan.editVideo ? "请在方案中引用一段 MP4 原视频" :
      noEditWhy(plan, models, materials, edit) || "当前素材暂无可用的编辑模型");
  }
  return input || planInput(plan, models, materials, session, model?.id);
}

// Why an edit plan is not made as an edit, on the card and in the dialog. A
// face swap made without editing may keep the original person: said so.
export function editNote(plan: Plan, input: Input, pick: PlanPick, models: Model[], materials: Row<Asset>[], edit?: Edit, refused: Record<string, string> = {}) {
  if (!plan.editVideo || input.mode === "video_edit") return "";
  const others = pick.editable.length > 0;
  const why = others ? "所选模型不支持编辑模式" : Object.values(refused)[0] || noEditWhy(plan, models, materials, edit) || "暂无能编辑这段原片的模型";
  const tail = plan.faceSwap ? "，人脸替换可能不成功（成片可能仍是原片人物）" + (others ? "，建议换用支持编辑的模型" : "")
    : others ? "，可在方案卡片上换支持编辑的模型" : "";
  return why.replace(/[，。]?请.*$/, "") + "，将参考原片重新生成" + tail;
}
