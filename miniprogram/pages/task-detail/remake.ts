import { openPage, openTask, error, submitInput, RequestError } from "../../utils/api";
import type { Job, Config } from "../../utils/api";
import { loadConfig } from "../../utils/config-cache";
import { rememberRows } from "../../utils/view-cache";
import { normalizeRefs } from "../../utils/agent-plan";
import { nearestRatio } from "../../services/creation/models";
import { referenceSettings } from "../../services/creation/references";
import { referenceClip } from "../../services/reference-clip";
import { editOptions } from "../../services/hot-import";
import type { EditOptions } from "../../services/hot-import";
import { remakeNote } from "../../services/remake-entry";
import { generationDetails } from "../../services/generation-confirm";
import { pickerItems, savedModel, saveModel } from "../../utils/model-pick";
import { prepareRemake, remakeModels, remakeSpecs } from "./remake-plan";
import type { Settings, Shape } from "./remake-plan";
import { allowDraftChange, currentRemake, referenceBrief, remakeBusy, setDraft, validateDraft } from "./remake-draft";
import type { SwapPage } from "./swap";

export { nearestRatio };

type Page = SwapPage & {
  data: {
    loadingAssets: boolean;
    assetError: string;
    remakeModel: string;
    remakeSpecs: ReturnType<typeof remakeSpecs>;
  };
  shape?: Shape;
  sourceShape?: Shape;
  prefs?: Settings;
  editors?: EditOptions;
  loadingEditors?: Promise<EditOptions | undefined>;
  editorReadAt?: number;
  modelLoad?: number;
  remakeConfig?: Config;
  draftLoad?: number;
  reloadBreakdown?: boolean;
  loadSwaps(): Promise<void>;
};

function ready(page: Page) {
  const d = page.data, job = d.job;
  return job?.input.purpose === "remake" && job.status === "succeeded" && !job.deleted && job.resultAssetId &&
    d.swapLoaded && !remakeBusy(d) && !d.loadingAssets && !d.assetError ? job : null;
}

function planFor(page: Page, job: Job, config: Config) {
  const d = page.data;
  return prepareRemake(config, job, d.swaps, d.assets, d.remakeModel, page.prefs || {}, page.sourceShape || page.shape, page.editors);
}

