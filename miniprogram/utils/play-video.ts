import { openPage } from "./navigation";

// Every video in the mini-program plays on the approved short-video plugin's
// page (微信审核：播放、观看服务), never in <video> or wx.previewMedia;
// scripts/check.mjs keeps it so. The video is handed over in memory, so a
// link to the player page cannot make it play anything else.
export function playVideo(page: object, src: string, title = "") {
  if (!src) return false;
  return openPage(page, {
    url: "/package-video/pages/player/index",
    success: (res) => res.eventChannel.emit("video", { src, title }),
  });
}
