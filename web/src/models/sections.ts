import type { Model } from "../api";
import { soundModel } from "./settings";

// The model's settings are edited one part at a time, each from its own row
// button, so a dialog only ever shows one concern.
export const modelSections = {
  basic: { button: "基础信息", title: "基础信息" },
  capabilities: { button: "生成能力", title: "生成能力" },
  prompt: { button: "提示词", title: "提示词配置" },
  pricing: { button: "定价", title: "积分定价" },
  status: { button: "状态", title: "状态与错误提示" },
} as const;
export type ModelSection = keyof typeof modelSections;

// Chat models are priced per token; 配音 has no pricing of its own, Seed Audio is priced per second;
// AI混剪 by the second of the cut (a row per target length).
export const sectionsFor = (model: Model) =>
  (Object.keys(modelSections) as ModelSection[]).filter(
    (key) =>
      key !== "pricing" ||
      ["image", "video", "chat", "mix"].includes(model.kind) ||
      soundModel(model),
  );

// Labels for the change summary of a model save.
export const modelFieldLabels: Record<string, string> = {
  description: "描述",
  icon: "图标",
  costUsd: "成本价（USD）",
  estSeconds: "预计耗时（秒）",
  videoTimeoutMinutes: "任务超时（分钟）",
  badges: "模型标签",
  modes: "生成方式",
  resolutions: "支持清晰度",
  ratios: "支持比例",
  qualities: "支持画质",
  hideQuality: "隐藏小程序画质选择",
  hideResolution: "隐藏小程序清晰度选择",
  durations: "支持时长",
  maxRefImages: "最大参考图数量",
  maxRefImageSizeMB: "参考图大小上限（MB）",
  refLimits: "参考素材限制",
  omniReferences: "全能参考素材",
  defaultPrompt: "默认提示词",
  ideas: "灵感提示词",
  maxPromptChars: "提示词字数上限",
  videoBillingMode: "视频计费方式",
  remakePreferred: "复刻优先",
  remakeReferenceEnabled: "一键复刻 · 参考复刻",
  remakeVideoEditEnabled: "一键复刻 · 视频编辑 / 复刻模式（含 Agent）",
  referenceVideoBillingEnabled: "参考视频计费",
  referenceVideoPricePercent: "参考视频价格比例",
  referenceVideoTotalEnabled: "参考视频总时长限制",
  referenceVideoTotalSeconds: "参考视频总时长上限（秒）",
  videoTokenPrices: "视频 token 单价（积分/百万 token）",
  priceMatrix: "积分定价",
  soundPrices: "声音单价（积分/秒）",
  pricePerRequestByResolution: "按次定价",
  tokenInputPrice: "输入单价（积分/千 token）",
  tokenOutputPrice: "输出单价（积分/千 token）",
  maxOutputTokens: "单次回复上限（token）",
  tokenCachedPrice: "缓存命中输入单价（积分/千 token）",
  peakPriceRate: "高峰时段倍数",
  errorHints: "错误提示映射",
  availabilityStatus: "运行状态",
  points: "基础积分",
  sort: "排序",
  published: "上架",
};
