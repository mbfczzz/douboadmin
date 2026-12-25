import type { Row, Asset, Plan, PlanView, PostPlan, Shot } from "../services/types";
import { longestVideo } from "../services/model-names";
import { collect, matches } from "./compat";
import { isPost, joinNote, partName, readFilm, readPost } from "./post-plan";
export type { Plan, PlanView } from "../services/types";

// A reply ends with a ```plan JSON block (core.agentContract). The text
// before it is shown as the reply; the plan becomes a card that generates.
// Models drift from the contract, so this also takes ```json blocks that
// carry a prompt, the last of several blocks, trailing commas, Chinese
// values (视频 / 竖屏 / 15秒 / @图片1), and a reply cut off inside the
// block (reported as broken rather than shown as code).

const fences = /```(plan|json)?\s*\n?([\s\S]*?)```/g;
function str(v: unknown, n: number) {
  if (typeof v !== "string" && typeof v !== "number") return "";
  const text = String(v).trim();
  return text.length <= n ? text : Array.from(text).slice(0, n).join("");
}
const RATIOS: Record<string, string> = { 竖屏: "9:16", 竖版: "9:16", 横屏: "16:9", 横版: "16:9", 方形: "1:1", 正方形: "1:1" };

// An edit (编辑模式) follows the original's length and frame: not the plan's.
export const planMeta = (p: Plan) => (p.editVideo ? ["视频", "编辑" + p.editVideo, p.resolution]
  : [p.kind === "image" ? "图片" : partName(p) || "视频", p.kind === "video" ? p.duration + " 秒" : "", p.ratio, p.resolution]).filter(Boolean).join(" · ");

// Copy the same prompt used by editing and generation, including material roles.
export function planText(p: Plan) {
  return `【${p.title}】${planMeta(p)}\n${planPrompt(p)}`;
}

export function normalizeRefs(text: string) {
  return text.replace(/[@＠]+\s*(图片?|视频|音频)\s*([\d０-９]+)/g, (_, kind, n: string) =>
    "@" + (kind === "图" ? "图片" : kind) + n.replace(/[０-９]/g, d => String(d.charCodeAt(0) - 65296)));
}

// "@图片 1"、"图片1、图片2" → "图片1" (the first one named).
const assetName = (v: unknown) => {
  const m = /(图片|视频|音频)\s*(\d+)/.exec(normalizeRefs(str(v, 40)));
  return m ? m[1] + m[2] : "";
};
// "1080P" / "1080" → 1080p, "2k" → 2K; anything else is the model's default.
const resolutionOf = (v: unknown) => {
  const m = /^(\d{3,4})\s*p?$|^(\d)\s*k$/i.exec(str(v, 8));
  return m ? (m[1] ? m[1] + "p" : m[2] + "K") : "";
};
const ratioOf = (v: unknown) => {
  const s = str(v, 8).replace("：", ":");
  return /^\d{1,2}:\d{1,2}$/.test(s) ? s : RATIOS[s] || "9:16";
};

// Quick revisions under a plan, from what it is: a picture gets picture
// changes (no 秒 or 开场), a video its length and opening; the orientation
// offered is always the one it is not yet.
export function planAsks(plan: Plan, swaps: PlanView["swaps"] = []): string[] {
  const wide = plan.ratio === "16:9" || plan.ratio === "4:3" || plan.ratio === "21:9";
  if (plan.kind === "image") return ["换一个构图", "换一种画风", wide ? "改成竖版 9:16" : "改成横版 16:9"];
  if (plan.editVideo) return [...(swaps.length ? swaps.slice(0, 2).map((s) => "上传" + s.role + "的新照片") : ["上传新的参考图"]), "背景也换一个", "不要字幕"];
  if (plan.part) return ["这段节奏再快一点", "台词再自然一点", "结尾留个悬念"]; // its length and frame are the drama's
  return [plan.duration > 10 ? "缩短到 10 秒" : "加长到 15 秒", "换一个开场", wide ? "改成竖屏" : "改成横屏"];
}

// The video model is told the timeline (0-3秒 … 15-18秒), so a timeline from
// 0 decides the length over a duration the model left unchanged.
const span = /(\d+(?:\.\d+)?)\s*(?:秒|s)?\s*[-–—~～至到]\s*(\d+(?:\.\d+)?)\s*(?:秒|s)/gi;
const ranges = (text: string) => matches(text, span).map(([, from, to]) => [Number(from), Number(to)]);
// Without its @, 图片2张 is a count; @图片1 张开双臂 names the picture.
export const mention = /([@＠]+\s*)?(图片|视频|音频)\s*(\d+)(?!\d)(\s*[张个幅份条段秒组套])?/g;
export const counted = (m: string[]) => !m[1] && !!m[4];

