import { openPage, openTask, error, submitInput, RequestError } from "../../utils/api";
import type { Job, Config } from "../../utils/api";
import { loadConfig } from "../../utils/config-cache";
import { rememberRows } from "../../utils/view-cache";
import { nearestRatio } from "../../services/creation/models";
import { referenceClip } from "../../services/reference-clip";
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
  return prepareRemake(config, job, d.swaps, d.assets, d.remakeModel, page.prefs || {}, page.sourceShape || page.shape);
}

export const remakeHandlers = {
  resetRemake(this: Page) {
    this.entry = undefined;
    this.setData({ candidateCount: 0, swapUrls: {} });
    this.breakdown = undefined;
    this.draftPlan = undefined;
    this.remakeConfig = undefined;
    this.dirtyDraft = false;
    this.draftLoad = (this.draftLoad || 0) + 1;
  },
  videoShape(this: Page, e: WechatMiniprogram.CustomEvent<Shape>) {
    if (!e.detail.width || !e.detail.height) return;
    this.shape = e.detail;
    if (this.draftPlan && !this.sourceShape && !this.prefs?.ratio) this.setData({ remakeSpecs: remakeSpecs(this.draftPlan, this.shape) });
  },
  async loadRemakeModels(this: Page) {
    const job = this.data.job;
    if (job?.input.purpose !== "remake" || job.status !== "succeeded" || job.deleted) return;
    try {
      const config = await loadConfig();
      if (this.destroyed || this.data.job?.id !== job.id || this.data.busy) return;
      const list = remakeModels(config);
      this.remakeConfig = config;
      this.setData({
        remakeModels: pickerItems(list), remakeModel: savedModel("remake", list)?.id || "",
      });
      await this.refreshRemake();
    } catch (e) {
      if (!this.destroyed) this.setData({ draftError: (e as Error).message || "模型读取失败" });
    }
  },
  async chooseRemakeModel(this: Page, e: WechatMiniprogram.CustomEvent<{ id: string }>) {
    if (remakeBusy(this.data) || this.data.remakeModel === e.detail.id) return;
    if (this.dirtyDraft && !(await allowDraftChange())) return;
    saveModel("remake", e.detail.id);
    this.setData({ remakeModel: e.detail.id });
    return this.refreshRemake();
  },
  async changeRemakeSpec(this: Page, e: WechatMiniprogram.CustomEvent<{ value: string }>) {
    if (remakeBusy(this.data)) return;
    const spec = this.data.remakeSpecs[Number(e.currentTarget.dataset.index)];
    const value = spec?.values[Number(e.detail.value)];
    if (!value || value === spec.value) return;
    if (spec.key === "duration" && this.dirtyDraft && !(await allowDraftChange())) return;
    this.prefs = { ...this.prefs, [spec.key]: value };
    return this.refreshRemake();
  },
  // The breakdown and models load independently. Same input on a repeated
  // onShow (album, model picker, task switch) keeps the user's exact text.
  async refreshRemake(this: Page, force = false) {
    const job = ready(this);
    if (!job || !this.remakeConfig || this.destroyed) return;
    const rev = this.draftLoad = (this.draftLoad || 0) + 1;
    const active = () => !this.destroyed && this.draftLoad === rev && this.data.job?.id === job.id;
    try {
      const plan = planFor(this, job, this.remakeConfig);
      const labels: Record<string, string> = {};
      plan.pictures.forEach((id, i) => (labels[id] = "图片" + (i + 1)));
      this.setData({ remakeSpecs: remakeSpecs(plan), remakeLimit: plan.limit, remakeLabels: labels });
      if (!force && this.draftPlan?.key === plan.key && !this.data.draftLoading && !this.data.draftError) {
        this.draftPlan = plan;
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
      this.draftPlan = undefined;
      this.reloadBreakdown = e instanceof RequestError && e.status === 409;
      this.setData({ draftLoading: false, unboundNote: false, draftError: (e as Error).message || "提示词准备失败", remakeSpecs: [] });
    }
  },
  retryRemakeDraft(this: Page) {
    if (this.reloadBreakdown) {
      this.reloadBreakdown = false;
      this.breakdown = undefined;
      this.setData({ swapLoaded: false });
      return this.loadSwaps();
    }
    if (!this.remakeConfig) return remakeHandlers.loadRemakeModels.call(this);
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
      if (this.draftPlan && this.draftPlan.key !== plan.key) {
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
      const prompt = this.draftPlan ? this.data.remakePrompt : referenceBrief(brief.prompt);
      if (!this.draftPlan) validateDraft(prompt, plan, "base");
      const ratio = this.prefs?.ratio ? s.ratio : nearestRatio(model.ratios, brief.width && brief.height ? brief : this.shape);
      const clip = await referenceClip(job.resultAssetId!, model);
      if (!active()) return;
      const input = {
        kind: "video" as const, feature: "remake", model: model.id, resolution: s.resolution, duration: s.duration,
        ...(this.entry?.project ? { sessionId: this.entry.project } : {}),
        ratio: model.ratios.includes(ratio) ? ratio : s.ratio, quality: s.quality, mode: plan.mode, prompt, assets: [clip, ...pictures],
      };
      const created = await submitInput(input, "remake", false, { ...generationDetails(input, [model]), active });
      rememberRows([created]);
      if (active()) openTask(created.id, this);
    } catch (e) {
      if (active()) error(e);
      if (reading && current() && e instanceof RequestError && e.status === 409) {
        this.reloadBreakdown = true;
        void remakeHandlers.retryRemakeDraft.call(this);
      }
    } finally {
      if (!this.destroyed) this.setData({ busy: false });
    }
  },
};
