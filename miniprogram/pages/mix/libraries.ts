import { enterPage, error, openPage } from "../../utils/api";
import { media } from "../../services/media";
import { listLibraries, makeLibrary } from "./library-data";

// 素材库: the user's libraries, and a new one.
Page({
  data: {
    rows: [] as { id: string; title: string; note: string; cover: string }[],
    title: "",
    loading: true,
    loadError: "",
    making: false,
  },
  revision: 0,
  onShow() {
    enterPage(this);
    void this.load();
  },
  onUnload() {
    this.revision++;
  },
  async load() {
    const run = ++this.revision;
    this.setData({ loadError: "" });
    try {
      const all = await listLibraries();
      if (run !== this.revision) return;
      this.setData({
        rows: all.map((l) => ({
          id: l.id, title: l.data.title, cover: l.cover && media(l.cover),
          note: l.data.files.length ? `${l.data.files.length} 个素材 · ${l.data.slices} 段碎片` : "还没有素材",
        })),
      });
    } catch (e) {
      if (run === this.revision) this.setData({ loadError: (e as Error).message || "读取失败" });
    } finally {
      if (run === this.revision) this.setData({ loading: false });
    }
  },
  input(e: WechatMiniprogram.Input) {
    this.setData({ title: e.detail.value });
  },
  async make() {
    const title = this.data.title.trim();
    if (this.data.making) return;
    if (!title) return error(new Error("先给素材库起个名字"));
    this.setData({ making: true });
    const run = this.revision;
    try {
      const { id } = await makeLibrary(title);
      if (run !== this.revision) return;
      this.setData({ title: "" });
      openPage(this, { url: "/pages/mix/library?id=" + id });
    } catch (e) {
      if (run === this.revision) error(e);
    } finally {
      this.setData({ making: false });
    }
  },
  open(e: WechatMiniprogram.TouchEvent) {
    openPage(this, { url: "/pages/mix/library?id=" + e.currentTarget.dataset.id });
  },
});
