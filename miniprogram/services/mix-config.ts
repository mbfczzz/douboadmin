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
  pieces?: number[]; // 单段时长 and 画面变化 of 手动混剪 offered
  libraries?: { pieces: number[]; files: number; slices: number; links: boolean }; // 素材库 offered: 每段时长, what one holds, whether by 抖音 link
  captionPlaces?: string[]; // 字幕位置 offered
  postCopy?: boolean; // 标题、话题和团购文案 (POST /mix/copy)
  maxPlans?: number; // 看方案: versions at a time, at most
  maxVariants?: number; // 批量多版本: versions per submission, at most
  arrange?: boolean; // 按文案配画面 offered (视频理解 and a chat model set up)
  captionStyles?: string[]; // 字幕样式 offered
  post?: PostTools; // 后期 in one job; absent: not open
  toolSeconds?: number; // the longest video 声音, 配字幕 and 去字幕 take; absent: the longest of durations
  stills?: boolean; // a picture can be taken out of a video (POST /assets/{id}/frame); absent: an older server
}
// What 后期 can do besides cutting and joining (server core/post_steps.go).
export interface PostTools {
  erase?: boolean; // subtitles burned into the picture
  hear?: boolean; // subtitles of what is said
  dub?: boolean; // AI makes effects and music
  translate?: boolean;
  separate?: boolean;
  tight?: boolean; // cut the pauses out of what is said
  clean?: boolean; // the hiss under it down; one of these two: also 倒放, 镜像, 旋转, 淡入淡出
  voices?: string[];
}
