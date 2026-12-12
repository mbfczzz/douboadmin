import type { Row, Asset } from "../../services/types";
// GET /mix/config: AI混剪, rendered on the server (server api/mix.go).
export interface MixConfig {
  enabled: boolean;
  message?: string;
  model?: { id: string; durations: number[]; resolutions: string[]; ratios: string[] };
  voiceModels?: { id: string; name: string; voices: string[] }[];
  scriptLimit?: number;
  transcribe?: boolean; // 语音转文字 offered (火山语音识别 set up)
  subtitles?: boolean;
  removeSubtitles?: boolean;
  soundSkills?: { id: string; name: string; icon: string; hint: string }[];
  soundLanguages?: string[];
  maxDialogueLines?: number;
  rewrite?: boolean; // AI 改写文案 offered (a chat model set up)
  maxVariants?: number; // 批量多版本: versions per submission, at most
  arrange?: boolean; // 按文案配画面 offered (视频理解 and a chat model set up)
  captionStyles?: string[]; // 字幕样式 offered
}
// Choices shown as tiles; values are what a mix job would send.
const choices = {
  styles: [
    { value: "clean", label: "自然剪辑", icon: "film", image: "" },
    { value: "rhythm", label: "快节奏", icon: "chart-bar", image: "" },
    { value: "cinematic", label: "电影色调", icon: "movie-clapper", image: "" },
  ],
  counts: [1, 3, 5], // 批量多版本: how many versions one submission makes
  captionLooks: [
    { value: "classic", label: "白字黑边" },
    { value: "box", label: "黑底白字" },
    { value: "bold", label: "黄色大字" },
  ],
  ratios: [
    { value: "9:16", shape: "portrait" },
    { value: "16:9", shape: "wide" },
    { value: "1:1", shape: "square" },
  ],
  // 语音转文字 and 按文案配画面 show only where offered (AI 改写文案 is a link).
  features: [
    { field: "transcribe", label: "语音转文字", glyph: "mic" },
    { field: "narration", label: "AI 配音", glyph: "voice" },
    { field: "captions", label: "自动字幕", glyph: "subtitle" },
    { field: "arrange", label: "按文案配画面", glyph: "video" },
  ],
};
export const mixState = {
  ...choices,
  config: null as MixConfig | null,
  assets: [] as Array<Row<Asset> & { isImage: boolean }>,
  script: "",
  scriptBefore: "", // what AI 改写 replaced, for 撤销
  rewriting: false,
  style: "clean",
  ratio: "9:16",
  resolution: "720p",
  duration: 30,
  durations: [30] as number[], // the lengths offered; the slider picks one
  durationIndex: 0,
  count: 1,
  scriptLimit: 1000,
  transcribe: false,
  trim: false, // 去掉停顿和口癖 (with 语音转文字)
  captionStyle: "classic",
  arrange: false,
  narration: false,
  captions: false,
  // Mirrors the feature flags for the tiles (WXML can't index data).
  on: { transcribe: false, narration: false, captions: false, arrange: false } as Record<string, boolean>,
  keepOriginalAudio: true,
  musicVolume: 20,
  voices: [] as string[],
  voiceIndex: 0,
  selectedVoice: "",
  ttsModel: "",
  modelNames: [] as string[],
  modelIndex: 0,
  musicNames: ["不使用背景音乐"],
  musicIndex: 0,
  musicId: "",
  musicLabel: "不使用背景音乐",
  loading: true,
  loadError: "",
  busy: false,
  uploading: false,
  restoring: false,
  restoreError: "",
};
