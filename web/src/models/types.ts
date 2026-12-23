export interface ModelSettings {
  description?: string;
  icon?: string;
  costUsd?: string;
  estSeconds?: number;
  videoTimeoutMinutes?: number;
  badges?: { text: string; tone: "hot" | "new" | "info" }[];
  modes?: string[];
  resolutions?: string[];
  ratios?: string[];
  qualities?: string[];
  hideQuality?: boolean;
  hideResolution?: boolean;
  durations?: number[];
  maxRefImages?: number;
  maxRefImageSizeMB?: number;
  refLimits?: Record<string, number>;
  omniReferences?: Record<string, boolean>;
  defaultPrompt?: string;
  ideas?: string[];
  maxPromptChars?: number;
  videoBillingMode?: "duration" | "per_request";
  remakeReferenceEnabled?: boolean;
  remakePreferred?: boolean;
  remakeVideoEditEnabled?: boolean;
  referenceVideoBillingEnabled?: boolean;
  referenceVideoPricePercent?: number;
  // 参考视频总时长限制: the server refuses reference videos longer together.
  referenceVideoTotalEnabled?: boolean;
  referenceVideoTotalSeconds?: number;
  // 火山方舟 Seedance: points per million video tokens by output resolution.
  videoTokenPrices?: Record<string, { plain: number; withVideo: number }>;
  // 火山方舟 Seedream: points per input (reference) picture.
  refImagePrice?: number;
  // Seed Audio: points per second of each function.
  soundPrices?: Record<string, number>;
  priceMatrix?: Record<string, Record<string, number>>;
  pricePerRequestByResolution?: Record<string, number>;
  tokenInputPrice?: number;
  tokenOutputPrice?: number;
  maxOutputTokens?: number;
  tokenCachedPrice?: number; // unset: cache hits cost the input price
  peakPriceRate?: number;
  errorHints?: { contains: string; message: string }[];
  availabilityStatus?: "normal" | "maintenance";
}
