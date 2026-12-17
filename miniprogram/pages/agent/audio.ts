import { chooseReferenceFile, error } from "../../utils/api";
import { choose } from "../../services/choice";
import { modelChoices } from "../../services/creation/models";
import type { Model, Row, Asset } from "../../services/types";
import { wording } from "../../services/platform";

// Audio in an Agent project (音频N): recorded or chosen from WeChat's chats,
// referenced by name only (the Agent does not hear it); 确认生成 sends it to
// a video model taking reference audio, within that model's lengths.

// What a piece may be: the longest any video model takes (each) and the
// shortest; null when none takes audio (the 音频 button is not shown).
export type AudioLimit = { max: number; min: number } | null;
export function audioLimit(models: Model[]): AudioLimit {
  let max = 0, min = 2;
  for (const m of modelChoices(models, "video")) {
    const rule = m.referenceRules?.omni_ref?.audio; // only for a model taking it in 全能参考
    if (!rule || !(m.referenceTypes || []).includes("audio")) continue;
    if ((rule.maxSeconds || 15) > max) (max = rule.maxSeconds || 15), (min = rule.minSeconds || 2);
  }
  return max ? { max, min } : null;
}

type Page = {
  data: { audio?: AudioLimit; uploading: boolean };
  setData(data: Record<string, unknown>): void;
};

// 音频: 录音 (the sheet; null: the recording comes back by its 使用) or a
// file from the chats; null when dismissed.
export async function pickAudio(page: Page): Promise<{ path: string }[] | null> {
  const limit = page.data.audio;
  if (!limit) return error(new Error("现在没有能参考音频的生成模型")), null;
  const how = await choose("添加音频", [
    { key: "record", title: "录音", hint: `最长 ${limit.max} 秒，最短 ${limit.min} 秒`, glyph: "/assets/glyphs/mic.png" },
    { key: "file", title: "选择音频文件", hint: wording("MP3 或 WAV，从微信聊天中选择", "MP3 或 WAV，从手机文件中选择"), icon: "folder-open" },
  ]);
  if (how === "record") page.setData({ recordOpen: true, recordMax: limit.max, recordMin: limit.min, recordSrc: "", recordLength: 0 });
  return how === "file" ? [await chooseReferenceFile("audio")] : null;
}

// A tap on an audio material: the sheet plays it (listening only: max 0).
export function listen(page: Page, m: Row<Asset>) {
  page.setData({ recordOpen: true, recordMax: 0, recordSrc: m.data.url, recordLength: m.data.duration || 0 });
}
