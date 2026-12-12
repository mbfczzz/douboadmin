import type { Asset, Input, Row } from "../../services/types";
import type { MixConfig } from "./state";
import { tier } from "./subtitle-data";

export type Box = { x: number; y: number; width: number; height: number };
export const defaultBox: Box = { x: 9, y: 78, width: 82, height: 11 };
export type Frame = { width: number; height: number; image: string; hasTrack: boolean };

export function clamp(value: number, min: number, max: number) {
  return Math.max(min, Math.min(max, Math.round(value)));
}

export function resizeBox(box: Box, width: number, height: number): Box {
  const w = clamp(width, 5, 100), h = clamp(height, 2, 25);
  return {
    x: clamp(box.x + (box.width - w) / 2, 0, 100 - w),
    y: clamp(box.y + (box.height - h) / 2, 0, 100 - h),
    width: w, height: h,
  };
}

export function frameSize(ratio: number) {
  const info = wx.getWindowInfo();
  const w = Math.min(info.windowWidth - 32, 600);
  const h = Math.min(480, Math.max(200, info.windowHeight * 0.41));
  const width = Math.min(w, ratio * h);
  return { frameWidth: Math.round(width), frameHeight: Math.round(width / ratio) };
}

type Removal = {
  source: Row<Asset> | null; config: MixConfig | null; box: Box; resolution: string;
  trackOnly: boolean; hasTrack: boolean; partial: boolean; start: number; end: number; ticks: number;
};

// UI sliders use tenths of a second. The last tick always includes the
// entire final frame, even when the source length isn't an exact tenth.
export function region(d: Removal) {
  return {
    ...d.box, start: d.partial ? d.start / 10 : 0,
    end: d.partial && d.end < d.ticks ? d.end / 10 : 0,
  };
}

export function removalInput(d: Removal): Input {
  const { source, config, trackOnly } = d;
  if (!source || !config?.enabled || !config.removeSubtitles || !config.model) throw new Error("请先选择视频");
  if (trackOnly && !d.hasTrack) throw new Error("未发现独立字幕轨，请改用框选修补");
  const area = region(d);
  const end = area.end || source.data.duration || 0;
  if (!trackOnly && end - area.start < 0.099) throw new Error("处理时段至少需要 0.1 秒");
  return {
    kind: "mix", model: config.model.id, assets: [source.id], duration: tier(config, source),
    prompt: trackOnly ? "移除独立字幕轨" : "视频去字幕", ratio: "",
    resolution: trackOnly ? config.model.resolutions[0] : d.resolution,
    mix: {
      style: "remove-subtitles", keepOriginalAudio: true, musicVolume: 0, narration: false, captions: false,
      removeSubtitles: trackOnly ? { trackOnly: true } : area,
    },
  };
}
