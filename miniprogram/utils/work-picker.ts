import { openPage } from "./navigation";
import type { Row, Asset } from "../services/types";

// 我的作品 as materials, for 创作, AI混剪 and Agent: the files come back as
// an upload's would (GET /assets/{id}), without uploading again.
export type WorkKind = "image" | "video";

// Where the next material comes from: the phone's album or 我的作品
// (WeChat's own sheet; null when dismissed).
export function chooseSource(): Promise<"album" | "works" | null> {
  return new Promise((resolve) =>
    wx.showActionSheet({
      itemList: ["从手机相册选择", "从我的作品选择"],
      success: (r) => resolve(r.tapIndex === 1 ? "works" : "album"),
      fail: () => resolve(null),
    }),
  );
}

// The works picked, in order (none when the picker is left without 添加).
export function pickWorks(page: object, kinds: WorkKind[], max: number): Promise<Row<Asset>[]> {
  return new Promise((resolve) => {
    let done = false;
    const finish = (rows?: Row<Asset>[]) => {
      if (!done) (done = true), resolve(rows || []);
    };
    const opened = openPage(page, {
      url: `/pages/work-picker/index?kinds=${kinds.join(",")}&max=${Math.max(1, max)}`,
      events: { picked: finish },
      fail: () => (wx.showToast({ title: "页面打开失败，请重试", icon: "none" }), finish([])),
    });
    if (opened === false) finish([]); // already leaving the page: nothing picked
  });
}
