import { openPage } from "./navigation";
import { choose } from "../services/choice";
import type { Row, Asset } from "../services/types";

// 我的作品 as materials, for 创作, AI混剪 and Agent: the files come back as
// an upload's would (GET /assets/{id}), without uploading again.
export type WorkKind = "image" | "video";

// Where the next material comes from: the phone's album or 我的作品 (the
// page's choice sheet; null when dismissed).
export function chooseSource(what = "图片和视频"): Promise<"album" | "works" | null> {
  return choose("添加素材", [
    { key: "album", title: "从手机相册选择", hint: what, icon: "image" },
    { key: "works", title: "从我的作品选择", hint: "用生成过的作品，不用重新上传", icon: "folder-open" },
  ]) as Promise<"album" | "works" | null>;
}

// What a model still takes of a kind: how many (of limit in all), how large
// (MB), how long a video (seconds, 0: any), and the seconds left of the
// videos' total (left, of total; 0: none); the picker greys what it would refuse.
export type KindRoom = { count: number; limit: number; sizeMB: number; seconds: number; total: number; left: number };

// The works the page has already (by id), handed to the picker as it opens
// (not in its address: up to 20 ids), shown there as 已添加.
let handed: string[] = [];
export function takeAdded() {
  const ids = handed;
  handed = [];
  return ids;
}

// The works picked, in order (none when the picker is left without 添加).
export function pickWorks(page: object, kinds: WorkKind[], max: number, rooms: Partial<Record<WorkKind, KindRoom>> = {}, added: string[] = []): Promise<Row<Asset>[]> {
  const room = (r: KindRoom) => [r.count, r.sizeMB, r.seconds, r.limit, r.total, r.left].join(",");
  const limits = kinds.map((k) => (rooms[k] ? `&${k}=${room(rooms[k]!)}` : "")).join("");
  handed = added;
  return picked(page, `/pages/work-picker/index?kinds=${kinds.join(",")}&max=${Math.max(1, max)}${limits}`);
}

// 截帧: a picture taken out of a video (none when left without one).
export const pickFrame = (page: object, asset: string) => picked(page, "/pages/mix/still?pick=1&asset=" + encodeURIComponent(asset));

// What a page opened to choose with sends back as "picked".
function picked(page: object, url: string): Promise<Row<Asset>[]> {
  return new Promise((resolve) => {
    let done = false;
    const finish = (rows?: Row<Asset>[]) => {
      if (!done) (done = true), resolve(rows || []);
    };
    const opened = openPage(page, {
      url,
      events: { picked: finish },
      fail: () => (wx.showToast({ title: "页面打开失败，请重试", icon: "none" }), finish([])),
    });
    if (opened === false) finish([]); // already leaving the page: nothing picked
  });
}
