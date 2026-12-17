import { editorAsset } from "../../utils/editor-assets";
import { error, upload, cancelled } from "../../utils/api";
import { addReference, audioRoom, referenceError, selectedModel } from "./references";
import type { ReferenceEditor as Editor } from "../../pages/create/editor-types";
import type { Row, Asset } from "../types";
import { choose } from "../choice";
import { wording } from "../platform";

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
    { key: "file", title: "选择音频文件", hint: wording("MP3 或 WAV，从微信聊天中选择", "MP3 或 WAV，从手机文件中选择"), icon: "folder-open" },
  ]);
  if (choice === "file") return addReference(page, "audio");
  if (choice !== "record") return;
  const more = referenceError(model, [...page.data.assets, { id: "new", data: { type: "audio/pending", size: 0 } } as Row<Asset>]);
  if (more) return error(new Error(more));
  if (room.max < room.min) return error(new Error(`${model.name} 的参考音频加起来已到上限，请先移除一段`));
  page.setData({ assetsOpen: false, recordOpen: true, recordMax: room.max, recordMin: room.min, recordSrc: "", recordLength: 0, recordReplace: "" });
}

// An audio reference tapped: the sheet plays it; 重录 records one to take
// its place, as long as the model takes beside the others.
// Listening is always open; 重录 only while the references can change and
// the model takes audio (else max 0: the sheet only plays).
export function reviewAudio(page: Editor, id: string) {
  const asset = page.data.assets.find((a) => a.id === id);
  if (!asset) return;
  const d = page.data, model = selectedModel(page);
  const can = model && (model.referenceTypes || []).includes("audio") && !d.uploading && !d.busy && !d.restoring && !d.modelsLoading && !d.modelError;
  const room = can ? audioRoom(model, d.assets.filter((a) => a.id !== id)) : { max: 0, min: 2 };
  page.setData({ recordOpen: true, recordMax: room.max, recordMin: room.min, recordSrc: asset.data.url, recordLength: asset.data.duration || 0, recordReplace: id });
}

// 使用 in the 录音 sheet: the recording uploads and joins the references,
// checked as a chosen file is.
export async function useRecording(page: Editor, recording: { path: string; duration: number }) {
  if (page.data.uploading) return; // one recording at a time
  const replace = page.data.recordReplace; // 重录 of a reference: in its place
  page.setData({ recordOpen: false, recordSrc: "", recordReplace: "" });
  const revision = page.assetRevision;
  page.setData({ uploading: true });
  try {
    const row = await upload(recording.path);
    if (revision !== page.assetRevision) return;
    if (!row.data.duration) row.data.duration = recording.duration; // as recorded, if the server could not read it
    const current = selectedModel(page);
    if (!current) throw new Error("模型配置已更新，请重新选择模型");
    const list = page.data.assets.some((a) => a.id === replace) ? page.data.assets.map((a) => (a.id === replace ? row : a)) : [...page.data.assets, row];
    const problem = referenceError(current, list);
    if (problem) throw new Error(problem);
    page.setData({ assets: list.map((a) => (a === row ? editorAsset(row) : a)) });
    page.refreshParameters?.();
  } catch (e) {
    if (revision === page.assetRevision && !cancelled(e)) error(e);
  } finally {
    if (revision === page.assetRevision) page.setData({ uploading: false });
  }
}
