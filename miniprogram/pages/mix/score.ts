import type { Input } from "../../services/types";
import type { MixEditor as Page } from "../../services/page-contracts";
import type { mixState } from "./state";

type Made = Pick<NonNullable<Input["mix"]>, "soundModel" | "aiMusic" | "musicNote" | "cutSounds">;

// The sounds made for the mix by the model in 模型管理, each at its price:
// AI 配乐 (an uploaded track wins) and 转场音效. Nothing unless switched on,
// and nothing sent to a server that does not offer them.
export function madeSounds(d: typeof mixState): Made {
  const model = d.config?.soundModel?.id;
  const music = d.autoScore && !d.musicId && d.musicVolume > 0;
  if (!model || !(music || d.autoCuts)) return {};
  const note = d.musicNote.trim();
  return {
    soundModel: model,
    ...(music ? { aiMusic: true, ...(note ? { musicNote: note } : {}) } : {}),
    ...(d.autoCuts ? { cutSounds: true } : {}),
  };
}

export const savedSounds = (mix?: Input["mix"]) =>
  ({ autoScore: !!mix?.aiMusic, autoCuts: !!mix?.cutSounds, musicNote: mix?.musicNote || "" });

export const scoreHandlers = {
  musicNote(this: Page, e: WechatMiniprogram.Input) {
    this.setData({ musicNote: e.detail.value });
  },
};
