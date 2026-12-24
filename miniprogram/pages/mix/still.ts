import { cancelled, enterPage, error, openPage, request, saveFailed } from "../../utils/api";
import type { Asset, Row } from "../../services/types";
import { playVideo } from "../../utils/play-video";
import { editorAsset } from "../../utils/editor-assets";
import { saveToAlbum } from "../../utils/save-video";
import { goOn, lastMoment } from "./still-data";
import { mixConfig, sourceFile } from "./source";

// 截帧: a picture out of a finished video, kept as a material (server
// api/video_frame.go), to start the next video from, for the Agent's
// message (pick), or for the album. Opens at the end: where the next begins.
Page({
  data: {
    source: null as Row<Asset> | null,
    at: 0, last: 0,
    pick: false, // opened by the Agent: the picture goes back to its message
    loading: true, loadError: "",
    busy: "", // "use" or "save"
  },
  id: "",
  sent: false,
  destroyed: false,
  visible: true,
  kept: undefined as { at: number; row: Row<Asset> } | undefined, // the picture taken last
  onLoad(q: Record<string, string>) {
    this.id = q.asset || "";
    this.setData({ pick: !!q.pick });
    void this.load();
  },
  onShow() {
    this.visible = true;
    enterPage(this);
  },
  onHide() {
    this.visible = false;
  },
  onUnload() {
    this.destroyed = true;
    if (!this.sent) this.send([]);
  },
  send(rows: Row<Asset>[]) {
    this.sent = true;
    if (this.data.pick) this.getOpenerEventChannel?.()?.emit?.("picked", rows);
  },
  async load() {
    this.setData({ loading: true, loadError: "" });
    try {
      const [file, config] = await Promise.all([sourceFile(this.id), mixConfig()]);
      if (this.destroyed) return;
      if (!config.stills) throw new Error("截帧暂未开放，请稍后再试"); // a server from before it
      if (!file.data.duration) throw new Error("读不到这个视频的时长，暂时不能截帧");
      const last = lastMoment(file.data.duration);
      this.setData({ source: editorAsset(file), last, at: last });
    } catch (e) {
      if (!this.destroyed) this.setData({ loadError: (e as Error).message || "视频读取失败" });
    } finally {
      if (!this.destroyed) this.setData({ loading: false });
    }
  },
  scrub(e: WechatMiniprogram.CustomEvent<{ at: number }>) {
    if (!this.data.busy) this.setData({ at: e.detail.at });
  },
  step(e: WechatMiniprogram.TouchEvent) {
    if (this.data.busy) return;
    const { to, by } = e.currentTarget.dataset;
    const at = to === "start" ? 0 : to === "end" ? this.data.last : this.data.at + Number(by);
    this.setData({ at: Math.round(Math.max(0, Math.min(this.data.last, at)) * 10) / 10 });
  },
  play() {
    if (this.data.source) playVideo(this, this.data.source.data.url, "原视频");
  },
  // The picture at full size; the same moment is taken once.
  async take() {
    const { at } = this.data;
    if (this.kept?.at !== at) {
      const row = await request<Row<Asset>>("/assets/" + encodeURIComponent(this.id) + "/frame", "POST", { at, save: true });
      this.kept = { at, row };
    }
    return this.kept!.row;
  },
  async use() {
    if (this.data.busy) return;
    this.setData({ busy: "use" });
    try {
      const row = await this.take();
      if (this.destroyed || !this.visible) return;
      if (this.data.pick) {
        this.send([row]);
        return void wx.navigateBack();
      }
      const { width, height } = row.data;
      wx.setStorageSync("edit-draft", { kind: "video", prompt: goOn, ratio: width && height ? width + ":" + height : "9:16", resolution: "", duration: 0, assets: [row.id] });
      openPage(this, { url: "/pages/create/index?kind=video" });
    } catch (e) {
      if (!this.destroyed) error(e);
    } finally {
      if (!this.destroyed) this.setData({ busy: "" });
    }
  },
  async save() {
    if (this.data.busy) return;
    this.setData({ busy: "save" });
    try {
      const url = editorAsset(await this.take()).data.url;
      if (await saveToAlbum(url, true, () => !this.destroyed && this.visible)) wx.showToast({ title: "已保存到相册", icon: "success" });
    } catch (e) {
      if (!this.destroyed && !cancelled(e)) saveFailed(e);
    } finally {
      if (!this.destroyed) this.setData({ busy: "" });
    }
  },
});
