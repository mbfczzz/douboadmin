import { enterPage, error, openPage } from "../../utils/api";
import { ask } from "../../services/dialog";
import { media } from "../../services/media";
import { playVideo } from "../../utils/play-video";
import { mixConfig } from "./source";
import { addFiles, addLinks } from "./library-add";
import { LIBRARY_KEY, isConflict, markOf, marked, openLibrary, saveLibrary } from "./library-data";
import type { Library, LibraryFile, Mark } from "./library-data";

type Cell = { src: string; mark: Mark };
type Row = { id: string; name: string; url: string; video: boolean; cells: Cell[] };
const state = {
  title: "",
  piece: 2,
  pieces: [] as number[],
  limits: { files: 30, slices: 300, links: false },
  rows: [] as Row[],
  usable: 0, // slices not thrown out
  total: 0,
  marks: [
    { value: "off", label: "不要" },
    { value: "open", label: "放开头" },
    { value: "end", label: "放结尾" },
  ],
  mark: "off" as Mark,
  adding: "", // what is being added, as shown
  linking: false,
  linkText: "",
  agreed: false,
  loading: true,
  loadError: "",
};
const SAVE_AFTER_MS = 700;
// The slices' pictures are signed for 15 minutes: the ones shown stay (nothing
// loads again as a file joins) until they are this old.
const PICTURES_MS = 10 * 60 * 1000;

// 素材库 opened: its materials, each cut into slices of equal length; a tap
// throws one out or keeps it for the opening or the ending. Changes save
// themselves, one at a time.
const handlers = {
  data: state,
  id: "",
  version: 0,
  files: [] as LibraryFile[],
  destroyed: false,
  dirty: false,
  picturesAt: 0,
  renew: false,
  timer: 0 as unknown as ReturnType<typeof setTimeout>,
  turn: Promise.resolve() as Promise<unknown>,
};
export type LibraryPage = typeof handlers & {
  setData(patch: Record<string, unknown>): void;
  load(): Promise<void>;
  show(library: Library): void;
  flush(): Promise<boolean>;
  inTurn<T>(work: () => Promise<T>): Promise<T>;
  change(change: { title?: string; piece?: number; files?: LibraryFile[] }): Promise<boolean>;
};

