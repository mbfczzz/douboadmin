import type { DialogMedia, DialogOptions } from "../../services/dialog";
import { playVideo } from "../../utils/play-video";

// The app's own confirm dialog: dark card, optional tone icon and amount,
// pill actions. Pages mount one <ui-dialog id="ui-dialog" />; utils/dialog
// opens it and resolves true only on the confirm action.
// Header icons drawn from the generated glyph set; unknown names fall back
// to TDesign. Red for the destructive ones, cyan otherwise.
const GLYPHS: Record<string, string> = {
  heart: "/assets/glyphs/dialog-heart.png",
  delete: "/assets/glyphs/dialog-delete.png",
  "error-circle": "/assets/glyphs/dialog-alert.png",
  star: "/assets/glyphs/dialog-star.png",
  time: "/assets/glyphs/dialog-clock.png",
  image: "/assets/glyphs/dialog-image.png",
  "info-circle": "/assets/glyphs/dialog-info.png",
};
Component({
  data: {
    glyph: "",
    visible: false,
    title: "",
    content: "",
    confirmText: "确定",
    cancelText: "取消",
    showCancel: true,
    tone: "primary",
    icon: "",
    caption: "",
    amount: "",
    unit: "",
    rows: [] as { label: string; value: string }[],
    groups: [] as { title: string; rows: { label: string; value: string; media?: DialogMedia[] }[] }[],
    notes: [] as string[],
    footer: "",
    more: false, // the middle scrolls on: a fade at its lower edge says so
    wide: false,
  },
  methods: {
    open(options: DialogOptions): Promise<boolean> {
      this.settle(false);
      (this as unknown as { opened?: number }).opened = Date.now();
      this.setData({
        visible: true,
        title: options.title || "",
        content: options.content || "",
        confirmText: options.confirmText || "确定",
        cancelText: options.cancelText || "取消",
        showCancel: options.showCancel !== false,
        tone: options.tone || "primary",
        icon: options.icon || (options.tone === "danger" ? "error-circle" : ""),
        glyph: GLYPHS[options.icon || (options.tone === "danger" ? "error-circle" : "")] || "",
        caption: options.caption || "",
        amount: options.amount || "",
        unit: options.unit || "",
        rows: options.rows || [],
        groups: options.groups || [],
        notes: options.notes || [],
        footer: options.footer || "",
        // Long text reads better left-aligned than as a centred block.
        wide: (options.content || "").length > 24,
        more: false,
      }, () => this.measure());
      return new Promise((resolve) => {
        (this as unknown as { resolver?: (v: boolean) => void }).resolver = resolve;
      });
    },
    settle(value: boolean) {
      const self = this as unknown as { resolver?: (v: boolean) => void };
      const resolve = self.resolver;
      self.resolver = undefined;
      if (this.data.visible) this.setData({ visible: false });
      resolve?.(value);
    },
    // Whether the middle runs on below what shows (only then the fade):
    // measured as it opens and again once it has popped to full size (a
    // height read mid-animation is scaled down).
    measure() {
      const query = (this as unknown as { createSelectorQuery?(): WechatMiniprogram.SelectorQuery }).createSelectorQuery?.();
      query?.select(".dialog-body").fields({ size: true, scrollOffset: true }, (r) => {
        const box = r as { height?: number; scrollHeight?: number } | null;
        if (!box?.height) return;
        (this as unknown as { shown: number }).shown = box.height;
        this.setData({ more: (box.scrollHeight || 0) - box.height > 4 });
      }).exec();
    },
    scrolled(e: WechatMiniprogram.ScrollViewScroll) {
      const shown = (this as unknown as { shown?: number }).shown || 0;
      const more = !!shown && e.detail.scrollHeight - e.detail.scrollTop - shown > 4;
      if (more !== this.data.more) this.setData({ more });
    },
    // A reference tapped: a picture whole (with the row's others to swipe
    // to), a video in the approved player; back, the dialog is as it was.
    preview(e: WechatMiniprogram.TouchEvent) {
      const { group, row, index } = e.currentTarget.dataset as { group: number; row: number; index: number };
      const media: DialogMedia[] = this.data.groups[group]?.rows[row]?.media || [];
      const shown = media[index];
      if (!shown) return;
      if (shown.video) {
        const pages = getCurrentPages();
        playVideo(pages[pages.length - 1] || this, shown.url, shown.name);
        return;
      }
      const urls = media.filter((m) => !m.video).map((m) => m.url);
      wx.previewImage({ urls, current: shown.url });
    },
    // It may come up under the finger that asked for it: a second tap of that
    // finger neither confirms nor dismisses it.
    resting() {
      const since = Date.now() - ((this as unknown as { opened?: number }).opened || 0);
      return since >= 0 && since < 400; // a clock put back meanwhile does not hold it shut
    },
    confirm() {
      if (!this.resting()) this.settle(true);
    },
    cancel() {
      if (!this.resting()) this.settle(false);
    },
    mask() {
      if (this.data.showCancel && !this.resting()) this.settle(false);
    },
    hold() {},
  },
  lifetimes: {
    detached() {
      this.settle(false);
    },
  },
});
