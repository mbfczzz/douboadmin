import { error, submitInput, submitBatch, openTask, openPage, isNavigating } from "../../utils/api";
import type { Row, Asset, Input } from "../../services/types";
import type { mixState, MixConfig } from "./state";

type Page = {
  data: typeof mixState;
  visible: boolean;
  destroyed: boolean;
  setData(data: Record<string, unknown>): void;
};

// The AI混剪 job the page describes (server api/mix.go checks it again).
export function mixInput(d: typeof mixState): Input {
  const config = d.config as MixConfig;
  const voices = config.voiceModels?.[d.modelIndex];
  return {
    kind: "mix",
    model: config.model?.id || "",
    prompt: d.script,
    assets: d.assets.map((a: Row<Asset>) => a.id),
    ratio: d.ratio,
    resolution: d.resolution,
    duration: d.duration,
    voice: d.narration ? voices?.voices[d.voiceIndex] || "" : "",
    mix: {
      style: d.style,
      keepOriginalAudio: d.keepOriginalAudio,
      narration: d.narration,
      ttsModel: d.narration ? voices?.id || "" : "",
      captions: d.captions,
      // Newer choices go only when on: a server older than them refuses any
      // field it does not know.
      ...(d.transcribe ? { transcribe: true } : {}),
      ...(d.transcribe && d.trim ? { trim: true } : {}),
      ...(d.captions && d.config?.captionStyles ? { captionStyle: d.captionStyle } : {}),
      ...(d.arrange ? { arrange: true } : {}),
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
  const missing = !d.config?.enabled
    ? d.config?.message || d.loadError || (d.loading ? "正在加载，请稍候" : "AI混剪暂未开放")
    : !d.assets.length
      ? "先添加图片或视频素材"
      : d.restoreError
        ? d.restoreError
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
    const count = Math.min(d.count, d.config?.maxVariants || 1);
    const jobs = count > 1 ? await submitBatch(mixInput(d), count, "mix") : [await submitInput(mixInput(d), "mix")];
    if (!page.visible || page.destroyed) wx.showToast({ title: "混剪任务已加入队列", icon: "none" });
    else if (count > 1) openPage(page, { url: "/pages/tasks/index" });
    else openTask(jobs[0].id, page);
  } catch (e) {
    error(e);
  } finally {
    if (!page.destroyed) page.setData({ busy: false });
  }
}
