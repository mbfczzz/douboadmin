import { openPage } from "./navigation";
import { inApp } from "../services/platform";
import { error } from "./ui";

// Every video in the mini-program plays on the approved short-video plugin's
// page (微信审核：播放、观看服务), never in <video> or wx.previewMedia;
// scripts/check.mjs keeps it so. The video is handed over in memory, so a
// link to the player page cannot make it play anything else. The Android app
// has no mini-program plugin: it plays the video full screen with the
// system's media preview (Media SDK), compiled into the app only.
export function playVideo(page: object, src: string, title = "") {
  if (!src) return false;
  if (inApp()) {
    // As the plugin page: an address that is not http(s) is not played.
    if (!/^https?:\/\//.test(src)) {
      error(new Error("视频地址无效，请返回重试"));
      return false;
    }
    // #if NATIVE
    wx.previewMedia({ sources: [{ url: src, type: "video" }], showmenu: true, fail: () => error(new Error("视频暂时无法播放，请稍后重试")) });
    // #endif
    return true;
  }
  return openPage(page, {
    url: "/package-video/pages/player/index",
    success: (res) => res.eventChannel.emit("video", { src, title }),
  });
}
