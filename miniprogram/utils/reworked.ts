import type { Job } from "../services/types";

// What a job did to finished videos, and to their subtitles: by 后期, or on
// the page of one tool (server core/reworked.go names the steps alike).
const SOUNDS: Record<string, string> = { redub: "重新配音", cast: "多角色配音", effects: "配音效", music: "配乐" };

// titled: it burned subtitles in. redo: the page that does it over from the
// original, set up as it was; a one-tap 加字幕 or 去字幕 is put right there.
export type Reworked = { steps: string; titled: boolean; redo: string };

export function reworked({ id, input, stage }: Job): Reworked {
  const { mix, prompt } = input, post = mix?.post, sound = mix?.sound;
  const steps = post ? prompt || "后期处理" : mix?.removeSubtitles ? "去字幕" : mix?.subtitles ? "加字幕"
    : sound ? (sound.action === "translate" ? "翻译成" + sound.language : sound.stem === "backing" ? "去掉人声" : SOUNDS[sound.action] || "只留人声") : "";
  const page = steps === "加字幕" ? "subtitles" : steps === "去字幕" ? "remove-subtitles" : sound ? "sound" : "";
  return {
    steps, titled: !!(post ? post.subtitles : mix?.captions) && !stage?.includes("没有加字幕"),
    redo: page && `/pages/mix/${page}?job=${encodeURIComponent(id)}`,
  };
}
