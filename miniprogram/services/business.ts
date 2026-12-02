import { ask } from "./dialog";
import { request } from "./request";
import { AuthCancelledError } from "./errors";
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

// details: what will be made (the Agent's 确认生成: model, length, references…),
// shown in the same dialog as the points, above them; asked even when free.
export type BudgetDetails = { rows: { label: string; value: string }[]; notes: string[] };
const noted = (details: BudgetDetails | undefined, text: string) => [...(details?.notes || []), text].filter(Boolean).join("\n");

export async function confirmBudget(input: Input, quietPerToken = false, details?: BudgetDetails): Promise<Input> {
  const q = await request<{
    units: number;
    billingEnabled: boolean;
    sufficient: boolean;
    availableUnits: number;
    perSecond?: boolean;
    perToken?: boolean; // 按量: units is the most it can cost (chat, 火山方舟 Seedance / Seedream)
    referenceUnits?: number;
  }>("/jobs/quote", "POST", input);
  if (!q.billingEnabled || !q.units) {
    if (details && !(await ask({ title: "确认生成", rows: details.rows, content: noted(details, "本次不扣积分"), confirmText: "确认生成", icon: "star" })))
      throw new AuthCancelledError();
    return { ...input, expectedCostUnits: 0 };
  }
  if (!q.sufficient) {
    throw new Error(
      `可用积分不足，需 ${points(q.units)}，当前 ${points(q.availableUnits)}`,
    );
  }
  // An Agent message: the composer shows the price, so no dialog per message.
  if (quietPerToken) return { ...input, expectedCostUnits: q.units };
  if (q.perToken) {
    const ok = await ask({
      title: "本次最多使用",
      amount: points(q.units),
      unit: "积分",
      rows: [
        ...(details?.rows || []),
        { label: "计费方式", value: input.kind === "image" ? "按量 · 按实际生成张数扣除" : "按量 · 按实际 token 扣除" },
        { label: "当前可用", value: `${points(q.availableUnits)} 积分` },
      ],
      content: noted(details, "完成后按实际用量扣除，多余积分退回；失败全部退回"),
      confirmText: "确认",
      icon: "star",
    });
    if (!ok) throw new AuthCancelledError();
    return { ...input, expectedCostUnits: q.units };
  }
  const seconds = input.kind === "video" && q.perSecond ? input.duration || 0 : 0;
  const referenceUnits = Math.max(0, Math.min(q.referenceUnits || 0, q.units));
  const generationUnits = q.units - referenceUnits;
  const approved = await ask({
    title: "本次将使用",
    amount: points(q.units),
    unit: "积分",
    rows: [
      ...(details?.rows || []),
      { label: "计费方式", value: seconds ? `按秒 · 每秒 ${points(Math.round(generationUnits / seconds))} × ${seconds} 秒` : "按次" },
      ...(referenceUnits ? [{ label: "参考视频附加", value: `${points(referenceUnits)} 积分（折后）` }] : []),
      { label: "当前可用", value: `${points(q.availableUnits)} 积分` },
      { label: "确认后剩余", value: `${points(q.availableUnits - q.units)} 积分` },
    ],
    content: noted(details, "提交后扣除，生成失败自动退回"),
    confirmText: "确认生成",
    icon: "star",
  });
  if (!approved) throw new AuthCancelledError();
  return { ...input, expectedCostUnits: q.units };
}
