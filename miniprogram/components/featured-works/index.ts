import { error } from "../../utils/api";
import { readView, writeView } from "../../utils/view-cache";
import { featuredPage, featuredDetail, FEATURED_BATCH } from "../../services/featured-works";
import type { FeaturedWork } from "../../services/featured-works";
import { resetNavigation } from "../../utils/navigation";
import { playVideo } from "../../utils/play-video";
import { watchEnd } from "../../utils/end-watch";

type Self = { revision: number; detailRevision: number; visible: boolean; prefetching?: boolean; loaded?: { key: string; at: number }; endWatch?: WechatMiniprogram.IntersectionObserver };
type Feed = { items: FeaturedWork[]; total: number };

// A list shown within this long is shown again as it was (covers are signed
// for 15 minutes): coming back from a picture preview hides and shows the
// page, which must not reload every cover.
const FRESH = 10 * 60 * 1000;

// 优秀作品 inside the 模板 tab page; `active` starts loads, and answers
// arriving after it turns off are dropped.
Component({
  options: { addGlobalClass: true },
  properties: { active: { type: Boolean, value: false } },
  data: {
    // page: the last batch shown; hasMore: scrolling near the end loads the next.
    works: [] as FeaturedWork[], total: 0, page: 1, hasMore: false, kind: "", loading: true, loadingMore: false, moreError: "", loadError: "",
    detail: null as FeaturedWork | null, opening: "",
    filters: [{ key: "", text: "全部" }, { key: "image", text: "图片" }, { key: "video", text: "视频" }],
  },
  observers: {
    active(on: boolean) {
      if (on) this.show();
      else this.hide();
    },
  },
  lifetimes: {
    // The end in view loads the next batch (utils/end-watch).
    ready() {
      this.watchEnd();
    },
    detached() {
      this.hide(); // and stops watching the end
    },
  },
  // Back from the player: a video opens again (playVideo holds this component
  // until its page shows).
  pageLifetimes: {
    show() {
      resetNavigation(this);
    },
  },
  methods: {
    self() {
      const s = this as unknown as Self;
      s.revision = s.revision || 0;
      s.detailRevision = s.detailRevision || 0;
      return s;
    },
    show() {
      const s = this.self();
      s.visible = true;
      // (A load cut short by the hide, e.g. a pull-down refresh, runs again.)
      // Shown as it was: the page watches the end once this view is back at
      // its own scroll (pages/templates applyTabView → fill).
      if (s.loaded?.key === this.viewKey() && Date.now() - s.loaded.at < FRESH && !this.data.loading && !this.data.loadError) return;
      void this.load(s.loaded?.key === this.viewKey());
    },
    // Late answers are dropped; a picture popup stays for the return, a video
    // does not.
    hide() {
      const s = this.self();
      s.visible = false;
      s.endWatch?.disconnect(); // shown again, it is watched at its own scroll
      s.endWatch = undefined;
      s.revision++;
      s.detailRevision++;
      this.setData({ opening: "", loadingMore: false }); // a batch on its way is dropped
    },
    viewKey() {
      return `featured:${this.data.kind || "video"}`; // 全部 = videos
    },
    refresh() {
      return this.load();
    },
    // The first batch; seen this session (covers are signed for 15 min), it
    // shows at once while a fresh one loads. `keep` refreshes as many as are
    // shown (signatures run out, a work was withdrawn), so the list does not
    // shrink under the reader; a pull-down or a new filter starts over.
    async load(keep = false) {
      const s = this.self(), version = ++s.revision;
      const key = this.viewKey();
      const seen = readView<Feed>(key, 10 * 60 * 1000);
      const batches = keep ? Math.min(10, Math.max(1, Math.ceil(this.data.works.length / FEATURED_BATCH))) : 1;
      this.setData({ loading: true, loadingMore: false, moreError: "", loadError: "", ...(seen && !this.data.works.length ? this.feed(seen, 1) : {}) });
      try {
        const result = await featuredPage(1, this.data.kind || "video", batches * FEATURED_BATCH);
        if (!s.visible || version !== s.revision) return;
        this.setData(this.feed(result, batches, result.items.length, batches * FEATURED_BATCH));
        s.loaded = { key, at: Date.now() };
        writeView(key, { items: result.items.slice(0, FEATURED_BATCH), total: result.total }, false); // the first batch
      } catch (e) {
        if (s.visible && version === s.revision) this.setData({ works: [], total: 0, hasMore: false, loadError: (e as Error).message });
      } finally {
        if (s.visible && version === s.revision) { this.setData({ loading: false }); wx.stopPullDownRefresh(); this.fill(); }
      }
    },
    // Ahead of time, while 模板 shows: the first batch waits where load()
    // reads a list seen this session, so 优秀 opens on it, not placeholders.
    async prefetch() {
      const s = this.self(), key = this.viewKey();
      if (s.visible || s.prefetching || this.data.works.length || readView<Feed>(key, FRESH)) return;
      s.prefetching = true;
      try {
        const result = await featuredPage(1, this.data.kind || "video");
        if (!s.visible) writeView(key, { items: result.items, total: result.total }, false);
      } catch {
        // 优秀 loads as before when opened
      } finally {
        s.prefetching = false;
      }
    },
    watchEnd() {
      const s = this.self();
      s.endWatch = watchEnd(this, ".more-sentinel", () => void this.more(), s.endWatch);
    },
    // A batch shown: the end still in view loads the next (a failed one waits for a tap).
    fill() {
      if (!this.data.moreError) this.watchEnd();
    },
    // The next batch, when the page scrolls near the end (pages/templates
    // onReachBottom). A reload or a hide drops an answer still on its way.
    async more() {
      const s = this.self(), version = s.revision, next = this.data.page + 1;
      if (!s.visible || this.data.loading || this.data.loadingMore || !this.data.hasMore) return;
      this.setData({ loadingMore: true, moreError: "" });
      try {
        const result = await featuredPage(next, this.data.kind || "video");
        if (!s.visible || version !== s.revision) return;
        // A work featured meanwhile shifts the pages: never show one twice.
        const seen = new Set(this.data.works.map((w: FeaturedWork) => w.id));
        this.setData(this.feed({ items: [...this.data.works, ...result.items.filter((w) => !seen.has(w.id))], total: result.total }, next, result.items.length));
      } catch (e) {
        if (s.visible && version === s.revision) this.setData({ moreError: (e as Error).message });
      } finally {
        if (version === s.revision) { this.setData({ loadingMore: false }); this.fill(); }
      }
    },
    // page: batches of ten now shown; more if the last answer was full.
    feed(f: Feed, page: number, fetched = f.items.length, asked = FEATURED_BATCH) {
      return { works: f.items, total: f.total, page, hasMore: fetched >= asked && f.items.length < f.total };
    },
    choose(e: WechatMiniprogram.TouchEvent) {
      this.close();
      this.setData({ kind: e.currentTarget.dataset.kind, page: 1, works: [], hasMore: false });
      void this.load();
    },
    async open(e: WechatMiniprogram.TouchEvent) {
      const s = this.self(), id = e.currentTarget.dataset.id, version = ++s.detailRevision;
      const video = this.data.works.find((item: FeaturedWork) => item.id === id);
      if (video?.kind === "video") {
        playVideo(this, video.result, video.title);
        return;
      }
      this.setData({ opening: id, detail: null });
      try {
        const detail = await featuredDetail(id);
        if (s.visible && version === s.detailRevision) this.setData({ detail });
      } catch (e) {
        if (s.visible && version === s.detailRevision) { error(e); void this.load(true); }
      } finally {
        if (s.visible && version === s.detailRevision) this.setData({ opening: "" });
      }
    },
    close() { this.self().detailRevision++; this.setData({ detail: null, opening: "" }); },
    popupChange(e: WechatMiniprogram.CustomEvent<{ visible: boolean }>) { if (!e.detail.visible) this.close(); },
    async preview(e: WechatMiniprogram.CustomEvent<{ index: number }>) {
      const s = this.self(), shown = this.data.detail;
      if (!shown || shown.kind !== "image") return;
      const version = ++s.detailRevision;
      try {
        const fresh = await featuredDetail(shown.id);
        if (!s.visible || version !== s.detailRevision) return;
        this.setData({ detail: fresh });
        const urls = fresh.results || [];
        if (urls[e.detail.index]) wx.previewImage({ urls, current: urls[e.detail.index] });
      } catch (e) {
        if (s.visible && version === s.detailRevision) { this.close(); error(e); void this.load(true); }
      }
    },
    hold() {},
  },
});
