import { editorAsset } from "../../utils/editor-assets";
import { error, upload, cancelled } from "../../utils/api";
import { addReference, audioRoom, referenceError, selectedModel } from "./references";
import type { ReferenceEditor as Editor } from "../../pages/create/editor-types";
import type { Row, Asset } from "../types";
import { choose } from "../choice";

// The 音频 tile: 录音 (the sheet, as long as the model still takes) or a
// file from WeChat's chats, as before.
export async function addAudio(page: Editor) {
  const d = page.data;
  if (d.uploading || d.restoring || d.busy || d.modelsLoading || d.modelError) return;
  const model = selectedModel(page);
  if (!model || !(model.referenceTypes || []).includes("audio")) return error(new Error("当前模型不支持此参考素材"));
  const room = audioRoom(model, page.data.assets);
  page.setData({ assetsOpen: false }); // one sheet at a time
  const choice = await choose("添加音频", [
    { key: "record", title: "录音", hint: room.max >= room.min ? `最长 ${room.max} 秒，最短 ${room.min} 秒` : "参考音频已到上限", off: room.max < room.min, glyph: "/assets/glyphs/mic.png" },
    { key: "file", title: "选择音频文件", hint: "MP3 或 WAV，从微信聊天中选择", icon: "folder-open" },
  ]);
  if (choice === "file") return addReference(page, "audio");
  if (choice !== "record") return;
  const more = referenceError(model, [...page.data.assets, { id: "new", data: { type: "audio/pending", size: 0 } } as Row<Asset>]);
  if (more) return error(new Error(more));
  if (room.max < room.min) return error(new Error(`${model.name} 的参考音频加起来已到上限，请先移除一段`));
  page.setData({ assetsOpen: false, recordOpen: true, recordMax: room.max, recordMin: room.min });
}

// 使用 in the 录音 sheet: the recording uploads and joins the references,
// checked as a chosen file is.
export async function useRecording(page: Editor, recording: { path: string; duration: number }) {
  if (page.data.uploading) return; // one recording at a time
  page.setData({ recordOpen: false });
  const revision = page.assetRevision;
  page.setData({ uploading: true });
  try {
    const row = await upload(recording.path);
    if (revision !== page.assetRevision) return;
    if (!row.data.duration) row.data.duration = recording.duration; // as recorded, if the server could not read it
    const current = selectedModel(page);
    if (!current) throw new Error("模型配置已更新，请重新选择模型");
    const problem = referenceError(current, [...page.data.assets, row]);
    if (problem) throw new Error(problem);
    page.setData({ assets: [...page.data.assets, editorAsset(row)] });
    page.refreshParameters?.();
  } catch (e) {
    if (revision === page.assetRevision && !cancelled(e)) error(e);
  } finally {
    if (revision === page.assetRevision) page.setData({ uploading: false });
  }
}
