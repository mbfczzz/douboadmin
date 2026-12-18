import { removing, subtitleText } from "../../services/video-subtitles";
import { sessionUserId } from "../../utils/api";
import { normalizeRefs } from "../../utils/agent-plan";
import { ask } from "../../services/dialog";
import type { RemakePlan } from "./remake-plan";
import type { RemakePage as DraftPage } from "./remake-page";

export const draftState = {
  remakePrompt: "", remakeCount: 0, remakeLimit: 20000, draftLoading: false, draftError: "", unboundNote: false,
  draftFolded: false, removeCaptions: false,
};

// Only generated text passes through here. Leave user edits and quoted dialogue intact.
// A handwritten draft is lost on leaving the page: WeChat asks first.
export function guardDraft(dirty: boolean) {
  if (dirty) wx.enableAlertBeforeUnload?.({ message: "手改的复刻提示词还没生成，离开后会丢失，确定离开吗？", fail() {} });
  else wx.disableAlertBeforeUnload?.({ fail() {} });
}

export function referenceBrief(text: string) {
  return text.replace(/^(\s*(?:【画面文字限制】[^\n]*\n\s*)?)编辑\s*[@＠]\s*视频\s*[1１](?![\d０-９])/, "$1参考@视频1");
}

export function setDraft(page: DraftPage, value: string, patch: Record<string, unknown> = {}) {
  if (!page.dirtyDraft && !page.draftPlan?.edit) value = referenceBrief(value);
  if (!page.dirtyDraft && value && page.data.removeCaptions) value = subtitleText(value, true);
  const remakeCount = Array.from(value).length;
  page.setData({ ...patch, ...(value ? {removeCaptions: removing(value)} : {}), remakePrompt: value, remakeCount, draftFolded: remakeCount > 90 && !page.dirtyDraft });
}

export async function allowDraftChange(page: DraftPage) {
  const current = currentRemake(page, true);
  const plan = page.draftPlan, prompt = page.data.remakePrompt;
  const ok = await ask({ title: "更新复刻提示词？", content: "切换复刻方式、模型、素材或时长会重新编写提示词，当前手动修改将被替换。", confirmText: "继续", cancelText: "保留修改" });
  return ok && current() && !remakeBusy(page.data) && page.draftPlan?.key === plan?.key && page.data.remakePrompt === prompt;
}

export function validateDraft(text: string, plan: RemakePlan, source: "base" | "manual") {
  if (!text.trim()) throw new Error("请填写复刻提示词");
  if (Array.from(text).length > plan.limit) throw new Error("提示词超出模型字数限制");
  if (source === "base") return;
  const refs = new Set(normalizeRefs(text).match(/@(?:图片|视频|音频)\d+/g) || []);
  const allowed = ["@视频1", ...plan.pictures.map((_, i) => "@图片" + (i + 1))];
  if ([...refs].some(ref => !allowed.includes(ref))) {
    throw new Error("素材编号不符，请保留 @视频1 和所选图片的引用");
  }
}

export function remakeBusy(d: DraftPage["data"]) {
  return d.busy || d.rebreaking || d.swapUploading >= 0;
}

// An album pick survives onHide. A sheet or confirmation belongs to one visit.
export function currentRemake(page: DraftPage, sameVisit = false) {
  const job = page.data.job, owner = job?.userId || sessionUserId();
  const visit = page.remakeVisit;
  return () => {
    const now = page.data.job;
    return (!sameVisit || page.visible && visit === page.remakeVisit) &&
      !page.destroyed && now?.status === "succeeded" && !now.deleted &&
      now.id === job?.id && now.resultAssetId === job.resultAssetId && owner === sessionUserId();
  };
}

export const draftHandlers = {
  toggleCaptions(this: DraftPage, e: WechatMiniprogram.CustomEvent<{ value: boolean }>) {
    if (remakeBusy(this.data) || this.data.draftLoading || !this.draftPlan) return;
    const text = subtitleText(this.data.remakePrompt, e.detail.value);
    this.setData({removeCaptions: e.detail.value});
    setDraft(this, text);
  },
  expandRemake(this: DraftPage) {
    this.setData({ draftFolded: !this.data.draftFolded });
  },
  editRemakePrompt(this: DraftPage, e: WechatMiniprogram.Input) {
    if (remakeBusy(this.data) || this.data.draftLoading || !this.draftPlan) return;
    if (e.detail.value === this.data.remakePrompt) return;
    if (!this.dirtyDraft) guardDraft(true); // asked once, when the draft first changes
    this.dirtyDraft = true;
    setDraft(this, e.detail.value);
  },
  copyRemakePrompt(this: DraftPage) {
    if (this.data.remakePrompt) wx.setClipboardData({ data: this.data.remakePrompt });
  },
};
