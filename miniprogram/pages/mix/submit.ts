import { error, sessionUserId, submitInput, submitBatch, openTask, openPage, isNavigating } from "../../utils/api";
import type { Input } from "../../services/types";
import type { mixState, MixConfig } from "./state";

import type { MixEditor as Page } from "../../services/page-contracts";

// The AI混剪 job the page describes (server api/mix.go checks it again).
export function mixInput(d: typeof mixState): Input {
  const config = d.config as MixConfig;
  const voices = config.voiceModels?.[d.auto ? 0 : d.modelIndex];
  const voice = voices?.voices[d.auto ? 0 : d.voiceIndex] || "";
  const narrate = d.auto ? d.autoVoice && !!voice : d.narration;
  return {
    kind: "mix",
    model: config.model?.id || "",
    prompt: d.auto ? d.brief : d.script,
    assets: d.assets.map(a => a.id),
    ratio: d.ratio,
    resolution: d.resolution,
    duration: d.duration,
    voice: narrate ? voice : "",
    mix: {
      style: d.auto ? "auto" : d.style,
      keepOriginalAudio: d.keepOriginalAudio,
      narration: narrate,
      ttsModel: narrate ? voices?.id || "" : "",
      captions: d.auto ? d.autoCaptions : d.captions,
      // Newer choices go only when on: a server older than them refuses any
      // field it does not know.
      ...(!d.auto && d.transcribe ? { transcribe: true, ...(d.trim ? { trim: true } : {}) } : {}),
      ...(!d.auto && d.captions && config.captionStyles ? { captionStyle: d.captionStyle } : {}),
      ...(!d.auto && d.arrange ? { arrange: true } : {}),
      music: d.musicId,
      musicVolume: d.musicVolume / 100,
    },
  };
}

// 开始混剪: what is missing is said first; the price is confirmed (按秒)
// before the job goes, then its 任务详情 opens.
export async function startMix(page: Page) {
  const d = page.data;
  if (d.busy || d.uploading || d.restoring || d.rewriting || isNavigating(page)) return;
  if (d.musicIssue) return error(new Error(d.musicIssue));
  if (d.auto && !d.config?.autoFilm) return error(new Error("一键成片暂不可用，请切换手动混剪"));
  const missing = !d.config?.enabled
    ? d.config?.message || d.loadError || (d.loading ? "正在加载，请稍候" : "AI混剪暂未开放")
    : !d.assets.length
      ? "先添加图片或视频素材"
      : d.restoreError
        ? d.restoreError
        : d.auto ? ""
        : (d.narration || (d.captions && !d.transcribe)) && !d.script.trim()
          ? "开启配音或字幕时请填写文案"
          : d.arrange && !d.script.trim()
            ? "按文案配画面需要填写文案"
            : d.narration && !d.config.voiceModels?.length
              ? "暂无可用的配音，请关闭 AI 配音后再试"
              : "";
  if (missing) return error(new Error(missing));
  page.setData({ busy: true });
  try {
    // 批量多版本: the versions show together in 任务 (one opens its own 任务详情).
    const count = d.auto ? 1 : Math.min(d.count, d.config?.maxVariants || 1);
    const input = mixInput(d), visit = page.revision, user = sessionUserId();
    const active = () => page.visible && !page.destroyed && visit === page.revision && user === sessionUserId()
      && JSON.stringify(mixInput(d)) === JSON.stringify(input);
    const jobs = count > 1 ? await submitBatch(input, count, "mix")
      : [await submitInput(input, "mix", false, d.auto ? { rows: [], notes: [], active } : undefined)];
    if (!page.visible || page.destroyed || (input.mix?.style === "auto" && !active()))
      wx.showToast({ title: "混剪任务已加入队列", icon: "none" });
    else if (count > 1) openPage(page, { url: "/pages/tasks/index" });
    else openTask(jobs[0].id, page);
  } catch (e) {
    error(e);
  } finally {
    if (!page.destroyed) page.setData({ busy: false });
  }
}
