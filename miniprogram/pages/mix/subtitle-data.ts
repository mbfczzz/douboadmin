import { request } from "../../services/request";
import { postInput } from "../../services/video-tools";
import type { Asset, Input, Row } from "../../services/types";
import { collect } from "../../utils/compat";
import type { MixConfig } from "./state";
import type { Line } from "./subtitle-lines";
import { parts, spread, textLines } from "./subtitle-lines";

export type SubtitleDraft = {
  source: Row<Asset> | null; config: MixConfig | null; lines: Line[];
  size: string; position: string; style: string;
};

const most = 300; // lines (server core MaxPostLines)

// The length a job is held for, as the server has it (api/mix_subtitles.go subtitleSource).
export function tier(config: MixConfig, file: Row<Asset>) {
  const seconds = file.data.duration || 0;
  if (!file.data.type.startsWith("video/") || seconds <= 0) throw new Error("请选择有时长的视频");
  const sizes = config.model?.durations || [], longest = config.toolSeconds || Math.max(0, ...sizes);
  if (seconds > longest) throw new Error(`暂时支持 ${longest > 60 && longest % 60 === 0 ? longest / 60 + " 分钟" : longest + " 秒"}以内的视频，请先剪短`);
  return sizes.filter((n) => n >= seconds).sort((a, b) => a - b)[0] || Math.ceil(seconds - 0.01);
}

// The clarity nearest above the video's own: an older server makes one of these.
export function clarity(config: MixConfig, { data }: Row<Asset>) {
  const sizes = config.model!.resolutions, short = Math.min(data.width || 0, data.height || 0);
  return sizes.find((r) => parseInt(r, 10) >= short) || sizes[sizes.length - 1];
}

// A 后期 job (as sharp as the video, in its Agent project), or a job of its own on an older server.
export function subtitleInput(d: SubtitleDraft): Input {
  const { source, config } = d;
  if (!source || !config?.enabled || !config.subtitles || !config.model) throw new Error("请先选择视频");
  const lines = d.lines.filter((l) => l.text.trim());
  if (!lines.length) throw new Error("请先添加字幕");
  const duration = tier(config, source);
  if (lines.length > most || lines.some((l) => l.end - l.start < 0.1)) throw new Error("字幕太多，视频里放不下，请精简几句");
  if (config.post) {
    const input = postInput(config, source.id, { subtitles: {
      position: d.position, size: d.size, lines: lines.map((l) => ({ text: l.text.trim(), at: l.start, to: l.end })),
    } });
    return { ...input, mix: { ...input.mix!, captionStyle: d.style } };
  }
  const prompt = lines.map((l) => l.text.trim()).join("\n"), limit = config.scriptLimit || 1000;
  if (Array.from(prompt).length > limit) throw new Error(`字幕最多 ${limit} 字，请精简`);
  return {
    kind: "mix", model: config.model.id, assets: [source.id], duration, prompt, ratio: "", resolution: clarity(config, source),
    mix: {
      style: "subtitles", keepOriginalAudio: true, musicVolume: 0, narration: false,
      captions: true, captionStyle: d.style,
      subtitles: { position: d.position, size: d.size, times: lines.map((l): [number, number] => [l.start, l.end]) },
    },
  };
}

const trackOf = (input?: Input) => input?.mix?.post?.subtitles || input?.mix?.subtitles;

export function restoreSubtitles(input?: Input) {
  const track = trackOf(input);
  return {
    size: track?.size || "normal", position: track?.position || "bottom",
    style: input?.mix?.captionStyle || "classic",
  };
}

// The lines of a saved job. One made without times had them shared out by
// length; 后期 that heard them itself has none written down.
export function savedLines(input: Input | undefined, seconds: number): Line[] {
  const post = input?.mix?.post;
  if (post) return (post.subtitles?.lines || []).map((l) => ({ text: l.text, start: l.at, end: l.to }));
  // A long line of an older job was shown a part at a time: it comes back as it showed.
  const times = input?.mix?.subtitles?.times;
  if (!times?.length) return collect(spread(textLines(input?.prompt || ""), seconds), parts);
  const texts = input!.prompt.split("\n");
  return collect(times.map(([start, end], i) => ({ text: texts[i] || "", start, end })), parts);
}

// What was heard, a line at a time as it shows (server postCaptions): what
// was said too quickly to be a line is left out whole, never a word of one.
export const shownLines = (lines: Line[]) =>
  collect(lines.filter((l) => l.end - l.start >= 0.2), parts).map((l) => ({ ...l, text: l.text.replace(/[，。、；：,.;: ]+$/, "") })).filter((l) => l.text);

// Only fetch words on explicit request. The server reuses the mix transcript.
export async function recognize(id: string, active: () => boolean) {
  const until = Date.now() + 6 * 60 * 1000;
  while (active() && Date.now() < until) {
    const result = await request<{ status: string; lines?: Line[] }>("/mix/transcript", "POST", { assetId: id });
    if (!active()) return [];
    if (result.status === "done") return result.lines || [];
    await new Promise((resolve) => setTimeout(resolve, 3000));
  }
  if (active()) throw new Error("识别超时，请稍后重试或手动输入");
  return [];
}