export const remakeHandlers = {
  resetRemake(this: Page) {
    this.entry = undefined;
    this.setData({ candidateCount: 0, swapUrls: {} });
    this.breakdown = undefined;
    this.draftPlan = undefined;
    this.prefs = undefined;
    this.editors = undefined;
    this.loadingEditors = undefined;
    this.modelLoad = (this.modelLoad || 0) + 1;
    this.remakeConfig = undefined;
    this.dirtyDraft = false;
    this.draftLoad = (this.draftLoad || 0) + 1;
  },
  videoShape(this: Page, e: WechatMiniprogram.CustomEvent<Shape>) {
    if (!e.detail.width || !e.detail.height) return;
    this.shape = e.detail;
    if (this.draftPlan && !this.data.draftError && !this.sourceShape && !this.prefs?.ratio) this.setData({ remakeSpecs: remakeSpecs(this.draftPlan, this.shape) });
  },
  async loadRemakeModels(this: Page, retry = false) {
    const job = this.data.job;
    if (job?.input.purpose !== "remake" || job.status !== "succeeded" || job.deleted) return;
    const rev = this.modelLoad = (this.modelLoad || 0) + 1;
    const sameJob = currentRemake(this);
    const current = () => sameJob() && this.modelLoad === rev && !this.data.busy;
    try {
      const config = await loadConfig(retry);
      if (!current()) return;
      if (config.remakeVideoEdit && (retry || !this.editors || Date.now() - (this.editorReadAt || 0) >= 60000)) {
        this.loadingEditors ??= editOptions(job.id).catch(() => undefined);
        const options = await this.loadingEditors;
        if (!current()) return;
        this.loadingEditors = undefined;
        if (!options && this.draftPlan?.edit) throw new Error("暂时无法核实视频编辑能力，已保留原稿");
        this.editors = options;
        this.editorReadAt = Date.now();
      }
      const list = remakeModels(config);
      const editors = (config.remakeVideoEdit && this.editors?.models) || {};
      const items = pickerItems(list);
      for (const item of items) {
        if (editors[item.id] >= 0) item.description = ["支持视频编辑", item.description].filter(Boolean).join(" · ");
      }
      const preferred = list.find(m => editors[m.id] > 0 && referenceSettings(m).allowImage);
      const choices = preferred ? [preferred, ...list.filter(m => m !== preferred)] : list;
      this.remakeConfig = config;
      const last = this.draftPlan && list.find(m => m.id === this.data.remakeModel);
      this.setData({ remakeModels: items, remakeModel: last?.id || savedModel("remake", choices)?.id || "" });
      await this.refreshRemake(false, true);
    } catch (e) {
      if (current()) this.setData({ draftError: (e as Error).message || "模型读取失败" });
    }
  },
  async chooseRemakeModel(this: Page, e: WechatMiniprogram.CustomEvent<{ id: string }>) {
    if (remakeBusy(this.data) || this.data.remakeModel === e.detail.id) return;
    if (this.dirtyDraft && !(await allowDraftChange(this))) return;
    saveModel("remake", e.detail.id);
    this.setData({ remakeModel: e.detail.id });
    return this.refreshRemake();
  },
  async changeRemakeSpec(this: Page, e: WechatMiniprogram.CustomEvent<{ value: string }>) {
    if (remakeBusy(this.data) || this.data.draftLoading) return;
    const spec = this.data.remakeSpecs[Number(e.currentTarget.dataset.index)];
    const value = spec?.values[Number(e.detail.value)];
    if (!value || value === spec.value) return;
    if ((spec.key === "duration" || spec.key === "method") && this.dirtyDraft && !(await allowDraftChange(this))) return;
    this.prefs = { ...this.prefs, [spec.key]: value };
    return this.refreshRemake();
  },
  // The breakdown and models load independently. Same input on a repeated
  // onShow (album, model picker, task switch) keeps the user's exact text.
  async refreshRemake(this: Page, force = false, returning = false) {
    const job = ready(this);
    if (!job || !this.remakeConfig || this.destroyed) return;
    const rev = this.draftLoad = (this.draftLoad || 0) + 1;
    const current = currentRemake(this);
    const active = () => current() && this.draftLoad === rev;
    let prepared = false;
    try {
      const plan = planFor(this, job, this.remakeConfig);
      const labels: Record<string, string> = {};
      plan.pictures.forEach((id, i) => (labels[id] = "图片" + (i + 1)));
      this.setData({ remakeSpecs: remakeSpecs(plan), remakeLimit: plan.limit, remakeLabels: labels });
      prepared = true;
      const lostEdit = this.draftPlan?.edit && !plan.edit && this.prefs?.method !== "omni_ref" &&
        (returning || plan.pictures.length > 0);
      if (plan.blocked || lostEdit) {
        this.prefs = { ...this.prefs, method: "video_edit" };
        const blocked = { ...plan, blocked: true };
        this.setData({ draftLoading: false, remakeSpecs: remakeSpecs(blocked), draftError: "当前选择无法编辑原片，请换模型或切换为参考复刻" });
        return;
      }
      if (returning && this.dirtyDraft && this.draftPlan?.key !== plan.key) {
        this.setData({ draftLoading: false, draftError: "模型设置已变化，已保留手写稿，请重新选择模型或复刻方式" });
        return;
      }
      if (!force && this.draftPlan?.key === plan.key && !this.data.draftLoading && (!this.data.draftError || this.dirtyDraft)) {
        this.draftPlan = plan;
        if (this.data.draftError) this.setData({ draftError: "" });
        return;
      }
      this.dirtyDraft = false;
      this.draftPlan = plan;
      this.setData({ draftLoading: true, draftError: "", unboundNote: false });
      setDraft(this, "");
      const note = remakeNote(this.entry, plan.pictures);
      if (note.missing) {
        this.setData({ draftLoading: false, draftError: "补充要求中的" + note.missing + "未关联，请选择对应素材", unboundNote: true });
        return;
      }
      const brief = await plan.brief();
      if (!active()) return;
      if (!brief?.prompt?.trim()) throw new Error("复刻提示词为空，请重试");
      if (brief.width && brief.height) this.sourceShape = { width: brief.width, height: brief.height };
      this.setData({ draftLoading: false, remakeSpecs: remakeSpecs(plan, this.prefs?.ratio ? undefined : this.sourceShape || this.shape) });
      setDraft(this, note.text ? brief.prompt + "\n用户补充要求（优先）：" + note.text : brief.prompt);
    } catch (e) {
      if (!active()) return;
      if (!this.dirtyDraft) this.draftPlan = undefined;
      this.reloadBreakdown = e instanceof RequestError && e.status === 409;
      this.setData({ draftLoading: false, unboundNote: false, draftError: (e as Error).message || "提示词准备失败",
        ...(!prepared ? { remakeSpecs: [] } : {}) });
    }
  },
  async retryRemakeDraft(this: Page) {
    if (remakeBusy(this.data)) return;
    if (this.reloadBreakdown) {
      if (this.dirtyDraft && !(await allowDraftChange(this))) return;
      this.reloadBreakdown = false;
      this.breakdown = undefined;
      this.setData({ swapLoaded: false });
      return this.loadSwaps();
    }
    if (!this.remakeConfig || this.dirtyDraft || this.editors) return remakeHandlers.loadRemakeModels.call(this, true);
    return this.refreshRemake(true);
  },
  dropRemakeNote(this: Page) {
    if (!this.entry || !this.data.unboundNote) return;
    this.entry.note = "";
    return this.refreshRemake(true);
  },
  remakeAgain(this: Page) {
    const id = this.data.job?.input.sourceId;
    if (id) openPage(this, { url: id.startsWith("u") ? "/pages/remake/index" : "/pages/remake/index?id=" + id });
  },
  async generateRemake(this: Page) {
    const job = ready(this);
    if (!job || this.data.draftLoading || this.data.draftError) return;
    const current = currentRemake(this);
    const active = () => this.visible && current();
    let reading = false;
    this.setData({ busy: true });
    try {
      const plan = planFor(this, job, await loadConfig());
      if (!active()) return;
      if (plan.blocked || this.draftPlan && this.draftPlan.key !== plan.key) {
        this.setData({ draftError: "模型设置已变化，请更新提示词" });
        return;
      }
      if (this.draftPlan) validateDraft(this.data.remakePrompt, plan, this.dirtyDraft ? "manual" : "base");
      const { model, pictures, settings: s } = plan;
      // Revalidate the subject names against the latest server breakdown,
      // but never replace the text the user reviewed with a new server draft.
      reading = true;
      const brief = await plan.brief();
      reading = false;
      if (!active()) return;
      const reviewed = this.draftPlan ? this.data.remakePrompt : brief.prompt;
      const prompt = plan.edit ? normalizeRefs(reviewed) : this.draftPlan ? reviewed : referenceBrief(reviewed);
      if (!this.draftPlan) validateDraft(prompt, plan, "base");
      const shape = brief.width && brief.height ? { width: brief.width, height: brief.height } : this.shape;
      const ratio = this.prefs?.ratio ? s.ratio : nearestRatio(model.ratios, shape);
      const clip = plan.edit ? job.resultAssetId! : await referenceClip(job.resultAssetId!, model);
      if (!active()) return;
      const input = {
        kind: "video" as const, feature: "remake", model: model.id, resolution: s.resolution, duration: s.duration,
        ...(this.entry?.project ? { sessionId: this.entry.project } : {}),
        ...(plan.edit ? { sourceId: job.id, ratio: "" } : { ratio: model.ratios.includes(ratio) ? ratio : s.ratio }),
        quality: s.quality, mode: plan.mode, prompt, assets: [clip, ...pictures],
      };
      const details = generationDetails(input, [model]);
      if (plan.edit) {
        details.notes.push("视频编辑按完整原片计费。部分线路会参考原片重新生成，效果可能不同。");
      } else if (pictures.length && this.remakeConfig?.remakeVideoEdit) {
        details.notes.push("本次使用参考复刻，模型将根据原片和图片生成新视频。");
      }
      const created = await submitInput(input, "remake", false, { ...details, active });
      rememberRows([created]);
      if (active()) openTask(created.id, this);
    } catch (e) {
      if (active()) error(e);
      if (reading && current() && e instanceof RequestError && e.status === 409) {
        this.reloadBreakdown = true;
        this.setData({ draftError: "原视频拆解已变化，请重新核对替换主体" });
      }
    } finally {
      if (!this.destroyed) this.setData({ busy: false });
    }
  },
};
