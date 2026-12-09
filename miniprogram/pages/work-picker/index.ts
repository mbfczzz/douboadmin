import { request, error, enterPage } from "../../utils/api";
import { media } from "../../services/media";
import { playVideo } from "../../utils/play-video";
import { takeAdded } from "../../utils/work-picker";
import type { Row, Asset } from "../../services/types";

// 我的作品 as materials (GET /works/materials): the user's finished
// pictures and videos, picked in order and handed back to the page that
// opened this one (event "picked"; none when left without 添加).
type Kind = "image" | "video";
// n: its place in the order picked (0: not); off: why the model cannot take it (too large, too long).
type Tile = { id: string; kind: Kind; name: string; cover: string; length: string; n: number; off: string };
// What the model still takes of a kind: count (of limit), sizeMB / seconds
// (0: any), left of a videos' total (0: none). Each read on its own.
type Room = { count: number; limit: number; sizeMB: number; seconds: number; total: number; left: number };
const LABEL: Record<Kind, string> = { image: "图片", video: "视频" };
const UNIT: Record<Kind, string> = { image: "张", video: "个" };
// Works a page (a work can hold several pictures): a screen or so at a time,
// the covers loaded as they scroll in (lazy-load).
const SIZE = 12;
const TABS = [
  { key: "all", text: "全部" },
  { key: "image", text: "图片" },
  { key: "video", text: "视频" },
];
const clock = (s?: number) => {
  const t = Math.round(s || 0); // 59.6 s is 1:00, not 0:60
  return s ? `${Math.floor(t / 60)}:${String(t % 60).padStart(2, "0")}` : "";
};
const tenth = (s: number) => Math.round(s * 10) / 10;

