import fs from "node:fs";
import path from "node:path";

// 微信审核 (播放、观看服务): every video plays on the approved short-video
// plugin's page (utils/play-video.ts, components/video-cover), so a
// <video>, a live player, 视频号 videos or lives, a video context or
// wx.previewMedia anywhere in the mini-program's own code fails the build
// (comment lines aside).
const forbidden = [
  [/\.wxml$/, /<(video|live-player|channel-video|channel-live)(?=[\s/>]|$)/, "<$1>"],
  [/\.(ts|js)$/, /\b(previewMedia|createVideoContext|createLivePlayerContext|openChannelsActivity|openChannelsLive|openChannelsEvent)\s*\(/, "wx.$1"],
];
const comment = /^\s*(\/\/|\/?\*|<!--)/;

export function videoPlaybackErrors(root) {
  const errors = [];
  const walk = (dir) => {
    for (const item of fs.readdirSync(dir, { withFileTypes: true })) {
      if (["node_modules", "miniprogram_npm", "scripts", "typings"].includes(item.name)) continue;
      const p = path.join(dir, item.name);
      if (item.isDirectory()) { walk(p); continue; }
      for (const [file, pattern, name] of forbidden) {
        if (!file.test(p)) continue;
        const lines = fs.readFileSync(p, "utf8").split("\n");
        lines.forEach((line, i) => {
          const m = !comment.test(line) && line.match(pattern);
          const relative = path.relative(root, p).split(path.sep).join("/");
          if (m) errors.push(`${relative}:${i + 1}: ${name.replace("$1", m[1])} plays video outside the approved plugin; use playVideo (utils/play-video.ts) or <video-cover>`);
        });
      }
    }
  };
  walk(root);
  return errors;
}
