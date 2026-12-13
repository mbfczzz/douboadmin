import type { Asset, Row } from "../services/types";
import { media } from "../services/media";

import type { AssetEditor } from "../services/page-contracts";

// One reference as the editor shows it: signed URLs, kind flags, video cover.
export function editorAsset(row: Row<Asset>) {
  const cover = row.data.thumbnailUrl;
  return {
    ...row,
    data: { ...row.data, url: media(row.data.url), thumbnailUrl: cover ? media(cover) : "" },
    isImage: row.data.type.startsWith("image/"),
    isVideo: row.data.type.startsWith("video/"),
    isAudio: row.data.type.startsWith("audio/"),
  };
}

export async function restoreEditorAssets(
  page: AssetEditor,
  ids: string[],
  read: (id: string) => Promise<Row<Asset>>,
) {
  const revision = ++page.assetRevision;
  page.restoreIds = [...ids];
  // Restoring replaces the list: an upload in flight is cancelled with it.
  page.setData({ assets: [], restoring: ids.length > 0, uploading: false, restoreError: "" });
  try {
    const rows = await Promise.all(ids.map(read));
    if (page.assetRevision !== revision) return;
    if (rows.some((r, i) => r.id !== ids[i])) throw new Error("素材不匹配");
    page.setData({ assets: rows.map(editorAsset) });
  } catch {
    if (page.assetRevision === revision)
      page.setData({
        restoreError: "参考素材未能恢复，请重试或清空后重新添加。",
      });
  } finally {
    if (page.assetRevision === revision) page.setData({ restoring: false });
  }
}

export function clearEditorAssets(page: AssetEditor) {
  page.assetRevision++;
  page.restoreIds = [];
  page.setData({
    assets: [],
    restoring: false,
    uploading: false,
    restoreError: "",
  });
}