// Older plans may leave shots, lines or material references out of the prompt.
// Add just the missing details so a shot's shorthand cannot restate a complete scene.
export function planPrompt(plan: Plan, reference = false): string {
  if (plan.kind === "image" || !plan.shots.length) return plan.prompt;
  const timed = new Set(ranges(plan.prompt).map((pair) => pair.join("-")));
  // Current plans put timing in the preview only. Repeating the shot's
  // single thumbnail as a whole-scene reference can swap subject roles.
  const edit = /编辑\s*[@＠]?\s*视频\s*\d+/.test(plan.prompt);
  const named = new Set(matches(plan.prompt, mention).filter((m) => !counted(m)).map((m) => m[2] + m[3]));
  // A prompt shorter than its shots is only a summary: the shots go along
  // (as 镜头1…, never with seconds).
  // An edit or one continuous take is never split into shots (core/agent_scenes.go).
  const whole = (edit && !reference) || /一镜到底|不切镜|连续长镜头/.test(plan.prompt);
  const summary = !whole && !timed.size && Array.from(plan.prompt).length < plan.shots.reduce((n, s) => n + Array.from(s.scene || "").length, 0);
  // A prompt without 镜头1… has no shot to point at: a missing material comes with its scene.
  const numbered = /镜头\s*[一二三四五六七八九十\d]+/.test(plan.prompt);
  const extra = collect(plan.shots, ({ time, scene, asset, line }, i) => {
    const [range] = ranges(time);
    // No 0-3秒 in the prompt (the current contract: one paragraph, or 镜头1…):
    // its shots' times are the preview's only; just what it left out is added.
    const ordered = !timed.size;
    const covered = !summary && (ordered || !time || (range ? timed.has(range.join("-")) : plan.prompt.includes(time)));
    const missingAsset = !edit && asset && !named.has(asset);
    const missingLine = line && !plan.prompt.includes(line);
    if (covered && !missingAsset && !missingLine) return [];
    const unplaced = missingAsset && ordered && !numbered && !whole;
    const visual = (covered && (time || ordered) && !unplaced ? "" : scene) + (asset && (!edit || named.has(asset)) && (!covered || missingAsset) ? `（用@${asset}）` : "");
    const detail = [visual, missingLine ? `台词：“${line}”` : ""].filter(Boolean).join("，");
    // 镜头N where the prompt or the added list has shots to count; a lone
    // material for a plain paragraph comes with its scene instead.
    const label = !ordered ? time : numbered || whole || summary ? "镜头" + (i + 1) : "";
    return detail ? [label ? `${label}：${detail}` : detail] : [];
  });
  return extra.length ? `${plan.prompt}\n分镜：\n${extra.join("\n")}` : plan.prompt;
}

function timeline(text: string) {
  const spans = ranges(text);
  return spans.length > 1 && spans.some(([from]) => from === 0) ? Math.ceil(Math.max(...spans.map(([, to]) => to))) : 0;
}

function readBody(body: string): Record<string, unknown> | undefined {
  try {
    return JSON.parse(body);
  } catch {
    // Repair trailing JSON commas without changing quoted copy such as "[A,]".
    try {
      return JSON.parse(body.replace(/"(?:[^"\\]|\\.)*"|,\s*(?=[}\]])/g, (s) => s[0] === "," ? "" : s));
    } catch {
      return undefined;
    }
  }
}

