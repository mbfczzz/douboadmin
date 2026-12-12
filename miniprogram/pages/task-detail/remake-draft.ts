import { error } from "../../utils/api";
import { points } from "../../services/business";
import { writeScript } from "../../services/ai-script";
import { remakeInstruction } from "../../services/remake-brief";
import { saveModel } from "../../utils/model-pick";
import { AuthCancelledError } from "../../services/errors";
import { ask } from "../../services/dialog";
import type { RemakePlan } from "./remake-plan";
import type { Breakdown } from "../../services/hot-breakdown";
import type { RemakeEntry } from "../../services/remake-entry";

export const draftState = {
  remakePrompt: "", remakeCount: 0, remakeLimit: 20000, draftLoading: false, draftError: "", unboundNote: false,
  optimizing: false, optimizePrice: "", optimizeError: "", optimized: false, scriptModel: "", draftExpanded: false,
};

export type DraftPage = {
  data: typeof draftState & { job: { id: string } | null; busy: boolean; swapUploading: number; genericUploading: boolean; rebreaking: boolean };
  breakdown?: Breakdown | null;
  entry?: RemakeEntry;
  draftPlan?: RemakePlan;
  draftRevision?: number;
  dirtyDraft?: boolean;
  approveScript?: (yes: boolean) => void;
  visible: boolean;
  destroyed: boolean;
  setData(data: Record<string, unknown>): void;
};

export function stopOptimization(page: DraftPage) {
  page.draftRevision = (page.draftRevision || 0) + 1;
  page.approveScript?.(false);
  page.approveScript = undefined;
  if (!page.destroyed) page.setData({ optimizing: false, optimizePrice: "", optimizeError: "" });
}

export function setDraft(page: DraftPage, value: string, optimized = false) {
  page.setData({ remakePrompt: value, remakeCount: Array.from(value).length, optimized });
}

// Only a change of reference or duration can invalidate a handwritten draft.
export async function allowDraftChange(page: DraftPage) {
  if (page.data.optimizing) return false;
  if (!page.dirtyDraft) return true;
  return ask({ title: "更新复刻提示词？", content: "更换素材或生成时长会重新编写提示词，当前手动修改将被替换。", confirmText: "继续", cancelText: "保留修改" });
}

export function validateDraft(text: string, plan: RemakePlan, source: "base" | "manual" | "ai") {
  if (!text.trim()) throw new Error("请填写复刻提示词");
  if (Array.from(text).length > plan.limit) throw new Error("提示词超出模型字数限制");
  if (source === "base") return;
  const images = new Set<string>();
  const refs: string[] = text.replace(/＠/g, "@").match(/@(?:图片|视频|音频)\d+/g) || [];
  for (let n = 1; n <= plan.pictures.length; n++) images.add("@图片" + n);
  const missing = !refs.includes("@视频1") || [...images].some((ref) => !refs.includes(ref));
  if ((source === "ai" && missing) || refs.some((ref) => ref !== "@视频1" && !images.has(ref))) {
    throw new Error("素材编号不符，请保留 @视频1 和所选图片的引用");
  }
}

// Quote automatically whenever the source changes. Paid scripts wait for
// explicit consent on the task card, without interrupting picture selection.
export async function optimizeDraft(page: DraftPage) {
  const plan = page.draftPlan, d = page.data;
  if (!plan || !d.scriptModel || d.busy || d.optimizing || d.draftLoading || !page.visible || page.destroyed ||
    d.rebreaking || d.swapUploading >= 0 || d.genericUploading) return;
  stopOptimization(page);
  const version = page.draftRevision, job = d.job?.id;
  const active = () => !page.destroyed && version === page.draftRevision && page.data.job?.id === job;
  const source = { ...plan.original, breakdown: page.breakdown, images: plan.pictures.length, swaps: plan.swaps };
  const draft = d.remakePrompt.trim();
  const instruction = remakeInstruction(source, plan.seconds, plan.limit) +
    (draft ? "\n在下列草稿基础上优化，保留用户的修改及素材对应关系。原片信息只用于定位，未替换的主体保持原样。\n" + draft : "");
  page.setData({ optimizing: true });
  try {
    const result = await writeScript(instruction, active, d.scriptModel, async (units, perToken) => {
      if (!active() || !page.visible) return false;
      if (units) {
        const yes = await new Promise<boolean>((resolve) => {
          page.approveScript = resolve;
          page.setData({ optimizing: false, optimizePrice: (perToken ? "最多 " : "") + points(units) + " 积分" });
        });
        if (!yes || !active() || !page.visible) return false;
      }
      page.setData({ optimizing: true, optimizePrice: "" });
      return true;
    }, { purpose: "script-remake", files: plan.pictures.map((id) => ({ id, isImage: true })) });
    if (!active() || !result) return;
    const text = result.trim();
    validateDraft(text, plan, "ai");
    setDraft(page, text, true);
    page.dirtyDraft = false;
  } catch (e) {
    if (active() && !(e instanceof AuthCancelledError)) page.setData({ optimizeError: (e as Error).message || "优化失败，可直接编辑" });
  } finally {
    if (active()) page.setData({ optimizing: false, optimizePrice: "" });
  }
}

export const draftHandlers = {
  expandRemake(this: DraftPage) {
    this.setData({ draftExpanded: !this.data.draftExpanded });
  },
  editRemakePrompt(this: DraftPage, e: WechatMiniprogram.Input) {
    if (this.data.busy || this.data.optimizing || this.data.draftLoading || !this.draftPlan) return;
    if (e.detail.value === this.data.remakePrompt) return;
    stopOptimization(this);
    this.dirtyDraft = true;
    setDraft(this, e.detail.value);
  },
  chooseScriptModel(this: DraftPage, e: WechatMiniprogram.CustomEvent<{ id: string }>) {
    if (this.data.optimizing || this.data.busy) return;
    saveModel("script", e.detail.id);
    this.setData({ scriptModel: e.detail.id });
    if (!this.dirtyDraft) void optimizeDraft(this);
  },
  optimizeRemake(this: DraftPage) {
    const d = this.data;
    if (d.busy || d.optimizing || d.draftLoading || d.rebreaking || d.swapUploading >= 0 || d.genericUploading) return;
    if (this.approveScript) {
      const approve = this.approveScript;
      this.approveScript = undefined;
      this.setData({ optimizing: true, optimizePrice: "" });
      approve(true);
      return;
    }
    if (!d.scriptModel) return error(new Error("创作助手暂未开放"));
    return optimizeDraft(this);
  },
  copyRemakePrompt(this: DraftPage) {
    if (this.data.remakePrompt) wx.setClipboardData({ data: this.data.remakePrompt });
  },
};
