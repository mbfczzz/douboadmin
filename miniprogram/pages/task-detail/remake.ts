import { clearPreviews, preview } from "./remake-preview";
import { openPage, openTask, error, submitInput, RequestError } from "../../utils/api";
import type { Job, Config } from "../../utils/api";
import { loadConfig } from "../../utils/config-cache";
import { rememberRows } from "../../utils/view-cache";
import { normalizeRefs } from "../../utils/agent-plan";
import { nearestRatio } from "../../services/creation/models";
import { referenceClip } from "../../services/reference-clip";
import { editOptions } from "../../services/hot-import";
import { remakeNote } from "../../services/remake-entry";
import { generationDetails } from "../../services/generation-confirm";
import { pickerItems, savedModel, saveModel } from "../../utils/model-pick";
import { canEdit, edits, methodSpec, prepareRemake, remakeChoices, remakeModels, remakeSpecs, RECAST_SLOW } from "./remake-plan";
import type { Shape } from "./remake-plan";
import { allowDraftChange, currentRemake, referenceBrief, remakeBusy, setDraft, validateDraft, guardDraft } from "./remake-draft";
import type { RemakePage as Page } from "./remake-page";

export { nearestRatio };

function ready(page: Page) {
  const d = page.data, job = d.job;
  return job?.input.purpose === "remake" && job.status === "succeeded" && !job.deleted && job.resultAssetId &&
    d.swapLoaded && !remakeBusy(d) && !d.loadingAssets && !d.assetError ? job : null;
}

function choicesFor(page: Page, job: Job, config: Config) {
  const d = page.data;
  return remakeChoices(config, job, d.swaps, d.assets, d.remakeModel, !!page.editing, page.prefs || {}, page.editors);
}

function planFor(page: Page, job: Job, choices: ReturnType<typeof choicesFor>) {
  return prepareRemake(job, choices, page.prefs || {}, page.sourceShape || page.shape, page.editors);
}

