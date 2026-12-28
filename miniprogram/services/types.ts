import type { MixBoard, MixPool } from "./mix-board";
export type { MixBoard, MixScene } from "./mix-board";
export interface NativeFailure {
  errCode?: number | string;
  errMsg?: string;
  err_code?: number | string;
  err_msg?: string;
}
export type PendingPayment = { id: string; owner: string; deferred?: boolean };
export type PendingJob = { fingerprint: string; key: string; input?: Input; sent?: number };
// An Agent reply's 创作方案 (see utils/agent-plan).
export interface Shot { time: string; scene: string; asset: string; line: string; thumb?: string }
// editVideo: the project video an edit plan changes (视频1), for 编辑模式;
// faceSwap: it replaces someone's face (a model that cannot edit may miss it);
// recast: made for 复刻模式, this way of it (the server's recast_mode).
export interface Plan extends FilmPlan { kind: "video" | "image"; title: string; duration: number; ratio: string; resolution?: string; prompt: string; shots: Shot[]; editVideo?: string; editPrompt?: string; faceSwap?: boolean; recast?: string; prefer?: string }
// A part of a long drama (server core/agent_film.go): which one, of how many
// (0: not said), and where its first picture was taken from the part before.
export interface FilmPlan { part?: number; parts?: number; film?: string; from?: string; fromAt?: number }
// A 后期 plan of videos already made: its whole job, submitted as it is.
// said: the words of its 旁白.
export interface PostPlan { title: string; steps: string[]; meta: string; said?: string; input: Input; made?: boolean }
// asks: quick revisions that fit this plan (utils/agent-plan planAsks); swaps:
// who becomes whom in the video it changes.
export type PlanView = Plan & { meta: string; lead: string; asks: string[]; join?: string; swaps?: { role: string; image: string }[] };
export interface ChatMessage {
  id: string;
  role: string;
  text: string;
  pending?: boolean;
  files?: string[]; // a user message's attachments (asset ids)
  streaming?: boolean; // a reply shown as it is written
  planning?: boolean; // …and it has started writing a plan
  failed?: boolean;
  prompt?: string; // the question a reply answers, for "重新编辑"
  lines?: { label: string; text: string; take?: string }[]; // take: a card to copy, one "row" or "tall" (utils/reply-lines)
  plan?: PlanView; // the reply's 创作方案 card
  post?: PostPlan; // …or its 后期 card
  gen?: Generation; // a generation from a plan
  latest?: boolean; // the newest plan, the one that can still generate
  copy?: string; // what 复制 puts on the clipboard
  next?: string[]; // its 「接下来：」 line: what the user may say next (buttons)
  version?: number; // 第 N 版 among the conversation's plans
  broken?: boolean; // the reply had a plan the app could not read (cut off or malformed)
}
// asset, picture: the finished video, or picture; part, parts: of a long drama;
// steps: what 后期 did, of: to which one video; titled: it has subtitles now;
// redo: the page that does it over (utils/reworked).
export interface Generation {
  status: string; progress: number; kind: string; thumb: string; error: string; count: number;
  asset?: string; picture?: string; part?: number; parts?: number; steps?: string; of?: string; stage?: string; titled?: boolean; redo?: string;
  unsure?: boolean; // a version of a video whose own making is not loaded: it may carry subtitles already
}
export interface JobPage {
  items: Job[];
  total: number;
  page: number;
  size: number;
}
export interface ResponseMeta {
  code?: string;
  error?: string;
  access?: { canBrowse?: boolean };
  activationRequired?: boolean;
}

