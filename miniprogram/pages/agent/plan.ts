import { modelChoices, modelSettings } from "../../services/creation/models";
import { referenceError, creationMode } from "../../services/creation/references";
import type { Plan } from "../../utils/agent-plan";
import type { Model, Row, Asset, Input } from "../../services/types";
import type { ModelChoice } from "../create/editor-types";
import { generationDetails } from "../../services/generation-confirm";

const labelOf = (type: string) => (type.startsWith("image/") ? "图片" : type.startsWith("audio/") ? "音频" : "视频");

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
const mention = /(@\s*)?(图片|视频|音频)\s*(\d+)(?!\d)(\s*[张个幅份条段秒组套])?/g;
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

// The resolution a plan asks for; one without says the Agent's defaults
// (video 720p, picture 2K), not a model's lowest.
const wanted = (plan: Plan) => plan.resolution || (plan.kind === "video" ? "720p" : "2K");

// The settings a model would generate the plan with (its mode, by the
// materials sent: 全能参考 may offer fewer resolutions than 文生视频).
const settingsFor = (plan: Plan, model: ModelChoice, used: Row<Asset>[]) =>
  modelSettings(model, { model: model.id, resolutionChosen: true, resolution: wanted(plan), ratio: plan.ratio, duration: plan.kind === "video" ? plan.duration : 0, assets: used });

// The resolution a model would actually send for the plan: its own when it
// has the plan's, else the nearest (a model hiding resolution sends its default).
function sentResolution(plan: Plan, s: ReturnType<typeof settingsFor>) {
  const want = wanted(plan);
  return !same(s.resolution, want) ? nearestResolution(s.resolutions, want) || s.resolution : s.resolution;
}

// The project's names of its materials (图片1, 视频2), as the Agent and the user say them.
function projectNames(assets: Row<Asset>[]) {
  const counts: Record<string, number> = {}, names: Record<string, string> = {};
  for (const a of assets) names[a.id] = labelOf(a.data.type) + (counts[labelOf(a.data.type)] = (counts[labelOf(a.data.type)] || 0) + 1);
  return names;
}

// Why a model cannot make the plan at all ("" when it can): its references
// as the editor checks them (kinds, counts, sizes, reference video lengths),
// no resolution for the materials' mode. A prompt's length is left to the
// model to refuse.
function planProblem(plan: Plan, model: ModelChoice, sent: { assets: Row<Asset>[] }) {
  return referenceError(model, sent.assets, true) || settingsFor(plan, model, sent.assets).parameterError;
}

// The models that can make the plan: the 确认生成 choices, the best first.
export function planModels(plan: Plan, models: Model[], assets: Row<Asset>[]) {
  const sent = sentMaterials(planPrompt(plan), assets);
  const fits = modelChoices(models, plan.kind).filter((m) => !planProblem(plan, m, sent));
  const fit = new Map(fits.map((m) => [m.id, planFit(plan, m, sent.assets)]));
  return fits.map((m, i) => ({ m, i })).sort((a, b) => fit.get(b.m.id)! - fit.get(a.m.id)! || a.i - b.i).map(({ m }) => m);
}

// How well a model makes the plan as written: the length nearest the plan's
// first (exact best), then its resolution (in the materials' mode) and
// ratio; among equals the one of the shortest tier — its longest video, a
// model under 15 seconds counting as 15 (a 10-second plan goes to a
// 15-second model, a 30-second plan to a 30-second one) — then the admin's order.
export function planFit(plan: Plan, model: ModelChoice, used: Row<Asset>[] = []) {
  const s = settingsFor(plan, model, used);
  const video = plan.kind === "video";
  // A model listing no lengths makes one of its own: after any that lists them.
  const gap = video ? (s.durations.length ? Math.abs(s.duration - plan.duration) : 999) : 0;
  const resolution = same(sentResolution(plan, s), wanted(plan));
  return -gap * 1000 + (resolution ? 200 : 0) + (model.ratios.includes(plan.ratio) ? 100 : 0) - (video ? Math.max(15, ...s.durations) : 0);
}

// The model 确认生成 uses: the one picked on this plan's card, else the
// best, or the one last picked for this kind when it fits as well.
export function planChoice(plan: Plan, models: Model[], assets: Row<Asset>[], picked = "", remembered = "") {
  const used = sentMaterials(planPrompt(plan), assets).assets;
  const fits = planModels(plan, models, assets);
  const best = fits[0], last = fits.find((m) => m.id === remembered);
  const model = fits.find((m) => m.id === picked) || (last && best && planFit(plan, last, used) === planFit(plan, best, used) ? last : best);
  return { fits, model };
}

