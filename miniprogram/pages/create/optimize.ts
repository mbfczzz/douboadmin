import { error } from "../../utils/api";
import { assetKey, writeScript } from "../../services/ai-script";
import type { ScriptAsset } from "../../services/ai-script";
import { reviewOf } from "../../utils/plan-review";
import type { creationData } from "./state";
import { ask } from "../../services/dialog";
import { whenShown } from "../../utils/when-shown";

// Ordinary creation only. Preserve the user's references and the undo draft.
// A paid answer is never dropped unseen: a prompt changed meanwhile asks first.
type Page = {
  data: { feature?: string; prompt: string; kind: string; duration: number; maxPromptChars: number; optimizing: boolean; busy: boolean; scriptBusy?: boolean; promptBefore: string; promptAfter: string; scriptModel?: string; assets: ScriptAsset[] };
  destroyed: boolean;
  visible?: boolean;
  setData(data: Record<string, unknown>): void;
};

const RULES = `改写为可直接生成的提示词，保留原意、事实、限制、台词和全部 @图片1、@视频1、@音频1 等引用，不增删、改号或改变用途，编辑原片仍写编辑。只写能确认的细节，不编造外观、品牌、功效或价格。
视频不写「0–3秒」这类时间段。连续动作写一段，多事件按「镜头1、镜头2」写，每镜一种运镜、一个主动作和可见结果。图片写单幅构图、材质、光线和原有文字。
只输出正文，最长不超过 LIMIT 字。`;

// The materials a prompt names as the editor shows them (@图片1, no space).
export function refsOf(text: string) {
  const found = text.replace(/＠/g, "@").match(/@(?:图片|视频|音频)\d+/g) || [];
  return Array.from(new Set(found)).sort();
}

// The answer without its own code fence or one pair of quotes around all of
// it (a 「」 of the picture's text at its end stays).
export function unwrap(text: string) {
  let s = text.trim();
  const fence = /^```[a-zA-Z]*\s*([\s\S]*?)\s*```$/.exec(s);
  if (fence) s = fence[1].trim();
  for (const [open, close] of [['"', '"'], ["“", "”"], ["「", "」"]]) {
    if (s.length < 2 || !s.startsWith(open) || !s.endsWith(close)) continue;
    const inner = s.slice(open.length, s.length - close.length);
    let depth = 0, outer = true;
    for (const c of inner) {
      if (open === close ? c === open : c === close && --depth < 0) { outer = false; break; }
      if (open !== close && c === open) depth++;
    }
    if (outer && depth === 0) return inner.trim();
  }
  return s;
}

// What the server adds to a reply cut at its length cap (direct_chat.go).
const CUT = /回复达到长度上限/;

export function restorePlanSource(draft: { sessionId?: string; original?: Record<string, string> }) {
  return { sessionId: draft.sessionId || "", original: draft.original || {}, review: null };
}

export const optimizeHandlers = {
  inspectDraft(this: {data: typeof creationData; setData(data: Record<string, unknown>): void}) {
    const { prompt, assets, original } = this.data;
    this.setData({ review: reviewOf(prompt, assets, original) });
  },
  async optimizePrompt(this: Page) {
    const d = this.data;
    if (d.feature === "remake" || d.optimizing || d.busy || d.scriptBusy) return;
    if (!d.prompt.trim()) return error(new Error("先写下想要的画面，再来优化"));
    const before = d.prompt, kind = d.kind, duration = d.duration;
    const what = kind === "video" ? (d.duration ? `视频，时长 ${d.duration} 秒` : "视频，时长由模型决定") : "图片";
    // Short prompts come out about 300–600 字; a long one may stay as long as it was.
    const most = Math.min(d.maxPromptChars, Math.max(3000, Array.from(before).length));
    const instruction = RULES.replace("LIMIT", String(most)) + `\n类型：${what}。\n原提示词：\n` + before;
    this.setData({ optimizing: true });
    try {
      const files = d.assets.slice(), refs = refsOf(before);
      const out = unwrap(await writeScript(instruction, () => !this.destroyed, d.scriptModel,
        { purpose: "prompt-optimize", channel: "optimize", files, refs }));
      if (!out || this.destroyed) return;
      await whenShown(this);
      if (this.destroyed) return;
      if (CUT.test(out)) throw new Error("优化结果太长被截断，请精简原文后再试");
      if (refsOf(out).join() !== refs.join()) throw new Error("优化结果没能保留全部素材引用，请再试一次");
      if (Array.from(out).length > this.data.maxPromptChars) throw new Error(`优化结果超过 ${this.data.maxPromptChars} 字，请精简原文后再试`);
      if (out === before) return void wx.showToast({ title: "提示词已经很完整，没有需要改的", icon: "none" });
      // Changed meanwhile (typed on, 视频/图片 switched): the user decides.
      const changed = this.data.prompt !== before || this.data.kind !== kind ||
        this.data.duration !== duration || assetKey(files) !== assetKey(this.data.assets);
      if (changed && !(await ask({ title: "优化结果已返回", content: "优化期间内容或设置有改动，要用优化结果替换当前内容吗？", confirmText: "替换", cancelText: "保留当前" }))) return;
      if (this.destroyed) return;
      this.setData({ prompt: out, hasPrompt: true, promptBefore: this.data.prompt, promptAfter: out });
    } catch (e) {
      await whenShown(this);
      if (!this.destroyed) error(e);
    } finally {
      if (!this.destroyed) this.setData({ optimizing: false });
    }
  },
  undoOptimize(this: Page) {
    const before = this.data.promptBefore;
    if (before && this.data.prompt === this.data.promptAfter) this.setData({ prompt: before, hasPrompt: !!before.trim(), promptBefore: "", promptAfter: "" });
  },
};
