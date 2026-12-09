import {
  request,
  error,
  upload,
  cancelled,
  chooseReferenceFile,
  checkUploadSize,
} from "../../utils/api";
import type { Row, Asset } from "../../services/types";
import { chooseSource, pickWorks } from "../../utils/work-picker";

import type { MixEditor as Editor } from "../../services/page-contracts";

export async function addAssets(page: Editor) {
  if (!page.data.config?.enabled) return;
  if (page.data.uploading || page.data.restoring || page.data.busy) return;
  if (page.data.assets.length >= 10) return error(new Error("最多添加 10 个素材"));
  const source = await chooseSource();
  if (!source || page.data.uploading || page.data.restoring || page.data.busy) return;
  if (source === "works") return addWorks(page);
  const revision = page.assetRevision;
  page.setData({ uploading: true });
  try {
    const remaining = 10 - page.data.assets.length;
    if (remaining <= 0) throw new Error("最多添加 10 个素材");
    const selected = await wx.chooseMedia({
      count: Math.min(9, remaining),
      mediaType: ["image", "video"],
      sourceType: ["album"],
    });
    for (const file of selected.tempFiles) {
      checkUploadSize(file.size, file.fileType === "video");
      if (revision !== page.assetRevision) return;
      const row = await upload(file.tempFilePath);
      if (revision !== page.assetRevision) return;
      page.setData({
        assets: [
          ...page.data.assets,
          { ...row, isImage: row.data.type.startsWith("image/") },
        ],
      });
    }
  } catch (e) {
    if (revision === page.assetRevision && !cancelled(e)) error(e);
  } finally {
    if (revision === page.assetRevision) page.setData({ uploading: false });
  }
}

// 从我的作品选择: pictures and videos made before join as uploads would
// (none twice), up to 10 in all.
async function addWorks(page: Editor) {
  const revision = page.assetRevision;
  const rows = await pickWorks(page, ["image", "video"], 10 - page.data.assets.length, {}, page.data.assets.map((a: Row<Asset>) => a.id));
  if (revision !== page.assetRevision || !rows.length) return;
  const have = new Set(page.data.assets.map((a: Row<Asset>) => a.id));
  const added = rows.filter((r) => !have.has(r.id)).map((r) => ({ ...r, isImage: r.data.type.startsWith("image/") }));
  page.setData({ assets: [...page.data.assets, ...added].slice(0, 10) });
}

export async function uploadMusic(page: Editor) {
  if (!page.data.config?.enabled) return;
  if (page.data.uploading || page.data.busy) return;
  const revision = page.assetRevision;
  page.setData({ uploading: true });
  try {
    const file = await chooseReferenceFile("audio");
    if (revision !== page.assetRevision) return;
    const row = await upload(file.path);
    if (revision === page.assetRevision)
      page.setData({
        musicId: "asset:" + row.id,
        musicLabel: row.data.name,
        musicIndex: 0,
      });
  } catch (e) {
    if (revision === page.assetRevision && !cancelled(e)) error(e);
  } finally {
    if (revision === page.assetRevision) page.setData({ uploading: false });
  }
}

export async function restoreMusic(page: Editor, revision: number) {
  const id = page.data.musicId;
  if (!id) {
    page.setData({ musicIndex: 0, musicLabel: "不使用背景音乐" });
    return;
  }
  if (!id.startsWith("asset:")) {
    page.setData({ musicIndex: 0, musicLabel: "请重新上传音乐文件" });
    return;
  }
  try {
    const row = await request<Row<Asset>>("/assets/" + id.slice(6));
    if (page.revision === revision && page.data.musicId === id)
      page.setData({ musicIndex: 0, musicLabel: row.data.name });
  } catch {
    if (page.revision === revision && page.data.musicId === id)
      page.setData({ musicLabel: "音乐未能恢复，请重新选择" });
  }
}
