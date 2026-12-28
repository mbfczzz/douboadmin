import { error, sessionUserId, submitInput, submitBatch, openTask, openPage, isNavigating } from "../../utils/api";
import type { Input } from "../../services/types";
import { submitMixVersions } from "./variants";
import { boardInputs } from "./boards";
import { madeSounds } from "./score";
import { varyInput } from "./vary";
import { poolInput } from "./pool-state";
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
      ...(d.auto && d.look && d.looks.length ? { look: d.look } : {}),
      // Newer choices go only when on: a server older than them refuses any
      // field it does not know.
      ...(!d.auto && d.transcribe ? { transcribe: true, ...(d.trim ? { trim: true } : {}) } : {}),
      ...(!d.auto && d.captions && config.captionStyles ? { captionStyle: d.captionStyle } : {}),
      ...(!d.auto && d.captions && config.captionPlaces && d.captionPlace !== "bottom" ? { captionPlace: d.captionPlace } : {}),
      ...varyInput(d),
      ...poolInput(d),
      ...(!d.auto && d.arrange ? { arrange: true } : {}),
      ...madeSounds(d),
      music: d.musicId,
      musicVolume: d.musicVolume / 100,
    },
  };
}

// 开始混剪: what is missing is said first; the price is confirmed (按秒)
// before the job goes, then its 任务详情 opens.
export async function startMix(page: Page) {
  const d = page.data;
  if (d.busy || d.planning || d.uploading || d.restoring || d.rewriting || isNavigating(page)) return;
  if (d.musicIssue) return error(new Error(d.musicIssue));
  if (d.auto && !d.config?.autoFilm) return error(new Error("AI 自动混剪暂不可用，请改用手动混剪"));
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
    const preview = d.auto && d.plans.length > 0;
    if (preview && !d.config?.storyboard) throw new Error("当前版本暂不支持分镜，请返回修改设置");
    if (preview && d.change.trim()) throw new Error("请先应用修改要求，或清空后提交当前版");
    const count = d.auto ? 1 : Math.min(d.count, d.config?.maxVariants || 1);
    const base = mixInput(d), visit = page.revision, user = sessionUserId();
    const build = () => preview ? boardInputs(page.data, mixInput(page.data)) : Array<Input>(count).fill(mixInput(page.data));
    const inputs = build();
    if (!inputs.length) throw new Error("请至少选中一个版本");
    const snapshot = JSON.stringify(inputs);
    const batch = inputs.length > 1;
    // A pre-upgrade API cannot resume a new batch. Sending it through
    // submitBatch would allocate a new key and charge completed lanes twice.
    if (batch && !d.config?.distinctBatch) {
      if (wx.getStorageSync("mix-versions:" + user)?.[snapshot]) throw new Error("原批次暂时无法续交，请稍后重试");
      if (preview) throw new Error("当前仅可选择一个版本");
    }
    const active = () => page.visible && !page.destroyed && visit === page.revision && user === sessionUserId()
      && (page.data.auto || count === Math.min(page.data.count, page.data.config?.maxVariants || 1))
      && (!preview || JSON.stringify(page.data.assets.map(a => a.id)) === JSON.stringify(base.assets))
      && JSON.stringify(build()) === snapshot;
    const legacy = !preview && batch && wx.getStorageSync("pending-mix")?.fingerprint === JSON.stringify([base, count]);
    const distinct = batch && d.config?.distinctBatch && !legacy;
    const jobs = !batch
      ? [await submitInput(inputs[0], "mix", false, d.auto ? { rows: [], notes: [], active } : undefined)]
      : distinct ? await submitMixVersions(inputs, active)
      : await submitBatch(base, count, "mix");
    if (!page.visible || page.destroyed || ((base.mix?.style === "auto" || distinct) && !active()))
      wx.showToast({ title: "混剪任务已加入队列", icon: "none" });
    else if (batch) openPage(page, { url: "/pages/tasks/index" });
    else openTask(jobs[0].id, page);
  } catch (e) {
    error(e);
  } finally {
    if (!page.destroyed) page.setData({ busy: false });
  }
}
