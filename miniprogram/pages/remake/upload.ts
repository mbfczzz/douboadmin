import { chooseReferenceFile, upload, media, cancelled, error } from "../../utils/api";
import { longestReference, MIN_CLIP_SECONDS } from "../../services/reference-clip";
import type { Row, Asset } from "../../services/types";

// 一键复刻 from a video on the phone (not only a Douyin link): uploaded as
// the user's material, then remade like any other (services/hot-import.ts).
type Page = {
  data: { loading: boolean; busy: boolean; uploadingVideo: boolean; uploadPercent: number };
  id: string;
  uploadId: string;
  revision: number;
  destroyed: boolean;
  setData(data: Record<string, unknown>): void;
  start(): Promise<void>;
};

// A video attached to an Agent conversation is already an uploaded asset.
export function useUpload(page: Page, row: Row<Asset>, limit: number, duration?: number) {
  if (page.destroyed) return;
  page.revision++;
  page.id = "";
  page.uploadId = row.id;
  const seconds = Math.round(row.data.duration || duration || 0);
  const tooLong = !!limit && seconds > limit;
  const video = { id: "", uploaded: true, title: "我上传的视频", url: media(row.data.url), cover: row.data.thumbnailUrl ? media(row.data.thumbnailUrl) : "", author: "", dateText: "" };
  page.setData({ video, seconds, tooLong, limit, imagePost: false, loadError: "", loading: false });
  if (!tooLong) void page.start();
}

export const uploadHandlers = {
  async uploadVideo(this: Page) {
    if (this.data.loading || this.data.busy || this.data.uploadingVideo) return;
    this.setData({ uploadingVideo: true, uploadPercent: -1 });
    try {
      const file = await chooseReferenceFile("video");
      // Too long for any model: say so before spending the upload.
      const limit = await longestReference().catch(() => 0);
      if (limit && Math.round(file.duration || 0) > limit) {
        if (!this.destroyed) error(new Error(`这个视频 ${Math.round(file.duration || 0)} 秒，参考视频最长只能 ${limit} 秒，生成不了，请换一条 ${limit} 秒以内的视频`));
        return;
      }
      if (file.duration && file.duration < MIN_CLIP_SECONDS - 0.05) {
        if (!this.destroyed) error(new Error(`这个视频只有 ${Math.floor(file.duration * 10) / 10} 秒，参考视频至少需要 ${MIN_CLIP_SECONDS} 秒，请换一条更长的视频`));
        return;
      }
      // The button shows how far the upload is (a long video takes a while).
      let shown = -1;
      const row = await upload(file.path, false, undefined, (p) => {
        if (!this.destroyed && p !== shown) this.setData({ uploadPercent: (shown = p) });
      });
      useUpload(this, row, limit, file.duration);
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ uploadingVideo: false });
    }
  },
};
