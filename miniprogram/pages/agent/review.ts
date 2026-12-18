import { error, openPage } from "../../utils/api";
import { reviewOf } from "../../utils/plan-review";
import type { Asset, ChatMessage, Row } from "../../services/types";
import { planPrompt, projectNames, sentMaterials } from "./plan";

export type PlanPage = {
  quoted?: { id: string; model: string; mode: string };
  data: { session: { id: string } | null; planModel: string; manualPlan?: string; editOff?: string; materials: Row<Asset>[]; messages: ChatMessage[] };
  setData(data: Record<string, unknown>): void;
};

function selected(page: PlanPage, e: WechatMiniprogram.TouchEvent) {
  const { id, index } = e.currentTarget.dataset;
  const { messages, materials, session, planModel } = page.data;
  const message = id ? messages.find((m) => m.id === id) : messages[Number(index)];
  const plan = message?.plan;
  if (!message || !plan) return;
  const q = page.quoted;
  const edit = message.latest && (!!message.id && page.data.manualPlan === message.id ||
    q && q.id === message.id && q.model === planModel && q.mode === "video_edit");
  const sent = sentMaterials(edit && plan.editPrompt || planPrompt(plan), materials);
  if (sent.missing.length) {
    error(new Error(`方案引用的${sent.missing.join("、")}已不可用，请重新选择素材`));
    return;
  }
  const names = projectNames(materials), original: Record<string, string> = {};
  for (const file of sent.assets) original[file.id] = names[file.id];
  return { plan, sent, original, edit, sessionId: session?.id, model: message.latest ? planModel : "" };
}

export const planHandlers = {
  inspectPlan(this: PlanPage, e: WechatMiniprogram.TouchEvent) {
    const data = selected(this,e);
    if (data) this.setData({ review: reviewOf(data.sent.prompt, data.sent.assets, data.original) });
  },
  use(this: PlanPage, e: WechatMiniprogram.TouchEvent) {
    const data = selected(this,e);
    if (!data) return;
    const { plan, sent, original, sessionId, model } = data;
    wx.setStorageSync("edit-draft", {
      kind: plan.kind, sessionId, model, original,
      ...(data.edit ? { mode: "video_edit" } : {}),
      prompt: sent.prompt, ratio: plan.ratio, resolution: plan.resolution || "",
      duration: plan.kind === "image" ? 0 : plan.duration,
      assets: sent.assets.map((a) => a.id),
    });
    openPage(this, { url: "/pages/create/index?kind=" + plan.kind });
  },
};
