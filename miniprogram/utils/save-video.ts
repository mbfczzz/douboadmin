import { request, saveFailed } from "./api";
import { media } from "../services/media";
import type { Asset, Row } from "../services/types";

// Saves one of the user's own videos (an asset: an upload, a work, a Douyin
// video read by 一键复刻 or 拆解反推) to the phone's album, its address
// fetched afresh (a signed one may have expired since the page loaded).
let saving = false;

export async function saveVideo(assetId: string) {
  if (saving) return;
  saving = true;
  wx.showToast({ title: "正在保存到相册…", icon: "none", duration: 3000 });
  try {
    const row = await request<Row<Asset>>("/assets/" + assetId);
    const file = await new Promise<WechatMiniprogram.DownloadFileSuccessCallbackResult>((resolve, reject) =>
      wx.downloadFile({ url: media(row.data.url), success: resolve, fail: reject }));
    if (file.statusCode !== 200) throw new Error("下载失败，请重试");
    await wx.saveVideoToPhotosAlbum({ filePath: file.tempFilePath });
    wx.showToast({ title: "已保存到相册", icon: "success" });
  } catch (e) {
    saveFailed(e);
  } finally {
    saving = false;
  }
}
