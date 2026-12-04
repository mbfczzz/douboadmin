import { ask } from "../../services/dialog";
import { promptSeconds } from "../../utils/prompt-length";
import { updateEstimate } from "./estimate";
import type { SubmitEditor as Editor } from "./editor-types";

// The prompt says how long the video is ("做一个15秒的…视频") but 时长 is
// set otherwise (often left at its default): asked before submitting, the
// model's nearest length offered. 一键复刻 follows the original's length.
// Nothing to ask: undefined at once, so submitting goes on unchanged.
export function matchPromptLength(page: Editor): Promise<void> | undefined {
  const d = page.data;
  if (d.kind !== "video" || d.feature === "remake" || !d.durations.length) return;
  const said = promptSeconds(d.prompt);
  if (!said) return;
  const target = d.durations.reduce((best, n) => (Math.abs(n - said) < Math.abs(best - said) ? n : best), d.durations[0]);
  if (target === d.duration) return;
  return askLength(page, said, target);
}

async function askLength(page: Editor, said: number, target: number) {
  const d = page.data;
  const note = target === said ? "" : `，该模型最接近的时长是 ${target} 秒`;
  const use = await ask({
    title: "时长与提示词不一致",
    content: `提示词写的是 ${said} 秒，当前时长为 ${d.duration} 秒${note}。`,
    confirmText: `按 ${target} 秒生成`,
    cancelText: `保持 ${d.duration} 秒`,
  });
  if (!use || page.destroyed) return;
  page.setData({ duration: target, durationIndex: d.durations.indexOf(target), durationChosen: true });
  updateEstimate(page);
}
