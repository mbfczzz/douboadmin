import type { Row, Asset } from "../../services/types";
import type { ModelChoice } from "./editor-types";
import { RECAST_WAYS } from "../../services/recast";

export const creationData = {
  manualEdit: false,
  // 复刻模式 (services/recast): an edit by a 原片复刻 model, with the way it works.
  recast: false,
  recastOn: false, // such a model is on offer: its tab shows
  recastWay: "",
  recastNames: RECAST_WAYS,
  agentReference: false,
  maxPromptChars: 20000,
  maxReferences: 0,
  // 录音 (a reference audio): open, and its longest and shortest, seconds;
  // an audio reference tapped opens it to listen to (recordSrc, its length)
  // and 重录 replaces that one (recordReplace: its id).
  recordOpen: false,
  recordMax: 15,
  recordMin: 2,
  recordSrc: "",
  recordLength: 0,
  recordReplace: "",
  kind: "video",
  sessionId: "",
  original: {} as Record<string,string>,
  runningTasks: 0,
  prompt: "",
  hasPrompt: false,
  promptOptimize: false, // 优化提示词 offered: a chat model is on (optimize.ts)
  optimizing: false,
  promptBefore: "", // what 优化提示词 replaced, for 撤销
  promptAfter: "",
  allowImage: false,
  allowVideo: false,
  allowAudio: false,
  sourceArt: { image: "", video: "", audio: "" }, // filled by showArt
  model: "",
  modelIndex: 0,
  modelName: "正在加载模型",
  availableModels: [] as ModelChoice[],
  videoPlaceholder: "描述主体、动作和镜头，\n也可以先添加参考素材。",
  imagePlaceholder: "描述主体、构图和画面风格，\n也可以先添加参考图片。",
  resolution: "",
  resolutionChosen: false,
  resolutions: [] as string[],
  ratio: "9:16",
  ratios: [] as string[],
  duration: 0,
  durationChosen: false, // set by the user (or a draft, a case): kept across models
  durations: [] as number[],
  durationIndex: 0,
  quality: "",
  qualityChosen: false,
  qualities: [] as string[],
  qualityNames: {} as Record<string, string>,
  assets: [] as (Row<Asset> & { isImage: boolean; isVideo?: boolean })[],
  busy: false,
  uploading: false,
  showModels: false,
  modelMenuHeight: 240,
  modelMenuUp: false,
  assetsOpen: false,
  mentionOpen: false,
  mentionReady: false,
  mentionPrefix: "",
  mentionStyle: "left:24px;top:180px;width:248px;max-height:164px",
  promptFocus: false,
  keyboardHeight: 0,
  mentionItems: [] as { id: string; url: string; label: string }[],
  viewerOpen: false,
  viewerIndex: 0,
  viewerItems: [] as { id: string; url: string; label: string }[],
  paramsOpen: false,
  expanded: false,
  expandedTop: 0,
  restoring: false,
  restoreError: "",
  modelsLoading: true,
  modelError: "",
  parameterError: "",
  quoteUnits: null as number | null,
  quoteBusy: false,
  quoteError: false,
  quoteText: "正在加载积分…",
  quoteMode: "",
  quoteRate: "",
  // Feature presets (feature.ts); empty in the plain editor.
  feature: "",
  featureTitle: "",
  featureTip: "",
  featurePlaceholder: "",
  featureScript: false,
  featureFixed: false, // its prompt is written for the user: no 清空, no 优化提示词
  featureOptions: [] as { key: string; label: string; values: { label: string }[] }[],
  featureChoice: {} as Record<string, number>,
  scriptBusy: false,
  featureUpload: "", // the big picture entry's label (剧情带货 / 探店 / 证件照)
  featureCases: [] as { id: string; cover: string; title: string; seconds: number }[], // 模板案例
  caseFilling: false, // 做同款 is fetching the case's picture
  scriptModels: [] as { id: string; label: string }[], // AI写剧本's chat models (model-picker)
  scriptModel: "",
  remakeSource: null as { title: string; text: string; duration: number } | null, // 一键复刻's original
};
