import type { Rankings } from "./rankings";
import type { Tone } from "../components/Tag";
import type { Traffic } from "./traffic";
import type { PointStats } from "./point-stats";
export interface Wallet {
  userId: string;
  availableUnits: number;
  heldUnits: number;
}
export interface Ledger {
  kind: string;
  reference: string;
  availableDelta: number;
  heldDelta: number;
  availableAfter: number;
  heldAfter: number;
  actor?: string;
  note: string;
}
export interface Order {
  channel?: string;
  virtual?: {
    productName: string;
    platform: string;
    purchaseMode?: string;
    quantity?: number;
    unitFen?: number;
    issued?: boolean;
  };
  userId: string;
  phone?: string;
  amountFen: number;
  pointsUnits: number;
  status: string;
  transactionId?: string;
  refundId?: string;
  paidAt?: string;
  expiresAt: string;
}
export interface Refund {
  orderId: string;
  userId: string;
  amountFen: number;
  pointsUnits: number;
  status: string;
  reason: string;
  providerId?: string;
  error?: string;
}
export interface PaymentRecord {
  transactionId: string;
  orderId: string;
  userId: string;
  channel: string;
  amountFen: number;
  pointsUnits: number;
  status: string;
  paidAt: string;
  confirmedAt: string;
  refundId?: string;
}
export interface PaymentPage {
  items: PaymentRecord[];
  total: number;
  page: number;
  size: number;
}
export interface Platform {
  billingEnabled: boolean;
  rechargeEnabled: boolean;
  pointsPerYuan: number;
  minRechargeFen: number;
  maxRechargeFen: number;
  reviewRequired: boolean;
  supportText: string;
  hotKeywords: string[];
  alarmFailures: number;
  alarmQueueMinutes: number;
}
export interface Review {
  jobId: string;
  kind: string;
  status: string;
  reason?: string;
  reviewer?: string;
  reviewedAt?: string;
}
export interface Profile {
  availableUnits?: number;
  source?: string;
  sources?: string[];
  lastLoginSource?: string;
  authProvider?: string;
  access?: {
    active: boolean;
    status: string;
    partnerId?: string;
    partnerName?: string;
    visitorOrigin?: "direct" | "scan" | "code" | "admin";
    message?: string;
  };
  nickname: string;
  name?: string;
  phone?: string;
  verifiedPhone?: string;
  phoneVerifiedAt?: string;
  bio?: string;
  disabled?: boolean;
  archived?: boolean;
  statusReason?: string;
}
export interface Daily {
  date: string;
  newUsers: number;
  activeUsers: number;
  jobs: number;
  succeeded: number;
  failed: number;
  paidFen: number;
  refundFen: number;
  revenueFen: number;
  paidOrders?: number;
  spentUnits?: number;
  pv?: number;
  uv?: number;
}
export interface KindStat {
  jobs: number;
  succeeded: number;
  failed: number;
  spentUnits: number;
  durationMs: number;
  timed: number;
}
export interface Breakdown {
  totalUsers: number;
  activeUsers: number;
  creatorUsers: number;
  payers: number;
  kinds: Record<string, KindStat>;
  hours: number[];
  weekdays: number[];
  ordersCreated: number;
  ordersPaid: number;
  pointsSold: number;
  channels: Record<string, { orders: number; amountFen: number }>;
  refunds: number;
  // Accounts the platform opened in the period.
  memberActivations: number;
  ownerActivations: number;
  providers: { id: string; name: string; activations: number }[];
  traffic?: Traffic;
  trafficByClient?: Record<string, Traffic>;
}
export interface APIStats {
  requests: number;
  errors: number;
  rejected: number;
  slow: number;
  avgMs: number;
  users: number;
}
export interface PeriodTotals {
  newUsers: number;
  activeUsers: number;
  jobs: number;
  succeeded: number;
  paidFen: number;
  refundFen: number;
  revenueFen: number;
  pv: number;
  uv: number;
  spentUnits?: number;
}
export interface Dashboard {
  rankings?: Rankings; // business/rankings.ts
  points?: PointStats;
  breakdown?: Breakdown;
  days: Daily[];
  // Per hour (date "HH:00"), only for the 1-day view.
  hours?: Daily[];
  // The period before, of the same length, for 较上期.
  previous?: PeriodTotals;
  models: {
    model: string;
    name: string;
    kind?: string;
    calls: number;
    succeeded: number;
    failed: number;
    pending: number;
    durationMs: number;
    timed: number;
    known: number;
    estimatedMicros: number;
  }[];
  events: Record<string, number>;
  period: number;
  // Request volume and errors from the operation log (when kept).
  api?: APIStats;
}
export const points = (units: number) =>
  new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 2 }).format(
    (units || 0) / 100,
  );
// Thousands separators like points, so large amounts read the same way.
const yuan = new Intl.NumberFormat("zh-CN", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});
export const money = (fen: number) => "¥" + yuan.format((fen || 0) / 100);
export const statuses: Record<string, string> = {
  created: "待支付",
  paid: "已支付",
  closed: "已关闭",
  refunding: "退款处理中",
  refunded: "已退款",
  pending: "待处理",
  processing: "处理中",
  abnormal: "需人工处理",
  succeeded: "已完成",
  approved: "已通过",
  rejected: "未通过",
};
// Badge tone for each business status; unknown states render neutral.
export const statusTones: Record<string, string> = {
  created: "queued",
  pending: "queued",
  refunding: "running",
  processing: "running",
  paid: "succeeded",
  succeeded: "succeeded",
  approved: "succeeded",
  abnormal: "failed",
  rejected: "failed",
};
export const ledgerLabels: Record<string, string> = {
  topup: "充值到账",
  admin_adjust: "管理员调整",
  job_hold: "任务预留",
  job_charge: "生成扣减",
  job_usage: "按量结算",
  job_release: "失败退回",
  refund_hold: "退款预留",
  refund_complete: "退款回收",
  refund_cancel: "退款关闭",
};
// Tag tones for categories that were plain text in tables.
export const ledgerTones: Record<string, Tone> = {
  topup: "success",
  admin_adjust: "info",
  job_hold: "warning",
  job_charge: "accent",
  job_usage: "info",
  job_release: "info",
  refund_hold: "warning",
  refund_complete: "danger",
  refund_cancel: "muted",
};
export const channels: Record<string, [string, Tone]> = {
  wechat_jsapi: ["微信支付", "success"],
  wechat_virtual: ["微信虚拟支付", "accent"],
};
export const kindNames: Record<string, string> = {
  image: "图片",
  video: "视频",
  chat: "Agent 对话",
  audio: "配音",
  mix: "混剪",
};
// How a user registered: scanning a QR code or typing its code.
export const joinMethod = (method?: string) =>
  method === "scan"
    ? "扫码登记"
    : method === "code"
      ? "输入码登记"
      : method === "direct"
        ? "普通注册"
        : "未记录";
// Role names: 分公司 → 一级服务商 → 二级服务商, and their 合伙人.
const roles: Record<string, string> = {
  visitor: "游客",
  branch: "分公司",
  s1: "一级服务商",
  s2: "二级服务商",
  member: "合伙人",
};
export const roleName = (role?: string) => roles[role || ""] || "服务商";
// The code a registration used ("" is a provider's 子账号开通码).
const codeKinds: Record<string, string> = {
  direct: "普通注册",
  promo: "推广码",
  s1: "一级服务商邀请码",
  s2: "二级服务商邀请码",
  bind: "负责人绑定码",
};
export const codeKindName = (kind?: string) =>
  codeKinds[kind || ""] || "合伙人开通码";