function parsePlan(v: Record<string, unknown>): PlanView | undefined {
  const prompt = normalizeRefs(str(v?.prompt, 20000)); // core.MaxPlanPromptChars
  if (!prompt) return undefined;
  const shots: Shot[] = (Array.isArray(v.shots) ? v.shots : []).slice(0, 12).map((s: Record<string, unknown>) => ({
    time: str(s?.time, 12), scene: str(s?.scene, 400), asset: assetName(s?.asset), line: str(s?.line, 300),
  })).filter((s) => s.scene || s.line);
  const kind = v.kind === "image" || v.kind === "图片" ? "image" : "video";
  const said = timeline([prompt, ...shots.map((s) => s.time)].join("\n")) || parseInt(str(v.duration, 8), 10) || 15;
  // No longer than the video models make (模型管理), 120 s at most before
  // the config is read (server core.MaxVideoSeconds).
  const duration = Math.min(longestVideo() || 120, Math.max(1, said));
  const plan: Plan = { kind, title: str(v.title, 20) || "创作方案", duration, ratio: ratioOf(v.ratio), resolution: resolutionOf(v.resolution), prompt, shots };
  // 编辑模式 (pages/agent/edit-mode): only a plan the server wrote in it.
  const edits = kind === "video" && v.editMode === true ? assetName(v.editVideo) : "";
  if (kind === "video" && !edits) Object.assign(plan, readFilm(v));
  if (edits.startsWith("视频")) plan.editVideo = edits;
  if (plan.editVideo && typeof v.recast === "string" && /^[a-z_]{3,24}$/.test(v.recast)) plan.recast = v.recast;
  // The way it is best made, by the server: its card opens on it.
  if (plan.recast || plan.editVideo && (v.prefer === "edit" || v.prefer === "ref")) plan.prefer = plan.recast ? "recast" : v.prefer as string;
  const faces = (v.faceReplacement as { faces?: unknown } | undefined)?.faces;
  let swaps: PlanView["swaps"];
  if (kind === "video" && Array.isArray(faces) && faces.length) {
    if (plan.editVideo) {
      plan.faceSwap = true;
      swaps = faces.slice(0, 6).map((f) => ({ role: str(f?.role, 12), image: assetName(f?.image) })).filter((s) => s.role && s.image);
    }
    if (typeof v.editPrompt === "string" && v.editPrompt.length <= 20000)
      plan.editPrompt = normalizeRefs(v.editPrompt.trim());
  }
  // A part that goes on from another shows the picture it starts from.
  const first = assetName(prompt.match(/[@＠](?:图片|视频)\d+/)?.[0]), shown = shots.find((s) => s.asset)?.asset;
  const join = joinNote(plan);
  return { ...plan, meta: planMeta(plan), lead: (plan.from ? first || shown : shown || first) || "", asks: planAsks(plan, swaps), ...(join ? { join } : {}), ...(swaps ? { swaps } : {}) };
}

export function splitReply(text: string): { text: string; plan?: PlanView; post?: PostPlan; broken?: boolean } {
  const blocks: { start: number; end: number; body: string }[] = [];
  fences.lastIndex = 0;
  for (let m = fences.exec(text); m; m = fences.exec(text)) {
    if (m[1] === "plan" || /"prompt"\s*:/.test(m[2])) blocks.push({ start: m.index, end: m.index + m[0].length, body: m[2] });
  }
  let rest = text;
  for (const b of blocks.slice().reverse()) rest = rest.slice(0, b.start) + rest.slice(b.end); // every plan block leaves the prose
  // Cut off inside an unclosed block (the reply hit its length limit).
  const open = rest.lastIndexOf("```");
  if (open >= 0 && /^```(plan|json)/.test(rest.slice(open)) && (rest.slice(open).match(/```/g) || []).length === 1)
    return { text: rest.slice(0, open).trim(), broken: true };
  const last = blocks[blocks.length - 1];
  if (!last) return { text };
  const fields = readBody(last.body), prose = rest.trim();
  const post = fields && isPost(fields) ? readPost(fields) : undefined;
  if (post) return { text: prose, post };
  const plan = fields && !isPost(fields) ? parsePlan(fields) : undefined;
  return plan ? { text: prose, plan } : { text: prose, broken: true };
}

// Reply prose without Markdown marks the chat does not render.
// Tables become "A · B · C" lines, links keep their text and address,
// code keeps its content without fences or backticks.
const tableRule = /^[ \t]*\|?[ \t]*:?-{3,}:?[ \t]*(\|[ \t]*:?-{3,}:?[ \t]*)*\|?[ \t]*$/gm;
export const plainReply = (text: string) =>
  text
    .replace(/\r\n?/g, "\n")
    .replace(/<br\s*\/?>/gi, "\n")
    .replace(/```[a-zA-Z]*[ \t]*\n?/g, "")
    .replace(tableRule, "")
    .replace(/^[ \t]*\|(.+?)\|?[ \t]*$/gm, (_, row: string) => row.split("|").map((c) => c.trim()).filter(Boolean).join(" · "))
    .replace(/\[([^\]\n]+)\]\((https?:\/\/[^)\s]+)\)/g, "$1（$2）")
    .replace(/`([^`\n]+)`/g, "$1")
    .replace(/^[ \t]*>[ \t]?/gm, "")
    .replace(/^[ \t]*(?:\*{3,}|_{3,})[ \t]*$/gm, "")
    .replace(/\*\*(.+?)\*\*/g, "$1")
    .replace(/__(.+?)__/g, "$1")
    .replace(/^(?:#{1,6}[ \t]+|#{2,6})/gm, "") // not a #话题
    .replace(/^\s*[-*+]\s+/gm, "· ")
    .replace(/\n{3,}/g, "\n\n")
    .trim();

// "图片2" → the project's second picture (numbered per type, in order).
export function materialFor(name: string, assets: Row<Asset>[]) {
  const m = /^(图片|视频|音频)(\d+)$/.exec(name);
  if (!m) return undefined;
  const type = { 图片: "image/", 视频: "video/", 音频: "audio/" }[m[1]]!;
  return assets.filter((a) => a.data.type.startsWith(type))[Number(m[2]) - 1];
}
