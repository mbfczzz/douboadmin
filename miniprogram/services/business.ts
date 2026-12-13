import { ask } from "./dialog";
import { request } from "./request";
import { AuthCancelledError } from "./errors";
import { confirmGeneration } from "./generation-confirm";
import type { BudgetDetails } from "./generation-confirm";
import type { Input } from "./types";

export type {
  Wallet,
  Platform,
  WalletInfo,
  VirtualProduct,
  Order,
  Notice,
  Preferences,
} from "./business-types";

// Points read like money: thousands grouped, cents only when present
// ("12,480", "1,234.5" → "1,234.50").
export const points = (n: number) => {
  const [whole, cents] = ((n || 0) / 100).toFixed(2).split(".");
  const grouped = whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return cents === "00" ? grouped : grouped + "." + cents;
};
export const money = (n: number) => ((n || 0) / 100).toFixed(2);
export const orderStates: Record<string, string> = {
  created: "待支付",
  paid: "已支付",
  closed: "已关闭",
  refunding: "退款处理中",
  refunded: "已退款",
};

// Pictures and videos are confirmed before they are made, free ones too
// (services/generation-confirm): details are what the page knows (the
// editor's or the Agent's references by name); without them, from the input.
export type { BudgetDetails } from "./generation-confirm";

// count: that many jobs of this input go together (AI混剪 批量多版本): the
// price shown and checked is all of them; each job keeps its own.
export async function confirmBudget(input: Input, quietPerToken = false, details?: BudgetDetails, count = 1): Promise<Input> {
  const q = await request<{
    units: number;
    billingEnabled: boolean;
    sufficient: boolean;
    availableUnits: number;
    perSecond?: boolean;
    perToken?: boolean; // 按量: units is the most it can cost (chat, 火山方舟 Seedance / Seedream)
    referenceUnits?: number;
  }>("/jobs/quote", "POST", input);
  if (details?.active && !details.active()) throw new AuthCancelledError();
  const each = q.units;
  q.units *= count;
  q.sufficient = q.sufficient && q.units <= q.availableUnits;
  const made = input.kind === "image" || input.kind === "video";
  const approve = async (ok: Promise<boolean>) => {
    if (!(await ok)) throw new AuthCancelledError();
  };
  // A remake can quote script writing in place. Only a tap on the displayed
  // price approves a paid script. Video generation always has its own dialog.
  if (input.kind === "chat" && details?.confirmScript) {
    const units = q.billingEnabled ? each : 0;
    if (units && !q.sufficient) throw new Error("AI 优化积分不足，可直接编辑提示词");
    await approve(details.confirmScript(units, !!q.perToken));
    return { ...input, expectedCostUnits: units };
  }
  if (!q.billingEnabled || !q.units) {
    if (made) await approve(confirmGeneration(input, { caption: "本次不扣积分", rows: [], footer: "" }, details));
    return { ...input, expectedCostUnits: 0 };
  }
  if (!q.sufficient) {
    throw new Error(
      `可用积分不足，需 ${points(q.units)}，当前 ${points(q.availableUnits)}`,
    );
  }
  // An Agent message: the composer shows the price, so no dialog per message.
  if (quietPerToken && (details?.chatCeiling === undefined || each <= details.chatCeiling)) return { ...input, expectedCostUnits: each };
  const available = { label: "当前可用", value: `${points(q.availableUnits)} 积分` };
  if (q.perToken) {
    const mode = { label: "计费方式", value: input.kind === "image" ? "按量 · 按实际生成张数扣除" : "按量 · 按实际用量扣除" };
    const footer = "按实际用量结算，未用完的积分退回，失败全部退回";
    await approve(made
      ? confirmGeneration(input, { caption: "本次最多使用", amount: points(q.units), rows: [mode, { label: "积分余额", value: available.value }], footer }, details)
      : ask({ title: "本次最多使用", amount: points(q.units), unit: "积分", rows: [mode, available], content: footer, confirmText: "确认", icon: "star" }));
    return { ...input, expectedCostUnits: each };
  }
  const seconds = (input.kind === "video" || input.kind === "mix") && q.perSecond ? input.duration || 0 : 0;
  const referenceUnits = Math.max(0, Math.min(q.referenceUnits || 0, each));
  const generationUnits = each - referenceUnits; // per job (a batch: per version)
  const rows = [
    { label: "计费方式", value: seconds ? `按秒 · 每秒 ${points(Math.round(generationUnits / seconds))} × ${seconds} 秒` : "按次" },
    ...(count > 1 ? [{ label: "生成数量", value: `${count} 条 · 每条 ${points(each)} 积分` }] : []),
    ...(referenceUnits ? [{ label: "参考视频附加", value: `${points(referenceUnits)} 积分` }] : []),
    available,
    { label: "确认后剩余", value: `${points(q.availableUnits - q.units)} 积分` },
  ];
  const footer = input.mix?.subtitles || input.mix?.sound || input.mix?.removeSubtitles ? "按时长档位预扣，按实际成片秒数结算，多余积分退回。原视频保留。" : "提交后扣除，生成失败自动退回";
  // The generation dialog says the balance in one line: before → after.
  const balance = { label: "积分余额", value: `${points(q.availableUnits)} → ${points(q.availableUnits - q.units)} 积分` };
  await approve(made
    ? confirmGeneration(input, { caption: "本次将使用", amount: points(q.units), rows: [...rows.slice(0, rows.length - 2), balance], footer }, details)
    : ask({ title: "本次将使用", amount: points(q.units), unit: "积分", rows, content: count > 1 ? "提交后扣除，每条单独生成，失败的那条自动退回" : footer, confirmText: "确认生成", icon: "star" }));
  return { ...input, expectedCostUnits: each };
}
