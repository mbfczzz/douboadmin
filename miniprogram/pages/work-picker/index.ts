import { request, error, enterPage } from "../../utils/api";
import { media } from "../../services/media";
import type { Row, Asset } from "../../services/types";

// 我的作品 as materials (GET /works/materials): the user's finished
// pictures and videos, picked in order and handed back to the page that
// opened this one (event "picked"; none when left without 添加).
type Kind = "image" | "video";
type Tile = { id: string; name: string; cover: string; length: string };
const SIZE = 24;
const TABS = [
  { key: "all", text: "全部" },
  { key: "image", text: "图片" },
  { key: "video", text: "视频" },
];
const clock = (s?: number) => (s ? `${Math.floor(s / 60)}:${String(Math.round(s % 60)).padStart(2, "0")}` : "");

Page({
  data: {
    tabs: [] as typeof TABS,
    tab: "all",
    items: [] as Tile[],
    picked: {} as Record<string, number>, // id -> its place in the order picked
    count: 0,
    max: 9,
    loading: true,
    loadingMore: false,
    loadError: "",
  },
  kinds: [] as Kind[],
  page: 0,
  more: false,
  revision: 0,
  rows: {} as Record<string, Row<Asset>>,
  order: [] as string[],
  sent: false,
  again: false,
  destroyed: false,
  onLoad(q: Record<string, string | undefined>) {
    this.kinds = (q.kinds || "image,video").split(",").filter((k): k is Kind => k === "image" || k === "video");
    if (!this.kinds.length) this.kinds = ["image", "video"];
    const max = Math.max(1, Math.min(20, Number(q.max) || 9));
    this.setData({ max, tabs: this.kinds.length > 1 ? TABS : [], tab: this.kinds.length > 1 ? "all" : this.kinds[0] });
    void this.load(true);
  },
  onShow() {
    enterPage(this);
  },
  onUnload() {
    this.destroyed = true;
    if (!this.sent) this.send([]);
  },
  send(rows: Row<Asset>[]) {
    this.sent = true;
    this.getOpenerEventChannel?.()?.emit?.("picked", rows);
  },
  async load(reset: boolean) {
    const version = ++this.revision, page = reset ? 1 : this.page + 1;
    const kind = this.data.tab === "all" ? "" : this.data.tab;
    this.setData(reset ? { loading: true, loadError: "", items: [] } : { loadingMore: true });
    try {
      const out = await request<{ items: Row<Asset>[]; more: boolean }>(`/works/materials?page=${page}&size=${SIZE}${kind ? "&kind=" + kind : ""}`);
      if (version !== this.revision || this.destroyed) return;
      const shown = new Set(reset ? [] : this.data.items.map((t: Tile) => t.id));
      const tiles: Tile[] = [];
      for (const row of out.items) {
        this.rows[row.id] = row;
        if (shown.has(row.id)) continue; // a work on two pages as the list moved
        shown.add(row.id);
        const video = row.data.type.startsWith("video/");
        tiles.push({ id: row.id, name: row.data.name, cover: media((video ? row.data.thumbnailUrl : row.data.thumbnailUrl || row.data.url) || ""), length: video ? clock(row.data.duration) : "" });
      }
      this.page = page;
      this.more = out.more;
      this.setData({ items: reset ? tiles : [...this.data.items, ...tiles], loadError: "" });
      // Works taken down are left out after the server pages: a page can
      // show few or none; the next follows until the screen has some.
      if (this.more && tiles.length < 12) this.again = true;
    } catch (e) {
      if (version === this.revision && !this.destroyed) this.setData({ loadError: (e as Error).message || "加载失败" });
    } finally {
      if (version === this.revision && !this.destroyed) this.setData({ loading: false, loadingMore: false });
    }
    if (this.again && version === this.revision && !this.destroyed) {
      this.again = false;
      void this.load(false);
    }
  },
  retryMore() {
    if (!this.data.loadingMore) void this.load(false);
  },
  retry() {
    void this.load(true);
  },
  onReachBottom() {
    if (this.more && !this.data.loading && !this.data.loadingMore) void this.load(false);
  },
  // A tab only changes what is shown: the picks stay.
  choose(e: WechatMiniprogram.TouchEvent) {
    const tab = String(e.currentTarget.dataset.value);
    if (tab === this.data.tab) return;
    this.setData({ tab });
    void this.load(true);
  },
  toggle(e: WechatMiniprogram.TouchEvent) {
    const id = String(e.currentTarget.dataset.id);
    if (this.order.includes(id)) this.order = this.order.filter((x: string) => x !== id);
    else if (this.order.length >= this.data.max) return void wx.showToast({ title: `最多选择 ${this.data.max} 个`, icon: "none" });
    else this.order = [...this.order, id];
    const picked: Record<string, number> = {};
    this.order.forEach((x: string, i: number) => (picked[x] = i + 1));
    this.setData({ picked, count: this.order.length });
  },
  confirm() {
    if (!this.order.length || this.sent) return; // a second tap: already going back
    this.send(this.order.map((id: string) => this.rows[id]).filter(Boolean));
    wx.navigateBack({ fail: () => error(new Error("返回失败，请重试")) });
  },
});
