import { rememberRows } from "../../utils/view-cache";
import { RECAST_SLOW, RECAST_WAYS } from "../../services/recast";
import { error, isNavigating, openTask, submitInput } from "../../utils/api";
import { referenceError, selectedModel } from "../../services/creation/references";
import { creationInput } from "./input";
import { generationDetails } from "../../services/generation-confirm";
import { matchPromptLength } from "./length-check";
import { featureProblem } from "./feature";
import { referenceClip, lengthProblem } from "../../services/reference-clip";

import type { SubmitEditor as Editor } from "./editor-types";
export async function generate(page: Editor) {
  const data = page.data;
  if (data.busy || data.uploading || data.restoring || isNavigating(page))
    return;
  if (data.optimizing) return void wx.showToast({ title: "正在优化提示词，稍等一下", icon: "none" });
  if (data.scriptBusy) return void wx.showToast({ title: "正在写剧本，稍等一下", icon: "none" });
  if (data.modelsLoading || data.modelError || !data.model) {
    error(new Error("请先加载并选择可用模型"));
    return;
  }
  if (data.restoreError) {
    error(new Error(data.restoreError));
    return;
  }
  const previous = selectedModel(page);
  if (!previous || data.parameterError) {
    error(new Error(data.parameterError || "请先选择可用模型"));
    return;
  }
  // 一键复刻's original is cut to the model's limit below (lengthProblem says
  // when it cannot be): its length is not a reason to refuse here.
  const checked = data.feature === "remake" ? data.assets.map((a) => (a.isVideo ? { ...a, data: { ...a.data, duration: undefined } } : a)) : data.assets;
  if (data.manualEdit && !data.assets.some(a => a.isVideo)) {
    error(new Error("请先添加一段 MP4 原视频"));
    return;
  }
  if (data.recast && !data.assets.some(a => a.isImage)) {
    error(new Error("复刻模式还要一张参考图：请添加要换上去的人物或商品图片"));
    return;
  }
  const problem = referenceError(previous, checked, true) || featureProblem(data);
  if (problem) {
    error(new Error(problem));
    return;
  }
  if (Array.from(data.prompt).length > data.maxPromptChars) {
    error(new Error("此模型最多支持 " + data.maxPromptChars + " 字"));
    return;
  }
  if (!data.prompt.trim()) {
    error(new Error("先描述你想创作的画面"));
    return;
  }
  page.setData({ busy: true });
  try {
    const asking = !data.manualEdit && matchPromptLength(page); // 时长 as the prompt says, if the user agrees
    if (asking) {
      await asking;
      if (page.destroyed) return;
    }
    if (data.manualEdit || data.agentReference || data.feature === "remake") {
      await page.loadModels();
      if (page.destroyed || !page.visible) return;
    }
    const model = selectedModel(page);
    if (page.data.modelError || !model || model.id !== previous.id)
      throw new Error("可用模型已变化，请重新选择并确认");
    const input = creationInput(page.data, model);
    // What will be made, confirmed with the points (the references as the editor numbers them).
    const details = generationDetails(input, page.data.availableModels, page.data.assets);
    // 一键复刻: an original longer than the model takes cannot be remade;
    // otherwise it goes without its sound, cut to the model's limit (so the
    // limit is no warning here).
    const way = RECAST_WAYS[input.recastMode || ""];
    if (data.manualEdit) details.notes = data.recast ? [`复刻模式${way ? "（" + way + "）" : ""}：时长和画幅跟随原片`, RECAST_SLOW] : ["编辑模式：时长和画幅跟随原片"];
    if (data.feature === "remake") {
      details.notes = ["原视频会去掉声音，按模型的参考上限截取后作为参考"];
      const tooLong = lengthProblem(data.remakeSource?.duration || 0, model, data.availableModels);
      if (tooLong) throw new Error(tooLong);
      input.assets = await Promise.all(input.assets.map((id) => (data.assets.find((a) => a.id === id)?.isVideo ? referenceClip(id, model) : id)));
    }
    const job = await submitInput(input, "create", false, details);
    rememberRows([job]); // task detail paints it at once
    if (page.visible) openTask(job.id, page);
    else wx.showToast({ title: "任务已加入队列", icon: "success" });
  } catch (e) {
    error(e);
  } finally {
    if (!page.destroyed) page.setData({ busy: false });
  }
}
