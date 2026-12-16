import { request, error, enterPage, replacePage } from "../../utils/api";
import { hotView } from "../../services/hot-video";
import { startRemake, startUploadRemake } from "../../services/hot-import";
import { uploadHandlers, useUpload } from "./upload";
import { passRemake, takeRemake } from "../../services/remake-entry";
import type { RemakeEntry } from "../../services/remake-entry";
import { longestReference } from "../../services/reference-clip";
import { pickHandlers } from "./picks";
import type { HotVideo } from "../../services/hot-video";

// An original longer than any model takes as a reference (Seedance 2.5:
// 30 s) cannot be remade: the page says so and does not start.

// 一键复刻 (after Clipcat's flow): a hot video (做同款) or a pasted Douyin link,
// Starting adds a task
// to the queue (services/hot-import.ts) that saves the original without
// watermark and breaks it down; its task page handles replacements and generation.
Page({
  ...uploadHandlers,
  ...pickHandlers,
  data: {
    video: null as ReturnType<typeof hotView> | null,
    seconds: 0,
    tooLong: false,
    imagePost: false, // a 图文 post: nothing to remake
    limit: 0, // the longest reference any model takes, when tooLong
    loading: false,
    loadError: "",
    link: "",
    busy: false,
    uploadingVideo: false,
    uploadPercent: -1, // upload progress of a video from the phone (upload.ts)
    pickWords: [] as string[], // remake ideas while nothing is chosen (picks.ts)
    pickWord: "",
    picks: [] as ReturnType<typeof hotView>[],
    picksLoading: false,
  },
  id: "",
  uploadId: "",
  entry: undefined as RemakeEntry | undefined,
  pickRevision: 0,
  revision: 0,
  visible: true,
  destroyed: false,
  onLoad(query: Record<string, string>) {
    this.entry = takeRemake(query.entry);
    this.id = query.id || "";
    if (this.entry?.link) this.setData({ link: this.entry.link });
    if (this.entry?.link || this.entry?.video) this.setData({ loading: true });
  },
  onShow() {
    this.visible = true;
    enterPage(this);
    if (this.entry?.video && this.data.loading && !this.revision) {
      const original = this.entry.video;
      const run = ++this.revision;
      void longestReference().catch(() => 0).then((limit) => {
        if (this.revision === run) useUpload(this, original, limit);
      });
    } else if (this.entry?.link && !this.revision) void this.load();
    else if (this.id && !this.data.video && !this.data.loading) void this.load();
    if (!this.data.loading && !this.data.video) void this.loadPicks();
  },
  onHide() {
    this.visible = false;
  },
  onUnload() {
    this.destroyed = true;
    this.revision++;
  },
  async load() {
    const version = ++this.revision;
    this.setData({ loading: true, loadError: "" });
    try {
      const video = this.id
        ? await request<HotVideo>("/hot/videos/" + this.id)
        : await request<HotVideo>("/hot/link", "POST", { text: this.data.link });
      if (version !== this.revision) return;
      this.id = video.id;
      if (video.imagePost) {
        this.setData({ video: hotView(video), seconds: 0, tooLong: false, imagePost: true });
        return;
      }
      const seconds = Math.round(video.duration) || 0;
      const limit = await longestReference().catch(() => 0);
      if (version !== this.revision) return;
      const tooLong = !!limit && seconds > limit;
      this.setData({ video: hotView(video), seconds, tooLong, imagePost: false, limit });
      if (!tooLong) void this.start(); // no confirmation step: straight to the breakdown
    } catch (e) {
      if (version === this.revision) this.setData({ loadError: (e as Error).message });
    } finally {
      if (version === this.revision) this.setData({ loading: false });
    }
  },
  input(e: WechatMiniprogram.Input) {
    this.setData({ link: e.detail.value });
  },
  paste() {
    wx.getClipboardData({ success: (r) => this.setData({ link: r.data.slice(0, 500) }) });
  },
  readLink() {
    if (this.data.loading || this.data.uploadingVideo || this.data.busy) return;
    if (!this.data.link.trim()) return error(new Error("请粘贴抖音视频的分享链接"));
    this.id = "";
    void this.load();
  },
  change() {
    this.id = "";
    this.uploadId = "";
    if (this.entry) this.entry = { ...this.entry, link: "", video: undefined };
    this.revision++;
    this.setData({ video: null, seconds: 0, tooLong: false, imagePost: false, link: "", loadError: "", loading: false });
  },
  async start() {
    const video = this.data.video;
    if (!video || this.data.busy || this.data.tooLong || this.data.imagePost) return;
    this.setData({ busy: true });
    try {
      const pictures: string[] = []; // chosen per subject on the task page (task-detail/swap.ts)
      const job = this.uploadId
        ? await startUploadRemake(this.uploadId, { title: video.title, duration: this.data.seconds }, pictures, this.entry)
        : await startRemake(video.id, { title: video.title, text: video.text, duration: video.duration }, pictures, this.entry);
      // The task page replaces this one, so Back does not return here.
      if (this.destroyed) return;
      if (this.entry) passRemake(this.entry, job.id);
      replacePage(this, "/pages/task-detail/index?id=" + job.id);
    } catch (e) {
      if (!this.destroyed) error(e);
    } finally {
      if (!this.destroyed) this.setData({ busy: false });
    }
  },
});