Page({
  data: {
    tabs: [] as typeof TABS,
    tab: "all",
    items: [] as Tile[],
    count: 0,
    max: 9,
    loading: true,
    loadingMore: false,
    hasMore: false,
    fullImage: false, // the model takes no more pictures: the rest grey
    fullVideo: false,
    loadError: "",
  },
  kinds: [] as Kind[],
  rooms: {} as Partial<Record<Kind, Room>>,
  added: new Set<string>(), // works the page has already
  page: 0,
  more: false,
  revision: 0,
  rows: {} as Record<string, Row<Asset>>,
  order: [] as string[],
  sent: false,
  again: false,
  lists: {} as Record<string, { tiles: Tile[]; page: number; more: boolean }>,
  destroyed: false,
  onLoad(q: Record<string, string | undefined>) {
    this.kinds = (q.kinds || "image,video").split(",").filter((k): k is Kind => k === "image" || k === "video");
    if (!this.kinds.length) this.kinds = ["image", "video"];
    for (const k of this.kinds) {
      if (!q[k]) continue;
      const [count, sizeMB, seconds, limit, total, left] = String(q[k]).split(",").map(Number);
      const n = count >= 0 ? count : Infinity, all = total > 0 ? total : 0;
      this.rooms[k] = { count: n, limit: limit >= n ? limit : n, sizeMB: sizeMB > 0 ? sizeMB : 0, seconds: seconds > 0 ? seconds : 0, total: all, left: all ? Math.max(0, left || 0) : 0 };
    }
    this.added = new Set(takeAdded());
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
  // One list per tab, kept: switching back shows it at once. A page more
  // is appended by its new rows only (not the whole list again).
  async load(reset: boolean, follow = 0) {
    const tab = this.data.tab, version = ++this.revision;
    const list = reset || !this.lists[tab] ? { tiles: [] as Tile[], page: 0, more: false } : this.lists[tab];
    const page = list.page + 1, kind = tab === "all" ? "" : tab;
    this.setData(reset ? { loading: true, loadError: "", items: [] } : { loadingMore: true });
    try {
      const out = await request<{ items: Row<Asset>[]; more: boolean }>(`/works/materials?page=${page}&size=${SIZE}${kind ? "&kind=" + kind : ""}`);
      if (version !== this.revision || this.destroyed) return;
      const shown = new Set(list.tiles.map((t: Tile) => t.id));
      const fresh: Tile[] = [];
      for (const row of out.items) {
        this.rows[row.id] = row;
        if (shown.has(row.id)) continue; // a work on two pages as the list moved
        shown.add(row.id);
        const video = row.data.type.startsWith("video/"), kind: Kind = video ? "video" : "image";
        fresh.push({ id: row.id, kind, name: row.data.name, cover: media((video ? row.data.thumbnailUrl : row.data.thumbnailUrl || row.data.url) || ""), length: video ? clock(row.data.duration) : "", n: this.order.indexOf(row.id) + 1, off: this.refused(row, kind)?.[0] || "" });
      }
      const at = list.tiles.length;
      this.lists[tab] = { tiles: [...list.tiles, ...fresh], page, more: out.more };
      this.page = page;
      this.more = out.more;
      const update: Record<string, unknown> = { loadError: "", hasMore: out.more };
      if (at === 0) update.items = fresh;
      else fresh.forEach((t, k) => (update[`items[${at + k}]`] = t));
      this.setData(update);
      // Works taken down are left out after the server pages: a page can
      // show few or none; the next follows (up to 3) until the screen has some.
      if (this.more && fresh.length < 9 && follow < 3) this.again = true;
    } catch (e) {
      if (version === this.revision && !this.destroyed) this.setData({ loadError: (e as Error).message || "加载失败" });
    } finally {
      if (version === this.revision && !this.destroyed) this.setData({ loading: false, loadingMore: false });
    }
    if (this.again && version === this.revision && !this.destroyed) {
      this.again = false;
      void this.load(false, follow + 1);
    }
  },
  // The note under the list: a tap loads the next page (a list too short to
  // scroll never reaches the bottom), or again after a failure.
  retryMore() {
    if (!this.data.loading && !this.data.loadingMore && (this.more || this.data.loadError)) void this.load(false);
  },
  retry() {
    delete this.lists[this.data.tab];
    void this.load(true);
  },
  onReachBottom() {
    if (this.more && !this.data.loading && !this.data.loadingMore) void this.load(false);
  },
  // A tab only changes what is shown: the picks stay.
  choose(e: WechatMiniprogram.TouchEvent) {
    const tab = String(e.currentTarget.dataset.value);
    if (tab === this.data.tab) return;
    const kept = this.lists[tab];
    ++this.revision; // a page still loading for the tab left is dropped
    this.setData({ tab, loading: false, loadingMore: false, loadError: "" });
    if (!kept) return void this.load(true);
    this.page = kept.page;
    this.more = kept.more;
    this.setData({ hasMore: kept.more, items: kept.tiles.map((t: Tile) => ({ ...t, n: this.order.indexOf(t.id) + 1 })) });
    if (kept.more && kept.tiles.length < 9) void this.load(false); // left while it was filling: go on
  },
  // Why the model cannot take a work: short (on it) and whole (on a tap); none when it can.
  refused(row: Row<Asset>, kind: Kind): [string, string] | null {
    const room = this.rooms[kind];
    if (this.added.has(row.id)) return ["已添加", "这个作品已经添加过了"];
    if (room?.sizeMB && row.data.size > room.sizeMB * 1024 * 1024) return [`超过 ${room.sizeMB}MB`, `当前模型的参考${LABEL[kind]}不能超过 ${room.sizeMB} MB`];
    if (room?.seconds && (row.data.duration || 0) > room.seconds) return [`超过 ${room.seconds} 秒`, `当前模型最长只能参考 ${room.seconds} 秒的视频`];
    if (room?.total && (row.data.duration || 0) > room.left + 0.1) return ["超出总时长", this.overTotal(room, room.left)];
    return null;
  },
  // Past the videos' total: the total, the seconds still free.
  overTotal(room: Room, free: number) {
    return `超过上限：视频合计最多 ${room.total} 秒` + (free > 0 ? `，还能加 ${tenth(free)} 秒` : "");
  },
  picked(kind: Kind) {
    return this.order.filter((x: string) => this.rows[x]?.data.type.startsWith(kind + "/"));
  },
  // Past the model's count: its limit, how many are in already, how many this adds.
  over(kind: Kind, room: Room) {
    const u = UNIT[kind], had = room.limit - room.count;
    return `超过上限：${LABEL[kind]}最多 ${room.limit} ${u}` + (had ? `，已有 ${had} ${u}` : "");
  },
  picks(kind: Kind) {
    return this.picked(kind).length;
  },
  used(kind: Kind) {
    return this.picked(kind).reduce((n: number, x: string) => n + (this.rows[x]?.data.duration || 0), 0);
  },
  // Only the tiles whose number changes are sent (not the whole grid).
  toggle(e: WechatMiniprogram.TouchEvent) {
    const id = String(e.currentTarget.dataset.id), before = this.order;
    const row = this.rows[id], kind: Kind = row?.data.type.startsWith("video/") ? "video" : "image", room = this.rooms[kind];
    const off = row && !before.includes(id) ? this.refused(row, kind) : null;
    if (before.includes(id)) this.order = before.filter((x: string) => x !== id);
    else if (off) return void wx.showToast({ title: off[1], icon: "none" });
    else if (room && this.picks(kind) >= room.count) return void wx.showToast({ title: this.over(kind, room), icon: "none" });
    else if (room?.total && this.used(kind) + (row?.data.duration || 0) > room.left + 0.1) return void wx.showToast({ title: this.overTotal(room, room.left - this.used(kind)), icon: "none" });
    else if (before.length >= this.data.max) return void wx.showToast({ title: `最多选择 ${this.data.max} 个`, icon: "none" });
    else {
      this.order = [...before, id];
      wx.vibrateShort?.({ type: "light" });
    }
    const full = (k: Kind) => !!this.rooms[k] && this.picks(k) >= this.rooms[k]!.count;
    const update: Record<string, unknown> = { count: this.order.length, fullImage: full("image"), fullVideo: full("video") };
    this.data.items.forEach((t: Tile, i: number) => {
      const n = this.order.indexOf(t.id) + 1;
      if (n !== t.n) update[`items[${i}].n`] = n;
    });
    this.setData(update);
  },
  // Long press: the work whole (a picture large, a video played) before picking.
  preview(e: WechatMiniprogram.TouchEvent) {
    const row = this.rows[String(e.currentTarget.dataset.id)];
    const url = row ? media(row.data.url || "") : "";
    if (!url) return;
    if (row.data.type.startsWith("video/")) playVideo(this, url, row.data.name);
    else wx.previewImage({ current: url, urls: [url] });
  },
  confirm() {
    if (!this.order.length || this.sent) return; // a second tap: already going back
    this.send(this.order.map((id: string) => this.rows[id]).filter(Boolean));
    wx.navigateBack({ fail: () => error(new Error("返回失败，请重试")) });
  },
});