export interface Row<T = Record<string, unknown>> {
  id: string;
  owner?: string;
  version: number;
  data: T;
  createdAt: string;
}
export interface Template {
	imageSlots?: { label: string; optional: boolean }[];
	selectableModels?: string[];
	inputHint?: string;
  model: string;
  resolution: string;
  ratio: string;
  duration: number;
  quality: string;
  mode: string;
  family: string;
  preview?: string;
  title: string;
  category: string;
  kind: string;
  cover: string;
  prompt: string;
  description: string;
  published: boolean;
  sort: number;
  requiredImages: number;
}
export interface Asset {
  sourceVideoId?: string; // original Douyin video, for the shared remake breakdown
  name: string;
  url: string;
  key: string;
  type: string;
  size: number;
  thumbnailUrl?: string; // signed small cover: a video's first frame, a picture scaled to 640
  duration?: number; // videos: seconds, measured on upload
  width?: number;
  height?: number;
}
// 后期 (server core/post.go): what is done to finished videos, in one job.
export interface PostEdit {
  clips: { asset: number; from?: number; to?: number }[];
  joint?: string;
  speed?: number;
  crop?: boolean;
  erase?: boolean;
  voice?: string; // kept of its own sound: vocal | backing | mute
  translate?: string;
  effects?: string;
  narration?: string;
  subtitles?: { position?: string; size?: string; lines?: { text: string; at: number; to: number }[] };
  title?: string;
  tight?: boolean; // the pauses in what is said cut out
  reverse?: boolean;
  flip?: boolean; // mirrored
  turn?: number; // 90 | 180 | 270, clockwise
  fades?: string; // in | out | both
  clean?: boolean; // the hiss down
  look?: string[]; // bright, vivid, warm… (server core/post_layers.go)
}
export interface Input {
  sessionId?: string; // Agent 创作项目
  revises?: string; // a chat turn this one edits and asks again
  about?: string; // the finished video a chat message is about (接着拍 tapped on it)
  part?: number; // of the project's long drama, for a video of it
	imageSlots?: number[];
  expectedCostUnits?: number;
  recastMode?: string; // 复刻模式: the way a plan asked for, on a model that has it
  voice?: string;
  purpose?: string;
  remakeOrigin?: { project: string; note?: string; refs?: Record<string, string> }; // a 一键复刻 begun in an Agent project
  feature?: string; // the 创作 preset it came from, for 功能使用 statistics
  sourceId?: string;
  // AI混剪 (kind "mix"): prompt is the 旁白 / 字幕 text, voice the 配音 voice.
  mix?: {
    style: string;
    look?: string; // of an automatic mix (pages/mix/state.ts allLooks)
    keepOriginalAudio: boolean;
    narration: boolean;
    ttsModel?: string;
    captions: boolean;
    transcribe?: boolean; // 语音转文字: subtitles of the videos' own speech
    arrange?: boolean; // 按文案配画面: each sentence over the shot that fits it
    trim?: boolean; // 去掉停顿和口癖 (with transcribe): the talk only
    captionStyle?: string; // classic | box | bold
    captionPlace?: string; // bottom | middle | top
    vary?: { piece?: number; order?: boolean; transitions?: boolean; filter?: boolean; zoom?: boolean; flip?: boolean }; // 手动混剪: left to chance
    pool?: MixPool; // a mix of a 素材库
    subtitles?: { position: string; size: string; times?: [number, number][] };
    removeSubtitles?: { trackOnly: true } | { x: number; y: number; width: number; height: number; start: number; end: number; trackOnly?: false };
    sound?: { action: string; voices?: string[]; language?: string; start?: number; stem?: string; full?: boolean };
    music?: string; // "asset:<id>", the user's own audio file
    musicVolume: number; // 0–1
    soundModel?: string; // makes what follows, or a sound edit's effect or music
    aiMusic?: boolean; // instead of music
    musicNote?: string;
    cutSounds?: boolean; // 转场音效
    batch?: string; // 批量多版本: the submission's versions share it (one 配音)
    variant?: number; // this version's place in it, from 0
    board?: MixBoard;
    unique?: boolean;
    post?: PostEdit;
    plans?: { count: number; groups?: number[] }; // a 看方案 task (kind "import", purpose "mixplan")
  };
  quality?: string;
  mode?: string;
  kind: string;
  prompt: string;
  model: string;
  resolution: string;
  ratio: string;
  duration: number;
  assets: string[];
  templateId?: string;
  style?: string;
  parentId?: string;
}
export interface Job {
  projectNo?: number; // stable position in this project, including earlier pages
  thumbnailUrl?: string;
  templateTitle?: string;
  costUnits?: number;
  billingState?: string;
  stage?: string;
  resultAssetId?: string;
  deleted?: boolean;
  modelName?: string;
  retryable?: boolean;
  id: string;
  userId: string;
  input: Input;
  status: string;
  progress: number;
  result?: string;
  results?: string[];
  error?: string;
  errorCode?: number;
  errorAction?: string;
  editable?: boolean;
  demo: boolean;
  attempts: number;
  createdAt: string;
  updatedAt: string;
}
export interface Model {
  key?: string;
  perRequest?: boolean; // 按次 at every length (the server's pricing): the editor starts at its longest
  recastModes?: string[]; // a 原片复刻 model's ways: listed under 复刻模式 (services/recast)
  resolutionByMode?: Record<string, string[]>;
  referenceRules?: Record<
    string,
    // maxSeconds: a reference video's longest, or audio's (each and together; minSeconds its shortest)
    Record<string, { minCount?: number; maxCount: number; maxSizeMB: number; maxSeconds?: number; minSeconds?: number; withOthers?: boolean }>
  >;
  icon?: string;
  settings?: {
    remakePreferred?: boolean;
    remakeReferenceEnabled?: boolean;
    remakeVideoEditEnabled?: boolean;
    hideQuality?: boolean;
    hideResolution?: boolean;
    defaultPrompt?: string;
    ideas?: string[];
    maxPromptChars?: number;
    maxRefImages?: number;
    maxRefImageSizeMB?: number;
    refLimits?: Record<string, number>;
    omniReferences?: Record<string, boolean>;
    referenceVideoTotalEnabled?: boolean; // 后台「参考视频总时长」: the videos together
    referenceVideoTotalSeconds?: number;
    description?: string;
    estSeconds?: number;
    badges?: { text: string; tone: string }[];
  };
  referenceTypes?: string[];
  durations?: number[];
  qualities?: string[];
  modes?: string[];
  id: string;
  name: string;
  kind: string;
  resolutions: string[];
  ratios: string[];
  demo: boolean;
}
export interface Config {
  remakeVideoEdit?: boolean;
  wechatPhoneLogin?: boolean;
  brandIcon?: string;
  uiArt?: Record<string, string>; // signed HTTPS addresses of media/ui-art pictures
  activationRequired?: boolean;
  completionTemplateId?: string;
  voiceInput?: boolean; // 按住说话 (豆包语音 configured on the server)
  extractAudio?: boolean; // 文案提取's 音频提取 (语音识别 and FFmpeg on the server)
  relayConfigured: boolean;
  mixAvailable: boolean;
  mixMessage?: string;
  demo: boolean;
  demoLogin: boolean;
  wechatLogin: boolean;
  models: Model[];
  categories: string[];
  storage: string;
}
export interface Profile {
  name?: string;
  phone?: string;
  verifiedPhone?: string;
  avatarId?: string;
  avatarUrl?: string;
  authProvider?: string;
  nickname: string;
  bio: string;
}
export interface Me {
  profile: Row<Profile>;
  works: number;
  running: number;
  favorites: number;
}
