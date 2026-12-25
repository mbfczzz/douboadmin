import { request } from "../../utils/api";
import { materialFor } from "../../utils/agent-plan";
import { modelChoices, modelSettings } from "../../services/creation/models";
import { referenceError } from "../../services/creation/references";
import { RequestError } from "../../services/errors";
import { modePrompt, sentMaterials, nearestResolution } from "./plan";
import type { EditOptions } from "../../services/hot-import";
import type { Model, Row, Asset, Input, Plan } from "../../services/types";
import type { ModelChoice } from "../create/editor-types";
import { isRecast, recastWays, sentWay, RECAST_WAYS } from "../../services/recast";

// 编辑模式: a plan that edits a project video (its editVideo) is made by the
// relay's native video editing when a model can (the server lists them per
// video), keeping the original's movements, camera and rhythm. Otherwise
// it is made as before, from the video as a reference.
export type Edit = { source: Row<Asset>; options: EditOptions };
// failed: the server could not say now (not "no model can"): ask again.
export type EditLook = { edit?: Edit; failed?: boolean };

const cache = new Map<string, { at: number; options?: EditOptions }>();
const asking = new Map<string, Promise<EditOptions | undefined>>();

// The project video the plan edits, when it is an MP4 of the project.
export function editSource(plan: Plan, assets: Row<Asset>[]) {
  if (plan.kind !== "video" || !plan.editVideo) return undefined;
  const a = materialFor(plan.editVideo, assets);
  return a?.data.type === "video/mp4" ? a : undefined;
}

// The models able to edit it now (a minute's cache, one request at a time
// per video). An older server (404) has none; a failed look keeps the last
// answer if there is one, else says it failed.
export async function loadEdit(plan: Plan, assets: Row<Asset>[]): Promise<EditLook> {
  const source = editSource(plan, assets);
  if (!source) return {};
  const hit = cache.get(source.id);
  let options = hit && Date.now() - hit.at < 60000 ? hit.options : undefined;
  let failed = false;
  if (!hit || Date.now() - hit.at >= 60000) {
    let pending = asking.get(source.id);
    if (!pending) {
      pending = request<EditOptions>("/agent/edit-options/" + encodeURIComponent(source.id)).then((o) => {
        cache.set(source.id, { at: Date.now(), options: o });
        return o;
      }, (e) => {
        if (e instanceof RequestError && e.status === 404) cache.set(source.id, { at: Date.now() }); // no 编辑模式 here
        throw e;
      }).finally(() => asking.delete(source.id));
      asking.set(source.id, pending);
    }
    try {
      options = await pending;
    } catch (e) {
      if (e instanceof RequestError && e.status === 404) options = undefined; // an older server: no 编辑模式
      else if (hit?.options) options = hit.options; // the last answer while the server cannot say
      else failed = true;
    }
  }
  const usable = options && options.seconds > 0 && Object.keys(options.models || {}).length;
  return usable ? { edit: { source, options: options! } } : { failed };
}

// Why a model cannot make this edit ("" when it can): the plan sends the
// source video only (no other video or audio); its pictures within the
// relay's and the model's own limits; a length, resolution and prompt the
// edit allows (with room for the line the server may add: no subtitles).
export function editProblem(plan: Plan, model: ModelChoice, assets: Row<Asset>[], edit: Edit) {
  return editInputOr(plan, model, assets, "", edit).problem;
}

export function editInput(plan: Plan, model: ModelChoice, assets: Row<Asset>[], session: string, edit: Edit): Input | undefined {
  return editInputOr(plan, model, assets, session, edit).input;
}

