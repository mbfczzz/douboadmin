import { AuthCancelledError, cancelled, media, request, saveFailed, sessionUserId } from "./api";
import type { Asset, Row } from "../services/types";

const asset = async (id: string) => (await request<Row<Asset>>("/assets/" + id)).data;
const isAndroid = () => (wx.getDeviceInfo?.() ?? wx.getSystemInfoSync?.())?.platform === "android";

export function videoSaveNotice() {
  // The album API doesn't expose the destination for playback verification.
  if (isAndroid()) wx.showToast({ title: "请在相册确认视频可播放", icon: "none" });
  else wx.showToast({ title: "已保存到相册", icon: "success" });
}

function log(stage: string, id: string, expected: number, actual: number) {
  try {
    const device = wx.getDeviceInfo?.();
    wx.getRealtimeLogManager?.().info("video-save", stage, id, expected, actual,
      device?.model, device?.system, wx.getAppBaseInfo?.().version);
  } catch { /* Diagnostics must not interrupt a save. */ }
}

// Keep the source alive while the album consumes it. Clean up abandoned
// downloads on the next save if WeChat stopped before the timer ran.
function stagingPath() {
  const fs = wx.getFileSystemManager();
  const dir = wx.env.USER_DATA_PATH;
  const now = Date.now();
  fs.readdir({
    dirPath: dir,
    success: ({ files }) => {
      for (const file of files) {
        const match = /^doubo-video-(\d{13})-\d+\.mp4$/.exec(file);
        if (match && now - Number(match[1]) > 3600000) fs.unlink({ filePath: dir + "/" + file });
      }
    },
  });
  return dir + "/doubo-video-" + now + "-" + Math.floor(Math.random() * 1e9) + ".mp4";
}

async function download(url: string, path?: string) {
  let length = 0, expected = 0;
  const file = await new Promise<WechatMiniprogram.DownloadFileSuccessCallbackResult>((resolve, reject) => {
    const task = wx.downloadFile({ url, ...(path && { filePath: path }), success: resolve, fail: reject });
    task?.onHeadersReceived?.(({ header }) => {
      const key = Object.keys(header).find(k => k.toLowerCase() === "content-length");
      if (key) length = Number(header[key]);
    });
    if (path) task?.onProgressUpdate?.(({ totalBytesExpectedToWrite }) => {
      if (totalBytesExpectedToWrite > 0) expected = totalBytesExpectedToWrite;
    });
  });
  if (file.statusCode !== 200) throw new Error("下载失败，请重试");
  return { src: file.filePath || file.tempFilePath, length: length || expected };
}

function sizeOf(path: string) {
  const stat = wx.getFileSystemManager().statSync(path);
  return Array.isArray(stat) ? 0 : stat.size;
}

// The whole file arrived: as many bytes as the server has.
function complete(path: string, expected: number) {
  try {
    return expected > 0 && sizeOf(path) === expected;
  } catch { return false; }
}

export async function saveToAlbum(url: string, image = false, active = () => true, assetId = "") {
  if (!active()) return false;
  if (image) {
    const { src } = await download(url);
    if (!active()) return false;
    await wx.saveImageToPhotosAlbum({ filePath: src });
    return true;
  }
  const android = isAndroid();
  let useTemp = false;
  for (let attempt = 0; attempt < 2; attempt++) {
    if (!active()) return false;
    let path = "", stage = "asset", expected = 0, actual = 0;
    let saved = false;
    try {
      const data = assetId && (android || !url || attempt) ? await asset(assetId) : null;
      if (!active()) return false;
      const source = data ? media(data.url) : url;
      const mp4 = data?.type === "video/mp4" || /\.mp4(?:[?#]|$)/i.test(source);
      if (android && mp4 && !useTemp) path = stagingPath();
      stage = "download";
      const { src, length } = await download(source, path || undefined);
      if (!active()) return false;
      if (!src) throw new Error("未下载到视频");
      if (android) {
        stage = "size";
        expected = data?.size || length;
        actual = sizeOf(src);
        if (!actual || actual !== expected || (length && length !== actual))
          throw new Error("视频下载不完整，请重试");
      }
      stage = "video";
      if (wx.getVideoInfo) {
        const v = await wx.getVideoInfo({ src }).catch(() => null);
        // Some phones cannot read a good video's details here, yet their
        // album takes it: only a file not known to be whole is refused.
        if (!v || ![v.duration, v.size, v.width, v.height].every(n => n > 0)) {
          if (!android && !complete(src, data?.size || length)) throw new Error("视频无法读取，请重试");
          if (android) log("unreadable", assetId, expected, actual);
        }
      }
      if (!active()) return false;
      stage = "album";
      await wx.saveVideoToPhotosAlbum({ filePath: src });
      saved = true;
      if (android) log("accepted", assetId, expected, actual);
      return true;
    } catch (e) {
      if (cancelled(e) || e instanceof AuthCancelledError) return false;
      if (android) log(stage, assetId, expected, actual);
      const message = (e as { errMsg?: string })?.errMsg || (e as Error)?.message || "";
      // An album that cannot take the staged file may take WeChat's own copy.
      const refused = stage === "album" && (!path || /auth|permission|den(y|ied)/i.test(message));
      if (refused || attempt) throw e;
      if (stage === "album") useTemp = true;
      // A large file may exceed the user directory quota.
      if (path && stage === "download" && /quota|storage|space|limit|exceed|size|enospc/i.test(message))
        useTemp = true;
    } finally {
      if (path) {
        const remove = () => wx.getFileSystemManager().unlink({ filePath: path });
        if (saved) setTimeout(remove, 60000);
        else remove();
      }
    }
  }
  return false;
}

let saving = false;
export async function saveVideo(assetId: string) {
  if (saving) return;
  saving = true;
  const owner = sessionUserId();
  const current = () => sessionUserId() === owner;
  wx.showToast({ title: "正在保存到相册…", icon: "none", duration: 3000 });
  try {
    if (await saveToAlbum("", false, current, assetId) && current()) videoSaveNotice();
  } catch (e) {
    if (current()) saveFailed(e);
  } finally {
    saving = false;
  }
}
