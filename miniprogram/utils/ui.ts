import { ask, tell } from "../services/dialog";
import { AuthCancelledError, errorMessage } from "../services/errors";
import { media } from "../services/media";
import type { Job } from "../services/types";
import { reworked } from "./reworked";
import { enterPage } from "./motion";
import { openPage } from "./navigation";
import { track } from "../services/analytics";
import { resultImages } from "../services/result-images";
import { TAB_ITEMS, FEATURED_TAB_PATH, tabIndexOf } from "./tab-transition";
// Saving to the album failed. Once permission is denied WeChat never asks
// again, so offer the settings page; a cancelled picker says nothing.
export function saveFailed(e: unknown) {
  const msg = String((e as { errMsg?: string })?.errMsg || "");
  if (msg.includes("cancel")) return;
  if (msg.includes("auth"))
    void ask({
      title: "需要相册权限",
      content: "在设置中允许保存到相册，返回后再点一次保存。",
      confirmText: "去设置",
      icon: "image",
    }).then((ok) => {
      if (ok) wx.openSetting({});
    });
  else error(e instanceof Error ? e : new Error("保存失败，请重试"));
}
// A toast shows two short lines (about 13 Chinese characters each, a Latin
// letter or digit about half of one) and cuts the rest with "…": a longer
// message is shown whole in a dialog.
const TOAST_FITS = 24;
const width = (text: string) => Array.from(text).reduce((n, c) => n + (c.charCodeAt(0) > 255 ? 1 : 0.55), 0);
export function error(e: unknown) {
  if (e instanceof AuthCancelledError) return;
  const message = errorMessage(e);
  if (width(message) > TOAST_FITS && tell(message)) return;
  wx.showToast({
    title: message,
    icon: "none",
    duration: 3000,
  });
}
export function tab(page: any, index: number) {
  const name = ["templates", "featured-works", "studio", "agent", "mine"][index];
  // The 模板 page in its 优秀 view selects the 优秀 tab.
  const selected = tabIndexOf(`pages/${name}/index`);
  track("page_view", TAB_ITEMS[selected]?.path === FEATURED_TAB_PATH ? "featured" : name);
  enterPage(page);
  const select = (bar: any) => {
    if (bar && (bar.data?.selected !== selected || bar.data?.switching))
      bar.setData({ selected, switching: false });
  };
  select(page.getTabBar?.(select));
}
export function date(s: string) {
  const d = new Date(s);
  return `${d.getMonth() + 1}月${d.getDate()}日 ${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}
export const states: Record<string, string> = {
  queued: "排队中",
  running: "生成中",
  succeeded: "已完成",
  failed: "生成失败",
};
// A 一键复刻 task prepares the original rather than generating.
// So does a 看方案 task of AI混剪.
const remakeStates: Record<string, string> = { running: "准备中", succeeded: "已就绪" };
const preparing = ["remake", "mixplan"];
// A finished video is worked over, not generated.
const workStates: Record<string, string> = { running: "处理中", failed: "处理失败" };
export const kinds: Record<string, string> = {
  video: "视频",
  image: "图片",
  mix: "混剪",
  chat: "对话",
  audio: "配音",
  import: "素材导入",
};
export function jobView(j: Job) {
  const soundNames: Record<string, string> = {
    redub: "重新配音", translate: "翻译配音", cast: "多角色配音", effects: "视频配音效", music: "背景音乐", separate: "人声伴奏分离",
  };
  const suffix = j.errorCode ? `（错误码 ${j.errorCode}）` : "";
  const failure = suffix && !j.error?.endsWith(suffix) ? (j.error || "生成失败") + suffix : j.error;
  const plan = j.input.purpose === "mixplan", { steps, redo } = reworked(j), { mix } = j.input;
  const promptLabel = mix?.subtitles ? "字幕文案" : mix?.sound?.voices?.length ? "台词" : steps ? "处理内容" : j.input.purpose === "remake" ? "原视频" : plan ? "创作要求" : "提示词";
  return {
    ...j,
    steps, redo, promptLabel, // steps: of a video worked over; redo: the page it was done on
    // Import jobs come without reference assets (null from older servers).
    input: { ...j.input, assets: j.input.assets || [] },
    stateText: (steps && workStates[j.status]) || (preparing.includes(j.input.purpose || "") && remakeStates[j.status]) || states[j.status],
    // An import that prepares a 一键复刻 (task queue) or a plain material import.
    kindText: j.input.mix?.post ? "后期" : j.input.mix?.removeSubtitles ? "视频去字幕" : soundNames[j.input.mix?.sound?.action || ""] || (j.input.mix?.subtitles ? "一键配字幕" : j.input.purpose === "remake" ? "一键复刻" : plan ? "混剪方案" : kinds[j.input.kind] || "素材导入"),
    modelName: j.modelName || "模型信息暂缺",
    time: date(j.createdAt),
    result: j.result && j.input.kind !== "chat" ? media(j.result) : j.result,
    results: j.input.kind === "image" ? resultImages(j) : [],
    shortTitle: (j.templateTitle || (promptLabel === "处理内容" ? steps : j.input.prompt) || (plan ? "AI混剪方案" : "")).split("\n")[0].slice(0, 24),
    error: failure,
    editable: j.errorCode ? !!j.editable : true,
  };
}
export function openTask(id: string, page?: object) {
  const options = { url: "/pages/task-detail/index?id=" + id };
  if (page) openPage(page, options);
  else wx.navigateTo(options);
}
