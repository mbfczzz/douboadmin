import { request } from "../../services/request";
import type { Asset, Input, Row } from "../../services/types";
import type { MixConfig } from "./state";
import type { Line } from "./subtitle-lines";
import { spread, textLines } from "./subtitle-lines";

export type SubtitleDraft = {
  source: Row<Asset> | null; config: MixConfig | null; lines: Line[];
  size: string; position: string; style: string; resolution: string;
};

export function tier(config: MixConfig, file: Row<Asset>) {
  const seconds = file.data.duration || 0;
  if (!file.data.type.startsWith("video/") || seconds <= 0) throw new Error("请选择有时长的视频");
  const sizes = config.model?.durations || [];
  const bucket = sizes.filter((n) => n >= seconds).sort((a, b) => a - b)[0];
  if (!bucket) throw new Error(`暂时支持 ${Math.max(0, ...sizes)} 秒以内的视频，请先剪短`);
  return bucket;
}

export function subtitleInput(d: SubtitleDraft): Input {
  const { source, config } = d;
  if (!source || !config?.enabled || !config.subtitles || !config.model) throw new Error("请先选择视频");
  const lines = d.lines.filter((l) => l.text.trim());
  const prompt = lines.map((l) => l.text.trim()).join("\n");
  if (!prompt) throw new Error("请先添加字幕");
  const limit = config.scriptLimit || 1000;
  if (Array.from(prompt).length > limit) throw new Error(`字幕最多 ${limit} 字，请精简`);
  return {
    kind: "mix", model: config.model.id, assets: [source.id], duration: tier(config, source),
    prompt, ratio: "", resolution: d.resolution,
    mix: {
      style: "subtitles", keepOriginalAudio: true, musicVolume: 0, narration: false,
      captions: true, captionStyle: d.style,
      subtitles: {
        position: d.position, size: d.size,
        times: lines.map((l): [number, number] => [l.start, l.end]),
      },
    },
  };
}

export function restoreSubtitles(input?: Input) {
  const track = input?.mix?.subtitles;
  return {
    size: track?.size || "normal", position: track?.position || "bottom",
    style: input?.mix?.captionStyle || "classic",
  };
}

// The lines of a saved job. One made without times had them shared out by length.
export function savedLines(input: Input | undefined, seconds: number): Line[] {
  const times = input?.mix?.subtitles?.times;
  if (!times?.length) return spread(textLines(input?.prompt || ""), seconds);
  const texts = input!.prompt.split("\n");
  return times.map(([start, end], i) => ({ text: texts[i] || "", start, end }));
}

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