// chosen: the model 确认生成 uses (planChoice), else the best that fits.
export function planInput(plan: Plan, models: Model[], assets: Row<Asset>[], session: string, chosen = ""): Input {
  const sent = sentMaterials(planPrompt(plan), assets);
  const used = sent.assets;
  // Named but not in the project: never generate quietly without it.
  if (sent.missing.length) throw new Error(`方案用到的${sent.missing.join("、")}不在本项目素材里，请上传后让 Agent 重新出方案`);
  const fits = planModels(plan, models, assets);
  const model = fits.find((m) => m.id === chosen) || fits[0];
  // Why none: as the model taking the longest reference video says it, a
  // video named as the project names it (the plan may send only 视频2).
  const all = modelChoices(models, plan.kind).sort((a, b) => videoLimit(b) - videoLimit(a));
  if (!model) {
    if (!all.length) throw new Error("暂无可用的生成模型");
    const limit = videoLimit(all[0]), long = used.find((a) => a.data.type.startsWith("video/") && limit && (a.data.duration || 0) > limit);
    throw new Error("暂无能生成这版方案的模型：" + (long
      ? `${projectNames(assets)[long.id]} 时长 ${Math.ceil((long.data.duration || 0) * 10) / 10} 秒，${all[0].name} 最长只能参考 ${limit} 秒，请剪短后重新上传`
      : audioWhy(plan, all, sent, assets) || planProblem(plan, all[0], sent) || "请减少素材引用后再试"));
  }
  const s = settingsFor(plan, model, used);
  const resolution = sentResolution(plan, s);
  return {
    kind: plan.kind, model: model.id, resolution, ratio: s.ratio, duration: plan.kind === "video" ? s.duration : 0,
    quality: s.quality, mode: creationMode(model, used), prompt: sent.prompt, assets: used.map((a) => a.id), sessionId: session,
  } as Input;
}

// Audio sent and no model fits: as the model taking the most audio says it,
// each piece named as the project names it (a model numbers only what it gets).
function audioWhy(plan: Plan, all: ModelChoice[], sent: { assets: Row<Asset>[] }, assets: Row<Asset>[]) {
  const sounds = sent.assets.filter((a) => a.data.type.startsWith("audio/"));
  if (!sounds.length) return "";
  const most = (m: Model) => m.referenceRules?.omni_ref?.audio?.maxSeconds || 0;
  const hearing = all.filter(most).sort((a, b) => most(b) - most(a))[0];
  if (!hearing) return "现在没有能参考音频的模型，请让 Agent 去掉方案里的音频引用";
  const names = projectNames(assets);
  return planProblem(plan, hearing, sent).replace(/参考音频(\d+)/g, (w, n: string) => names[sounds[Number(n) - 1]?.id] || w);
}

const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();
const videoLimit = (m: Model) => m.referenceRules?.omni_ref?.video?.maxSeconds || 0;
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

// What 确认生成 will actually make, said before it does: on the card (spec)
// and in its confirm dialog (rows and notes, beside the points): the model,
// length, resolution, ratio, the pictures and videos sent as the project
// names them, the model's reference video limit, and what differs from the plan.
export function planDetails(plan: Plan, input: Input, models: Model[], assets: Row<Asset>[]) {
  const model = models.find((m) => m.id === input.model);
  const names = projectNames(assets);
  const base = generationDetails(input, models, assets); // the dialog's rows and limit, as 创作 says them
  const changes = planChanges(plan, input);
  const notes = [...(changes ? [changes + "，可取消后在方案卡片上换模型"] : []), ...base.notes];
  const sent = assets.filter((a) => input.assets.includes(a.id));
  const images = sent.filter((a) => labelOf(a.data.type) === "图片").map((a) => names[a.id]);
  const videos = sent.filter((a) => labelOf(a.data.type) === "视频");
  const audio = sent.filter((a) => labelOf(a.data.type) === "音频");
  const limit = videos.length ? videoLimit(model || ({} as Model)) : 0;
  const heard = audio.length ? model?.referenceRules?.omni_ref?.audio?.maxSeconds || 0 : 0;
  const total = model?.key?.startsWith("arkvideo:") ? "合计" : ""; // 火山方舟 counts the videos together
  const seconds = (a: Row<Asset>) => (a.data.duration ? `（${Math.ceil(a.data.duration * 10) / 10} 秒）` : "");
  const ratio = /^\d+:\d+$/.test(input.ratio) ? input.ratio : "自适应比例";
  const length = plan.kind !== "video" ? "" : input.duration ? input.duration + " 秒" : "时长由模型决定";
  const spec = [length, input.resolution.replace(/k$/, "K"), ratio].filter(Boolean).join(" · ");
  // The card names a few; the dialog lists them all.
  const few = (list: string[], unit: string) => (list.length > 4 ? `${list.slice(0, 3).join("、")} 等 ${list.length} ${unit}` : list.join("、"));
  const refs = [few(images, "张"), few(videos.map((a) => names[a.id] + seconds(a)), "个"), few(audio.map((a) => names[a.id] + seconds(a)), "段")].filter(Boolean);
  return { rows: base.rows, notes, changes, spec: spec + (refs.length ? " · 参考 " + refs.join("、") : "") + (limit ? ` · 参考视频${total}上限 ${limit} 秒` : "") + (heard ? ` · 参考音频合计上限 ${heard} 秒` : "") };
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