export const remakeHandlers = {
  resetRemake(this: Page) {
    clearPreviews(this);
    this.remakeVisit++;
    this.entry = undefined;
    this.setData({ removeCaptions: false, candidateCount: 0, swapUrls: {}, remakeSpecs: [], remakeModels: [], remakeModel: "" });
    this.editing = false;
    this.breakdown = undefined;
    this.draftPlan = undefined;
    this.prefs = undefined;
    this.editors = undefined;
    this.editError = undefined;
    this.loadingEditors = undefined;
    this.modelLoad = (this.modelLoad || 0) + 1;
    this.remakeConfig = undefined;
    this.dirtyDraft = false;
    guardDraft(false);
    this.draftLoad = (this.draftLoad || 0) + 1;
  },
  videoShape(this: Page, e: WechatMiniprogram.CustomEvent<Shape>) {
    if (!e.detail.width || !e.detail.height) return;
    this.shape = e.detail;
    if (this.draftPlan && !this.data.draftLoading && !this.data.draftError && !this.sourceShape && !this.prefs?.ratio)
      this.setData({ remakeSpecs: remakeSpecs(this.draftPlan, this.shape, canEdit(this.remakeConfig)) });
  },
  async loadRemakeModels(this: Page, retry = false) {
    const job = this.data.job;
    if (job?.input.purpose !== "remake" || job.status !== "succeeded" || job.deleted) return;
    const rev = this.modelLoad = (this.modelLoad || 0) + 1;
    const reviewed = retry && this.data.draftError ? this.data.remakeModel : "";
    const sameJob = currentRemake(this);
    const current = () => sameJob() && this.modelLoad === rev && !this.data.busy;
    try {
      const config = await loadConfig(retry);
      if (!current()) return;
      if (retry || !config.remakeVideoEdit) {
        this.editors = undefined;
        this.loadingEditors = undefined;
      }
      this.remakeConfig = config;
      if (!this.data.swapLoaded && !this.editing && !canEdit(config)) {
        const list = remakeModels(config);
        this.setData({ remakeModels: pickerItems(list), remakeModel: savedModel("remake", list)?.id || "" });
      }
      await this.refreshRemake(false, true, reviewed);
    } catch (e) {
      if (current()) this.setData({ draftError: (e as Error).message || "模型读取失败" });
    }
  },
  async chooseRemakeModel(this: Page, e: WechatMiniprogram.CustomEvent<{ id: string }>) {
    const edit = this.editing;
    const current = currentRemake(this, true);
    const allowed = () => current() && (!this.remakeConfig || this.data.remakeModels.some(m => m.id === e.detail.id));
    if (remakeBusy(this.data) || this.data.remakeModel === e.detail.id || !allowed()) return;
    if (this.dirtyDraft && !(await allowDraftChange(this))) return;
    if (this.editing !== edit || !allowed()) return;
    saveModel(this.prefs?.method === "recast" ? "remake-recast" : edit ? "remake-edit" : "remake", e.detail.id);
    this.setData({ remakeModel: e.detail.id });
    return this.refreshRemake();
  },
  // The breakdown and models load independently. Same input on a repeated
  // onShow (album, model picker, task switch) keeps the user's exact text.
  async refreshRemake(this: Page, force = false, returning = false, reviewed = "") {
    if (force) clearPreviews(this);
    const job = ready(this);
    if (!job || !this.remakeConfig || this.destroyed) return;
    const rev = this.draftLoad = (this.draftLoad || 0) + 1;
    const current = currentRemake(this);
    const active = () => current() && this.draftLoad === rev;
    const editable = canEdit(this.remakeConfig);
    const initial = editable && !this.prefs?.method && !this.dirtyDraft;
    // 参考复刻 comes first; an edit only when no reference model fits.
    const editing = initial ? !choicesFor(this, job, this.remakeConfig).model : edits(this.prefs?.method);
    let fallback: Page["data"]["remakeSpecs"] = [methodSpec(editing, editable, this.prefs?.method === "recast")];
    try {
      const source = job.id + ":" + job.resultAssetId;
      if (this.editorSource !== source) {
        this.editorSource = source;
        this.loadingEditors = undefined;
        this.editors = undefined;
        this.sourceShape = undefined;
      }
      if (editing && this.remakeConfig.remakeVideoEdit &&
          (!this.editors || Date.now() - (this.editorReadAt || 0) >= 60000)) {
        this.setData({ draftLoading: true, remakeSpecs: fallback, remakeModels: [] });
        // Show the original's rejection (400). Login, rate and network errors can be retried.
        const read = this.loadingEditors || editOptions(job.id);
        this.loadingEditors = read;
        let options, reason;
        try {
          options = await read;
        } catch (e) {
          if (e instanceof RequestError && e.status === 400) reason = e.message;
        }
        // A choice can change during the read. Only the original owns the
        // capability result, and only the latest selection can paint it.
        if (this.loadingEditors === read && current()) {
          this.loadingEditors = undefined;
          this.editors = options;
          this.editError = reason;
          this.editorReadAt = Date.now();
        }
        if (!active()) return;
      }
      // Pin the first choice; never downgrade a reviewed edit.
      if (initial) this.prefs = { ...this.prefs, method: !editing ? "omni_ref" : editable === "r" ? "recast" : "video_edit" };
      let choices = choicesFor(this, job, this.remakeConfig);
      if (initial && !choices.model && (this.editors || this.editError)) {
        this.prefs = { ...this.prefs, method: "omni_ref" };
        choices = choicesFor(this, job, this.remakeConfig);
      }
      const { edit, list, model } = choices;
      fallback = [methodSpec(edit, editable, choices.recast)];
      this.editing = edit;
      const labels: Record<string, string> = {};
      choices.pictures.forEach((id, i) => (labels[id] = "图片" + (i + 1)));
      const selection = { remakeModels: pickerItems(list), remakeModel: model?.id || "", remakeLabels: labels };
      if (!model) {
        const draftError = !edit ? "暂无适合当前素材的参考复刻模型，请调整素材或切换为视频编辑"
          : this.remakeConfig.remakeVideoEdit && !this.editors ? (this.editError ? this.editError + "（也可切换为参考复刻）" : "暂时无法核实视频编辑能力，请重试或切换为参考复刻")
          : choices.recast ? "暂无适合当前素材的复刻模型：原片复刻要带至少一张参考图，原片时长也要在模型范围内" : "暂无适合当前素材的编辑模型，请调整素材或切换为参考复刻";
        this.setData({ ...selection, draftLoading: false, remakeSpecs: fallback, draftError });
        return;
      }
      const plan = planFor(this, job, choices);
      const specs = () => remakeSpecs(plan, this.prefs?.ratio ? undefined : this.sourceShape || this.shape, editable);
      fallback = specs();
      const view = { ...selection, remakeSpecs: fallback, remakeLimit: plan.limit };
      const resume = this.dirtyDraft && reviewed === model.id && this.draftPlan?.binding === plan.binding;
      if (returning && this.dirtyDraft && !resume && this.draftPlan?.key !== plan.key) {
        this.setData({ ...view, draftLoading: false, draftError: "模型设置已变化，已保留手写稿，请核对模型和参数" });
        return;
      }
      if (resume || !force && this.draftPlan?.key === plan.key && (this.dirtyDraft || this.data.remakePrompt && !this.data.draftError)) {
        this.draftPlan = plan;
        this.setData({ ...view, draftLoading: false, draftError: this.reloadBreakdown ? this.data.draftError : "" });
        return;
      }
      if (this.draftPlan && this.draftPlan.pictures.join(",") !== plan.pictures.join(",")) clearPreviews(this);
      this.dirtyDraft = false;
      guardDraft(false);
      this.draftPlan = plan;
      const note = remakeNote(this.entry, plan.pictures);
      if (note.missing) {
        setDraft(this, "", { ...view, draftLoading: false, draftError: "补充要求中的" + note.missing + "未关联，请选择对应素材", unboundNote: true });
        return;
      }
      const entry = preview(this, plan);
      const cached = entry.value;
      if (!cached) setDraft(this, "", { ...view, draftLoading: true, draftError: "", unboundNote: false });
      const brief = cached || await entry.pending!;
      if (!active()) return;
      this.reloadBreakdown = false;
      if (brief.width && brief.height) this.sourceShape = { width: brief.width, height: brief.height };
      setDraft(this, note.text ? brief.prompt + "\n用户补充要求（优先）：" + note.text : brief.prompt, {
        ...(cached ? view : {}), draftLoading: false, draftError: "", unboundNote: false,
        remakeSpecs: specs(),
      });
    } catch (e) {
      if (!active()) return;
      if (!this.dirtyDraft) this.draftPlan = undefined;
      this.reloadBreakdown = e instanceof RequestError && e.status === 409;
      if (this.reloadBreakdown) clearPreviews(this);
      this.setData({ draftLoading: false, unboundNote: false, draftError: (e as Error).message || "提示词准备失败",
        remakeSpecs: fallback });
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
    return remakeHandlers.loadRemakeModels.call(this, true);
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
    const active = currentRemake(this, true);
    const shown = this.data.remakeSpecs;
    const ratioChoice = shown.find(s => s.key === "ratio")?.value;
    let reading = false;
    let reread = false;
    this.setData({ busy: true });
    try {
      const config = await loadConfig(true);
      if (!active()) return;
      const choices = choicesFor(this, job, config);
      if (!choices.model || this.data.remakeModel && this.data.remakeModel !== choices.model.id) {
        this.remakeConfig = config;
        this.setData({ remakeModels: pickerItems(choices.list), draftError: "所选模型已不可用，请重新核对" });
        return;
      }
      const plan = planFor(this, job, choices);
      const prior = this.draftPlan;
      if (prior && (prior.key !== plan.key ||
          prior.settings.resolution !== plan.settings.resolution || prior.settings.quality !== plan.settings.quality ||
          !plan.edit && typeof ratioChoice === "string" && !plan.model.ratios.includes(ratioChoice))) {
        this.setData({ draftError: "模型参数已变化，请重新核对" });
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
      const shape = brief.width && brief.height ? { width: brief.width, height: brief.height } : this.sourceShape || this.shape;
      const ratio = typeof ratioChoice === "string" ? ratioChoice : nearestRatio(model.ratios, shape);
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
        details.notes.push("视频编辑按完整原片计费，即使只修改其中一段。", ...(plan.recast ? [RECAST_SLOW] : []));
      } else if (pictures.length && this.remakeConfig?.remakeVideoEdit) {
        details.notes.push("本次使用参考复刻，模型将根据原片和图片生成新视频。");
      }
      const created = await submitInput(input, "remake", false, { ...details, active, remakeTask: job.id });
      rememberRows([created]);
      if (active()) {
        guardDraft(false);
        openTask(created.id, this);
      }
    } catch (e) {
      if (active()) error(e);
      if (active() && e instanceof RequestError && e.status === 400 &&
          /未开放参考复刻|未开放一键复刻视频编辑|无法按所选参数编辑原片|请选择已上架的有效模型/.test(e.message)) {
        this.editors = undefined;
        this.setData({ remakeModels: [], draftError: "复刻模型已变化，请重新核对" });
      }
      if (reading && active() && e instanceof RequestError && e.status === 409) {
        clearPreviews(this);
        this.reloadBreakdown = true;
        reread = !this.dirtyDraft;
        this.setData({ draftError: "原视频拆解已变化，请重新核对替换主体" });
      }
    } finally {
      if (!this.destroyed) this.setData({ busy: false });
      if (reread && active()) await remakeHandlers.retryRemakeDraft.call(this);
    }
  },
};
