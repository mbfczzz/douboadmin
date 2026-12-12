import { error } from "../../utils/api";
import { writeScript } from "../../services/ai-script";
import { chatModel } from "../../services/chat-model";
import { ask } from "../../services/dialog";

// 优化提示词: a chat task (priced, confirmed and charged like 一键复刻's
// AI 优化 and AI写剧本) rewrites the prompt by the same rules the Agent writes
// plans by; every @图片N it names must come back, or nothing changes. What was
// written stays for 撤销 while the optimized text is unchanged. Not in 一键复刻
// (its brief keeps the original's time ranges); 生成 and AI写剧本 wait for it.
// A paid answer is never dropped unseen: a prompt changed meanwhile asks first.
type Page = {
  data: { prompt: string; kind: string; duration: number; maxPromptChars: number; optimizing: boolean; busy: boolean; scriptBusy?: boolean; promptBefore: string; promptAfter: string; scriptModel?: string };
  destroyed: boolean;
  visible?: boolean;
  setData(data: Record<string, unknown>): void;
};

const RULES = `你是 AI 视频和图片的提示词优化师。把下面用户写的提示词改写成可以直接交给生成模型的专业提示词。
要求：
1. 保留用户的原意和所有事实（商品名、人物、画面文字、数量），不编造原文没有的外观、品牌、功效、价格。
2. 原文里的 @图片1、@视频1、@音频1 这类素材引用必须原样保留（@ 和数字之间不加空格）：一个不少，不改编号，不新增。可以补半句写清每个引用负责什么（人物外观、首帧、场景、产品外观，或参考视频的运镜、动作、节奏，背景音乐），但不改变用户的用法；原文写「编辑 @视频1」的仍写编辑，不改成参考。
3. 视频：不写「0–3秒」这类时间段。单场景、单个连续动作写成一段话；有多个事件或换场景时按「镜头1、镜头2」的事件顺序写，每个镜头依次写运镜或切镜方式、主体动作与表情、位置变化、声音；一个镜头只用一种运镜、一个主要动作；镜头数与时长相称（8 秒以内 1–2 个，9–12 秒 2–3 个，更长 3–4 个）。
4. 图片：写清主体、场景、光线、构图和风格，画面文字用「」写出原文、字数要少。
5. 主体外观写 3–5 个看得见的特征，动作用明确的动词，光线写方向和色调，写明风格；用具体可见的描述代替「好看、高级、电影感、8K、杰作」这类空词；去掉互相矛盾的要求。
6. 限制只保留最关键的几条（例如不要字幕、不要 Logo、不要水印），不堆禁止词；不用「最」「第一」等绝对化用语。
7. 简洁具体，一般 300–600 字，最长不超过 LIMIT 字；原文很短时不硬凑长度，原文冗长时精简。
8. 只输出优化后的提示词本身：不要标题、解释、引号或代码块。`;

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

export const optimizeHandlers = {
  async optimizePrompt(this: Page) {
    const d = this.data;
    if (d.optimizing || d.busy || d.scriptBusy) return;
    if (!d.prompt.trim()) return error(new Error("先写下想要的画面，再来优化"));
    const before = d.prompt, kind = d.kind;
    const what = kind === "video" ? (d.duration ? `视频，时长 ${d.duration} 秒` : "视频，时长由模型决定") : "图片";
    const instruction = RULES.replace("LIMIT", String(Math.min(d.maxPromptChars, 3000))) + `\n类型：${what}。\n原提示词：\n` + before;
    this.setData({ optimizing: true });
    try {
      const chat = await chatModel(d.scriptModel);
      const most = chat.settings?.maxPromptChars || 20000;
      if (Array.from(instruction).length > most) throw new Error("提示词太长，无法优化，请先精简");
      const out = unwrap(await writeScript(instruction, () => !this.destroyed, chat.id, undefined, { purpose: "prompt-optimize", channel: "optimize" }));
      if (!out || this.destroyed) return;
      if (CUT.test(out)) throw new Error("优化结果太长被截断，请精简原文后再试");
      if (refsOf(out).join() !== refsOf(before).join()) throw new Error("优化结果没能保留全部素材引用，请再试一次");
      if (Array.from(out).length > this.data.maxPromptChars) throw new Error(`优化结果超过 ${this.data.maxPromptChars} 字，请精简原文后再试`);
      if (out === before) return void wx.showToast({ title: "提示词已经很完整，没有需要改的", icon: "none" });
      // Changed meanwhile (typed on, 视频/图片 switched): the user decides.
      const changed = this.data.prompt !== before || this.data.kind !== kind;
      if (changed && !(await ask({ title: "优化结果已返回", content: "优化期间提示词有改动，要用优化结果替换当前内容吗？", confirmText: "替换", cancelText: "保留当前" }))) return;
      if (this.destroyed) return;
      this.setData({ prompt: out, hasPrompt: true, promptBefore: this.data.prompt, promptAfter: out });
    } catch (e) {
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