function editInputOr(plan: Plan, model: ModelChoice, assets: Row<Asset>[], session: string, edit: Edit): { input?: Input; problem: string } {
  const { source, options } = edit;
  const sent = sentMaterials(modePrompt(plan, "edit"), assets);
  const kind = (a: Row<Asset>, t: string) => a.data.type.startsWith(t + "/");
  const videos = sent.assets.filter((a) => kind(a, "video")), images = sent.assets.filter((a) => kind(a, "image"));
  const used = [source, ...images];
  const fail = (problem: string) => ({ problem });
  if (sent.missing.length || videos.length !== 1 || videos[0].id !== source.id) return fail("方案里的原片与要编辑的视频不一致");
  if (sent.assets.some((a) => kind(a, "audio"))) return fail("编辑模式不能带音频");
  if (!(model.id in options.models)) return fail("所选模型不支持编辑模式");
  if (images.length > options.models[model.id]) return fail(`编辑模式最多用 ${options.models[model.id]} 张替换图`);
  if (recastWays(model, options.recastModes).length && !images.length) return fail("复刻模式要带一张参考图，请让 Agent 在方案里用上要换上去的图片");
  const mb = options.imageSizeMB?.[model.id];
  if (mb && images.some((a) => (a.data.size || 0) > mb * 1024 * 1024)) return fail(`替换图超过编辑模型的 ${mb}MB 上限`);
  if (!model.durations?.includes(options.seconds)) return fail(`所选模型不支持原片的 ${options.seconds} 秒`);
  const why = referenceError(model, used, true); // the model's own reference rules, as the server checks them
  if (why) return fail(why);
  const allowed = options.resolutions?.[model.id];
  const resolutions = allowed ? model.resolutions.filter((r) => allowed.some((a) => a.toLowerCase() === r.toLowerCase())) : model.resolutions;
  if (allowed && !resolutions.length) return fail("所选模型没有可编辑的清晰度");
  const want = plan.resolution || "720p";
  const resolution = resolutions.find((r) => r.toLowerCase() === want.toLowerCase()) || nearestResolution(resolutions, want) || resolutions[0] || "";
  const s = modelSettings({ ...model, resolutions }, { model: model.id, resolutionChosen: true, resolution, ratio: "", duration: options.seconds, assets: used });
  if (s.parameterError) return fail(s.parameterError);
  // The server already included the subtitle choice in editPrompt.
  const limit = Math.min(options.promptLimits?.[model.id] || 20000, s.maxPromptChars || 20000) - (plan.editPrompt ? 0 : 140);
  if (Array.from(sent.prompt).length > limit) return fail(`方案超过编辑模式的 ${limit} 字上限`);
  return {
    problem: "",
    input: {
      kind: "video", model: model.id, resolution: s.resolution, ratio: "", duration: options.seconds, quality: s.quality,
      mode: "video_edit", prompt: sent.prompt, assets: used.map((a) => a.id), sessionId: session,
      ...sentWay(model, plan.recast, options.recastModes),
    } as Input,
  };
}

// 原片复刻 models are those of 复刻模式 (recast); the others those of 编辑模式.
const listed = (models: Model[], recast: boolean) =>
  modelChoices(models, "video", "video_edit").filter((m) => isRecast(m) === recast);

// The models that can make this edit, in the admin's order; refused: those
// the server turned down for this plan (their reason kept by the page).
export function editModels(plan: Plan, models: Model[], assets: Row<Asset>[], edit?: Edit, refused: string[] = [], recast = false) {
  if (!edit) return [];
  const about = (m: ModelChoice) => recast ? "复刻模式：" + recastWays(m, edit.options.recastModes).map((w) => RECAST_WAYS[w] || w).join(" / ") : "支持编辑模式：在原片上修改";
  return listed(models, recast).filter((m) => !refused.includes(m.id) && !editProblem(plan, m, assets, edit))
    .map(m => ({ ...m, description: [about(m), m.description ?? m.settings?.description].filter(Boolean).join(" · ") }));
}

// Why no model can make the edit: as the first model the server listed says it.
export function noEditWhy(plan: Plan, models: Model[], assets: Row<Asset>[], edit?: Edit, recast = false) {
  const first = edit ? listed(models, recast).find((m) => m.id in edit.options.models) : undefined;
  return first && edit ? editProblem(plan, first, assets, edit) : "";
}