Page({
  ...handlers,
  onLoad(query: { id?: string }) {
    this.id = query.id || "";
    this.turn = Promise.resolve();
    void this.load();
  },
  onShow() {
    enterPage(this);
  },
  onHide() {
    void this.flush();
  },
  onUnload() {
    void this.flush();
    this.destroyed = true;
  },
  async load() {
    this.setData({ loading: true, loadError: "" });
    try {
      const [config, library] = await Promise.all([mixConfig(), openLibrary(this.id)]);
      if (this.destroyed) return;
      const limits = config.libraries;
      if (!limits) throw new Error("素材库暂未开放");
      this.setData({ pieces: limits.pieces, limits });
      this.show(library);
    } catch (e) {
      if (!this.destroyed) this.setData({ loadError: (e as Error).message || "读取失败" });
    } finally {
      if (!this.destroyed) this.setData({ loading: false });
    }
  },
  show(library: Library) {
    const { data, files = [] } = library;
    // Tapped on while this came: those marks stay, and are saved next.
    const mine = this.dirty && data.piece === this.data.piece ? this.files : [];
    this.dirty = mine.length > 0;
    this.version = library.version;
    this.files = data.files.map((f) => mine.find((m: LibraryFile) => m.asset === f.asset) || f);
    const old = this.renew || Date.now() - this.picturesAt > PICTURES_MS || data.piece !== this.data.piece;
    if (old) this.picturesAt = Date.now();
    this.renew = false;
    const shown: Row[] = old ? [] : this.data.rows;
    const rows = files.map(({ asset, frames }, i): Row => {
      const had = shown.find((r) => r.id === asset.id)?.cells;
      const video = asset.data.type.startsWith("video/");
      const own = asset.data.thumbnailUrl || (video ? "" : asset.data.url);
      return {
        id: asset.id, name: asset.data.name || (video ? "视频" : "图片"), url: media(asset.data.url), video,
        cells: frames.map((src, k) => ({ src: had?.[k]?.src || (src || own ? media(src || own) : ""), mark: markOf(this.files[i], k) })),
      };
    });
    if (this.destroyed) return;
    const total = rows.reduce((n, r) => n + r.cells.length, 0);
    const usable = total - this.files.reduce((n: number, f: LibraryFile) => n + (f.off?.length || 0), 0);
    this.setData({ title: data.title, piece: data.piece, rows, total, usable });
  },
  // One change of the library after another: each needs the version before it.
  inTurn<T>(work: () => Promise<T>): Promise<T> {
    const done = this.turn.then(work, work);
    this.turn = done.catch(() => {});
    return done;
  },
  // The marks are saved, those on their way too; false: they could not be.
  async flush(): Promise<boolean> {
    clearTimeout(this.timer);
    return this.inTurn(async () => {
      for (let again = false; this.dirty; again = true) {
        this.dirty = false;
        try {
          this.version = (await saveLibrary(this.id, this.version, { files: this.files })).version;
        } catch (e) {
          if (again || !isConflict(e)) return this.failed(e);
          try { // a material joined meanwhile: the marks go onto what is there now
            const now = await openLibrary(this.id);
            this.dirty = true;
            this.show(now);
          } catch (e2) {
            return this.failed(e2);
          }
        }
      }
      return true;
    });
  },
  async change(change: { title?: string; piece?: number; files?: LibraryFile[] }) {
    await this.flush();
    return this.inTurn(async () => {
      try {
        const library = await saveLibrary(this.id, this.version, change);
        if (!this.destroyed) this.show(library);
        return true;
      } catch (e) {
        return this.failed(e);
      }
    });
  },
  // Not saved: what is shown is what the server has.
  async failed(e: unknown): Promise<boolean> {
    if (this.destroyed) return false;
    error(isConflict(e) ? new Error("素材库刚刚有变动，已更新，请再试一次") : e);
    this.dirty = false;
    clearTimeout(this.timer);
    try {
      const library = await openLibrary(this.id);
      if (!this.destroyed) this.show(library);
    } catch { /* said above */ }
    return false;
  },
  tap(e: WechatMiniprogram.TouchEvent) {
    const { i, k } = e.currentTarget.dataset as { i: number; k: number };
    const file = this.files[i];
    if (!file || !this.data.rows[i]?.cells[k]) return;
    const next = marked(file, k, this.data.mark);
    this.files = this.files.map((f: LibraryFile, n: number) => (n === i ? next : f));
    const usable = this.data.usable + (file.off?.length || 0) - (next.off?.length || 0);
    this.setData({ [`rows[${i}].cells[${k}].mark`]: markOf(next, k), usable });
    this.dirty = true;
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.flush(), SAVE_AFTER_MS);
  },
  // One could not be loaded, most likely signed too long ago: all anew, once a
  // minute at most.
  async lost() {
    if (Date.now() - this.picturesAt < 60 * 1000) return;
    this.picturesAt = Date.now(); // (many fail at once: asked for once)
    this.renew = true;
    try {
      await this.inTurn(async () => this.show(await openLibrary(this.id)));
    } catch { /* the pictures stay as they are */ }
  },
  choose(e: WechatMiniprogram.TouchEvent) {
    this.setData({ mark: e.currentTarget.dataset.value });
  },
  async cut(e: WechatMiniprogram.TouchEvent) {
    const piece = Number(e.currentTarget.dataset.value);
    if (piece === this.data.piece || this.data.adding) return;
    const tidied = this.files.some((f: LibraryFile) => f.off?.length || f.open?.length || f.end?.length);
    if (tidied && !(await ask({ title: "重新切片", content: "换了每段时长，碎片会重新切，之前标的「不要、开头、结尾」会清掉。", confirmText: "重新切" }))) return;
    await this.change({ piece });
  },
  async rename(e: WechatMiniprogram.CustomEvent<{ value: string }>) {
    const title = e.detail.value.trim();
    const was = this.data.title;
    if (title === was) return;
    this.setData({ title: e.detail.value }); // what the box shows, so that setting it back shows
    if (!title || !(await this.change({ title }))) this.setData({ title: was });
  },
  play(e: WechatMiniprogram.TouchEvent) {
    const row = this.data.rows[e.currentTarget.dataset.i];
    if (row?.video) playVideo(this, row.url, row.name);
    else if (row) wx.previewImage({ urls: [row.url] });
  },
  async remove(e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id as string;
    if (this.data.adding || !(await ask({ title: "移出素材库", content: "这个素材的碎片会一起移出，原文件不会删除。", confirmText: "移出", tone: "danger" }))) return;
    await this.flush();
    await this.change({ files: this.files.filter((f: LibraryFile) => f.asset !== id) });
  },
  add() {
    return addFiles(this as unknown as LibraryPage);
  },
  link(e: WechatMiniprogram.Input) {
    this.setData({ linkText: e.detail.value });
  },
  agree() {
    this.setData({ agreed: !this.data.agreed });
  },
  closeLinks() {
    this.setData({ linking: false, agreed: false });
  },
  importLinks() {
    return addLinks(this as unknown as LibraryPage);
  },
  async drop() {
    if (this.data.adding || !(await ask({ title: "删除素材库", content: "碎片和整理结果会删除，原素材和已合成的视频不受影响。", confirmText: "删除", tone: "danger" }))) return;
    await this.flush();
    try {
      await this.inTurn(() => saveLibrary(this.id, this.version, { deleted: true }));
      wx.navigateBack();
    } catch (e) {
      await this.failed(e);
    }
  },
  // 去合成: back on the mix page this was opened from, or a new one.
  async compose() {
    if (this.data.adding) return;
    if (!this.data.usable) return error(new Error(this.data.total ? "碎片都标成不要了，请留几段" : "先添加素材"));
    if (!(await this.flush()) || this.destroyed) return;
    wx.setStorageSync(LIBRARY_KEY, this.id);
    const pages = getCurrentPages(), back = pages.map((p) => p.route).lastIndexOf("pages/mix/index");
    if (back >= 0) wx.navigateBack({ delta: pages.length - 1 - back });
    else openPage(this, { url: "/pages/mix/index" });
  },
});
