// GET /mix/config: AI混剪, rendered on the server (server api/mix.go).
export interface MixConfig {
  enabled: boolean;
  autoFilm?: boolean;
  storyboard?: boolean;
  planQueue?: boolean; // 看方案 runs as a task (任务队列)
  looks?: string[]; // 混剪风格 offered
  distinctBatch?: boolean;
  autoMusic?: boolean;
  message?: string;
  model?: { id: string; durations: number[]; resolutions: string[]; ratios: string[] };
  voiceModels?: { id: string; name: string; voices: string[] }[];
  soundModel?: { id: string; name: string; rate: number; watchRate: number; effectSeconds: number; cutSeconds: number }; // AI 配乐 / 音效 offered; points a second
  soundTools?: Record<string, { id: string; name: string; rate: number }>; // translate / separate by AI
  translateLanguages?: string[]; // of translate by AI, soundLanguages first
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
