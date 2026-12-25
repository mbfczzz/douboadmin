import { error, openPage } from "../../utils/api";
import { reviewOf } from "../../utils/plan-review";
import type { Asset, ChatMessage, Row } from "../../services/types";
import { modePrompt, projectNames, sentMaterials, usesVideo } from "./plan";
import { autoEditPlan } from "./plan-pick";

export type PlanPage = {
  quoted?: { id: string; model: string; mode: string };
  data: { session: { id: string } | null; planModel: string; planModels: { id: string }[]; planModes: Record<string, string>; materials: Row<Asset>[]; messages: ChatMessage[] };
  setData(data: Record<string, unknown>): void;
};

// How a plan that changes a video is made: as the user chose, else the way it
// says is best, else asked; "" for a plan with nothing to choose.
export function modeOf({ data: { planModes, materials } }: PlanPage, { id, plan, prompt = "" }: ChatMessage) {
  if (planModes[id] || !plan) return planModes[id] || "";
  if (plan.prefer && autoEditPlan(plan, "", materials, true)) return plan.prefer;
  return autoEditPlan(plan, prompt, materials) ? "ask" : "";
}

function selected(page: PlanPage, e: WechatMiniprogram.TouchEvent) {
  const { id, index } = e.currentTarget.dataset;
  const { messages, materials, session, planModel } = page.data;
  const message = id ? messages.find((m) => m.id === id) : messages[Number(index)];
  const plan = message?.plan;
  if (!message || !plan) return;
  const mode = modeOf(page, message);
  const edit = mode === "edit" || mode === "recast";
  const sent = sentMaterials(modePrompt(plan, mode), materials);
  if (sent.missing.length) {
    error(new Error(`方案引用的${sent.missing.join("、")}已不可用，请重新选择素材`));
    return;
  }
  const names = projectNames(materials), original: Record<string, string> = {};
  for (const file of sent.assets) original[file.id] = names[file.id];
  return { plan, sent, original, edit, mode, sessionId: session?.id, model: message.latest ? planModel : "" };
}

export const planHandlers = {
  inspectPlan(this: PlanPage, e: WechatMiniprogram.TouchEvent) {
    const data = selected(this,e);
    if (data) this.setData({ review: reviewOf(data.sent.prompt, data.sent.assets, data.original) });
  },
  use(this: PlanPage, e: WechatMiniprogram.TouchEvent) {
    const data = selected(this,e);
    if (!data || data.mode === "ask") return;
    const { plan, sent, original, sessionId, model } = data;
    wx.setStorageSync("edit-draft", {
      kind: plan.kind, sessionId, model, original,
      ...(data.edit ? { mode: "video_edit", ...(data.mode === "recast" ? { recast: plan.recast || true } : {}) } : usesVideo(plan, sent.assets) ? { mode: "omni_ref" } : {}),
      prompt: sent.prompt, ratio: plan.ratio, resolution: plan.resolution || "",
      duration: plan.kind === "image" ? 0 : plan.duration,
      assets: sent.assets.map((a) => a.id),
    });
    openPage(this, { url: "/pages/create/index?kind=" + plan.kind });
  },
};
