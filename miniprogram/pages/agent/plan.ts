import { modelChoices, modelSettings } from "../../services/creation/models";
import { referenceError, creationMode } from "../../services/creation/references";
import type { Plan } from "../../utils/agent-plan";
import type { Model, Row, Asset, Input } from "../../services/types";

const labelOf = (type: string) => (type.startsWith("image/") ? "图片" : "视频");

// The text a plan generates from (and 去编辑页精调 shows): its prompt, plus
// the shots — time, scene, material, 台词 — when the prompt does not already
// carry them (models often keep it short and leave the lines to the shots).
export function planPrompt(plan: Plan): string {
  if (!plan.shots.length) return plan.prompt;
  const covered = plan.shots.every((s) => !s.time || plan.prompt.includes(s.time.replace(/秒$/, "")));
  const spoken = plan.shots.every((s) => !s.line || plan.prompt.includes(s.line));
  // A shot's material the prompt never names would not be sent.
  const shown = plan.shots.every((s) => !s.asset || new RegExp(s.asset + "(?!\\d)").test(plan.prompt));
  if (covered && spoken && shown) return plan.prompt;
  const shots = plan.shots.map((s) => `${s.time ? s.time + "：" : ""}${s.scene}${s.asset ? `（用@${s.asset}）` : ""}${s.line ? `，台词：“${s.line}”` : ""}`);
  return `${plan.prompt}\n分镜：\n${shots.join("\n")}`;
}

// Only the materials the prompt mentions are sent, and a model numbers its
// references by what it receives. So the mentions are renumbered to match
// (the project's 图片2 alone becomes @图片1), and a mention of a material the
// project does not have loses its @ (listed as missing). A plain 图片1 (the
// @ dropped) is the project's picture too.
const mention = /(@\s*)?(图片|视频)\s*(\d+)(?!\d)(\s*[张个幅份条段秒组套])?/g;
// Without its @, 图片2张 is a count; @图片1 张开双臂 still names the picture.
const counted = (m: string[]) => !m[1] && !!m[4];
export function sentMaterials(prompt: string, assets: Row<Asset>[]) {
  const counts: Record<string, number> = {};
  const named = assets.map((a) => {
    const kind = labelOf(a.data.type);
    counts[kind] = (counts[kind] || 0) + 1;
    return { asset: a, kind, name: kind + counts[kind] };
  });
  const said = Array.from(prompt.matchAll(mention)).filter((m) => !counted(m)).map((m) => ({ at: !!m[1], name: m[2] + m[3] }));
  const used = named.filter((m) => said.some((s) => s.name === m.name));
  const missing = said.filter((s) => s.at && !named.some((m) => m.name === s.name)).map((s) => s.name);
  const renamed: Record<string, string> = {};
  const next: Record<string, number> = {};
  for (const m of used) renamed[m.name] = m.kind + (next[m.kind] = (next[m.kind] || 0) + 1);
  const text = prompt.replace(mention, (whole, at, kind: string, n: string, unit = "") => (counted([whole, at, kind, n, unit]) ? whole : (renamed[kind + n] ? "@" + renamed[kind + n] : kind + n) + unit));
  return { assets: used.map((m) => m.asset), prompt: text, missing: Array.from(new Set(missing)) };
}

// The generation request for a plan: the first model (in the admin's order)
// that takes the referenced materials, snapped to its nearest supported
// length and ratio.
// The models of the plan's kind taking its materials as the editor checks
// them (kinds, counts, sizes): the 确认生成 choices.
export function planModels(plan: Plan, models: Model[], assets: Row<Asset>[]) {
  const used = sentMaterials(planPrompt(plan), assets).assets;
  return modelChoices(models, plan.kind).filter((m) => !referenceError(m, used, true));
}

// chosen: the model picked on the plan card, else the first that fits.
export function planInput(plan: Plan, models: Model[], assets: Row<Asset>[], session: string, chosen = ""): Input {
  const sent = sentMaterials(planPrompt(plan), assets);
  const used = sent.assets;
  // Named but not in the project: never generate quietly without it.
  if (sent.missing.length) throw new Error(`方案用到的${sent.missing.join("、")}不在本项目素材里，请上传后让 Agent 重新出方案`);
  const fits = planModels(plan, models, assets);
  const model = fits.find((m) => m.id === chosen) || fits[0];
  const all = modelChoices(models, plan.kind);
  if (!model) throw new Error(all.length ? "暂无支持这些素材的模型：" + (referenceError(all[0], used, true) || "请减少素材引用后再试") : "暂无可用的生成模型");
  const want = plan.resolution || "";
  const s = modelSettings(model, { model: model.id, resolutionChosen: !!want, resolution: want, ratio: plan.ratio, duration: plan.kind === "video" ? plan.duration : 0, assets: used });
  const resolution = want && !same(s.resolution, want) ? nearestResolution(s.resolutions, want) || s.resolution : s.resolution;
  // Cut to the model's limit, the last shots and lines would be lost unseen.
  if (sent.prompt.length > s.maxPromptChars) throw new Error(`方案有 ${sent.prompt.length} 字，超过 ${model.name} 的 ${s.maxPromptChars} 字上限，请让 Agent 精简方案或换个模型`);
  return {
    kind: plan.kind, model: model.id, resolution, ratio: s.ratio, duration: plan.kind === "video" ? s.duration : 0,
    quality: s.quality, mode: creationMode(model, used), prompt: sent.prompt, assets: used.map((a) => a.id), sessionId: session,
  } as Input;
}

const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();
// 480p…1080p and 2K/4K by their height (1K ≈ 720p), so 1080p sits between
// 720p and 2K; an image model's 1K…4K compare the same way.
const height = (r: string) => {
  const m = /^(\d+)\s*([pk])$/i.exec(r);
  return m ? Number(m[1]) * (same(m[2], "k") ? 720 : 1) : 0;
};
function nearestResolution(options: string[], want: string) {
  const known = options.filter(height), gap = (r: string) => Math.abs(Math.log(height(r) / height(want)));
  return height(want) && known.length ? known.reduce((best, r) => (gap(r) < gap(best) ? r : best)) : "";
}

// What the model makes differently from the plan (a resolution, length or
// ratio it lacks becomes its nearest): said on the card and asked on 确认生成.
export function planChanges(plan: Plan, input: Input) {
  const was: string[] = [], now: string[] = [];
  if (plan.resolution && input.resolution && !same(input.resolution, plan.resolution)) was.push(plan.resolution), now.push(input.resolution.replace(/k$/, "K"));
  if (input.duration && input.duration !== plan.duration) was.push(plan.duration + " 秒"), now.push(input.duration + " 秒");
  if (input.ratio && input.ratio !== plan.ratio) was.push(plan.ratio + " 画幅"), now.push(/^\d+:\d+$/.test(input.ratio) ? input.ratio + " 画幅" : "自适应画幅");
  return was.length ? `所选模型不支持 ${was.join("、")}，将改用 ${now.join("、")}` : "";
}
