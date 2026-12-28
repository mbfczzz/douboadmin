import type { Row, Asset } from "../../services/types";
import type { MixConfig } from "../../services/mix-config";
import { boardState } from "./boards";
import { allLooks, lookNames } from "./looks";
import { varyState } from "./vary";
import { poolState } from "./pool-state";
export type { MixConfig } from "../../services/mix-config";
// Choices shown as tiles; values are what a mix job would send.
const choices = {
  styles: [
    { value: "clean", label: "自然剪辑", icon: "film", image: "" },
    { value: "rhythm", label: "快节奏", icon: "chart-bar", image: "" },
    { value: "cinematic", label: "电影色调", icon: "movie-clapper", image: "" },
  ],
  allLooks, // 混剪风格 the server may offer (looks.ts)
  lookNames,
  counts: [1, 3, 5, 10], // 批量多版本: how many versions one submission makes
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
  ...boardState,
  ...varyState,
  ...poolState,
  config: null as MixConfig | null,
  assets: [] as Array<Row<Asset> & { isImage: boolean }>,
  auto: false,
  brief: "",
  look: "",
  looks: [] as { value: string; label: string; art: string }[],
  lookArt: {} as Record<string, string>, // photo file name -> signed URL
  lookNote: "",
  lookInView: "", // the restored look's card, scrolled to
  demo: [] as string[], // the look's photos, played before materials are added
  aiDemo: [] as string[], // AI 来选's card without materials
  // The most one mix costs, its audio's part (配音 and what score.ts asks
  // for), the latter's and 看方案's (hundredths of a point; -1 unknown, price.ts).
  unit: -1, voiceUnit: -1, musicUnit: -1, previewUnit: -1,
  advanced: false,
  autoVoice: true,
  autoScore: false, // AI 配乐, when no music is uploaded (score.ts)
  autoCuts: false, // 转场音效
  musicNote: "",
  autoCaptions: true,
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
  musicId: "",
  musicIssue: "",
  musicLabel: "不使用背景音乐",
  loading: true,
  loadError: "",
  busy: false,
  uploading: false,
  restoring: false,
  restoreError: "",
};
