import { ask } from "./dialog";
import { knownModels } from "./model-names";
import { media } from "./media";
import type { DialogMedia } from "./dialog";
import type { Asset, Input, Model, Row } from "./types";

// Every picture or video is confirmed before it is made, free ones too, in
// one dialog: what will be made (生成参数) above what it costs (积分), and
// anything to heed (a length changed, a reference video limit) between.
export type BudgetDetails = {
  rows: { label: string; value: string; media?: DialogMedia[] }[];
  notes: string[];
  active?: () => boolean;
  chatCeiling?: number;
  confirmScript?: (units: number, perToken: boolean) => Promise<boolean>;
};
type Billing = { caption: string; amount?: string; rows: { label: string; value: string }[]; footer: string };

const KINDS = [["image", "图片"], ["video", "视频"], ["audio", "音频"]] as const;
const QUALITY: Record<string, string> = { low: "低", medium: "中", high: "高" };
const tenth = (n: number) => Math.ceil(n * 10) / 10;

// The model, length, resolution, ratio and quality sent, and the references
// as the page names them (each kind numbered on its own among `assets`: the
// editor's or the Agent project's); without `assets` only their count.
export function generationDetails(input: Input, models: Model[], assets?: Row<Asset>[]): BudgetDetails {
  const model = models.find((m) => m.id === input.model);
  // Never the model's id (a routing detail): a model no longer listed is unnamed.
  const rows: BudgetDetails["rows"] = [{ label: "模型", value: model?.name || "模型信息暂缺" }];
  if (input.kind === "video") rows.push({ label: "时长", value: input.duration ? input.duration + " 秒" : "由模型决定" });
  // A setting the model hides from the editor is not shown here either.
  if (input.resolution && !model?.settings?.hideResolution) rows.push({ label: "分辨率", value: input.resolution.replace(/k$/i, "K") });
  rows.push({ label: "比例", value: /^\d+:\d+$/.test(input.ratio || "") ? input.ratio : "自适应" });
  if (input.quality && !model?.settings?.hideQuality) rows.push({ label: "质量", value: QUALITY[input.quality.toLowerCase()] || input.quality });
  const ids = input.assets || []; // a job without references may carry none
  const sent = (assets || []).filter((a) => ids.includes(a.id));
  // Videos one per line with their length; pictures four to a line: a long
  // list wraps between names, never inside one.
  for (const [type, word] of KINDS) {
    const all = (assets || []).filter((a) => a.data.type.startsWith(type + "/"));
    const used = all.filter((a) => sent.includes(a));
    const timed = type === "video" || type === "audio"; // with their length, one per line
    const named = used.map((a) => word + (all.indexOf(a) + 1) + (timed && a.data.duration ? `（${tenth(a.data.duration)} 秒）` : ""));
    const lines = timed ? named : Array.from({ length: Math.ceil(named.length / 4) }, (_, i) => named.slice(i * 4, i * 4 + 4).join("、"));
    // Pictures and videos also small, each tapped to look at whole (videos: their cover).
    const shown = type === "audio" ? [] : used.map((a) => ({
      name: word + (all.indexOf(a) + 1),
      url: media(a.data.url || ""),
      thumb: media((type === "video" ? a.data.thumbnailUrl : a.data.thumbnailUrl || a.data.url) || ""),
      video: type === "video",
      note: type === "video" && a.data.duration ? tenth(a.data.duration) + " 秒" : "",
    })).filter((m) => m.url);
    if (named.length) rows.push({ label: "参考" + word, value: lines.join("\n"), ...(shown.length === used.length && shown.length ? { media: shown } : {}) });
  }
  if (!assets && ids.length) rows.push({ label: "参考素材", value: ids.length + " 个" });
  const notes: string[] = [];
  const videos = sent.filter((a) => a.data.type.startsWith("video/"));
  const limit = videos.length ? model?.referenceRules?.omni_ref?.video?.maxSeconds || 0 : 0;
  const unknown = videos.filter((a) => !a.data.duration).map((a) => "视频" + (assets!.filter((x) => x.data.type.startsWith("video/")).indexOf(a) + 1));
  // 火山方舟 Seedance counts the reference videos together.
  if (limit) notes.push(`${model!.name} 参考视频${model!.key?.startsWith("arkvideo:") ? "合计" : ""}最长 ${limit} 秒` + (unknown.length ? `，${unknown.join("、")} 的时长未读到，超过会被拒绝` : ""));
  const heard = sent.some((a) => a.data.type.startsWith("audio/")) ? model?.referenceRules?.omni_ref?.audio : undefined;
  if (heard?.maxSeconds) notes.push(`${model!.name} 参考音频每段至少 ${heard.minSeconds || 2} 秒，合计最长 ${heard.maxSeconds} 秒`);
  return { rows, notes };
}

// The dialog: 确认生成视频 / 图片, the points, 生成参数 and 积分, the notes.
export function confirmGeneration(input: Input, billing: Billing, details = generationDetails(input, knownModels())) {
  return ask({
    title: input.kind === "video" ? "确认生成视频" : "确认生成图片",
    caption: billing.caption,
    amount: billing.amount,
    unit: billing.amount ? "积分" : "",
    groups: [{ title: "生成参数", rows: details.rows }, ...(billing.rows.length ? [{ title: "积分", rows: billing.rows }] : [])],
    notes: details.notes,
    footer: billing.footer,
    confirmText: "确认生成",
    icon: input.kind === "video" ? "star" : "image",
  });
}
