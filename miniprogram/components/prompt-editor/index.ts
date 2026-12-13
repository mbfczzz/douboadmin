import { toDelta, fromDelta, caretAfter } from "../../utils/prompt-delta";

type Ctx = { setContents(o: object): void; blur(o?: object): void };
type Self = { ctx?: Ctx; shown: string; refs: unknown; closed?: string; keyboard?: (r: { height: number }) => void };
const LINE = 22; // px, as index.wxss

// The create prompt box: @图片N / @视频N show as inline thumbnails, while
// `value` (and every "input" event) stays the plain prompt text. Emits
// input {value, cursor}, focus, blur and keyboard {height}, like a textarea.
Component({
  properties: {
    value: { type: String, value: "" },
    assets: { type: Array, value: [] },
    placeholder: { type: String, value: "" },
    hint: { type: String, value: "" },
    max: { type: Number, value: 2000 },
    grow: { type: Number, value: 0 }, // lines it grows to with its text, then scrolls (0: the page sizes it)
  },
  data: { height: LINE, parts: [] as { text?: string; image?: boolean }[] },
  observers: {
    grow() {
      if (this.self().ctx) this.fit();
    },
    // Outside changes (a pick, a draft, a removed reference) are redrawn;
    // the text the user just typed is not.
    "value, assets"(value: string, assets: unknown) {
      const s = this.self();
      if (value !== s.shown || assets !== s.refs) this.render();
    },
  },
  lifetimes: {
    detached() {
      this.listen(false);
    },
  },
  methods: {
    self() {
      return this as unknown as Self;
    },
    ready() {
      this.createSelectorQuery().select("#editor").context((res: { context: unknown }) => {
        this.self().ctx = (res as { context: Ctx }).context;
        this.render();
      }).exec();
    },
    render() {
      const s = this.self();
      s.shown = this.data.value;
      s.refs = this.data.assets;
      s.ctx?.setContents({ delta: { ops: toDelta(this.data.value, this.data.assets as never[]) } });
      this.fit();
    },
    // The <editor> cannot grow with its text by itself: a hidden copy laid
    // out alike (each thumbnail a box its size) gives the height to set.
    fit() {
      if (!this.data.grow) return;
      const ops = toDelta(this.self().shown || "", this.data.assets as never[]);
      const parts = ops.map((op) => (typeof op.insert === "string" ? { text: op.insert } : { image: true }));
      this.setData({ parts }, () => {
        this.createSelectorQuery().select(".mirror").boundingClientRect((r: { height?: number; width?: number } | null) => {
          if (!r || !r.width) return;
          const shown = Math.ceil(r.height || 0);
          const height = Math.min(this.data.grow * LINE, Math.max(LINE, shown));
          if (height !== this.data.height) this.setData({ height });
        }).exec();
      });
    },
    input(e: WechatMiniprogram.CustomEvent<{ delta?: { ops?: object[] } }>) {
      const s = this.self(), before = s.shown || "";
      const value = fromDelta(e.detail.delta?.ops || [], this.data.assets as never[]);
      if (value === before) return;
      // A blur can echo the text from before the thumbnail was inserted.
      if (value === s.closed) return this.render();
      // After switching to a smaller model limit, let a long draft shrink.
      const chars = Array.from(value).length;
      if (chars > this.data.max && chars >= Array.from(before).length) {
        this.render(); // back to the last allowed text
        wx.showToast({ title: `最多 ${this.data.max} 字`, icon: "none" });
        return;
      }
      s.shown = value;
      this.fit();
      this.triggerEvent("input", { value, cursor: caretAfter(before, value) });
    },
    focus() {
      this.self().closed = undefined;
      this.listen(true);
      this.triggerEvent("focus");
    },
    blur() {
      this.triggerEvent("blur");
    },
    // Closes the keyboard (the @ picker then opens with room to tap).
    close() {
      const s = this.self();
      s.closed = s.shown;
      s.ctx?.blur();
    },
    listen(on: boolean) {
      const s = this.self();
      if (s.keyboard) wx.offKeyboardHeightChange?.(s.keyboard);
      s.keyboard = undefined;
      if (!on || typeof wx.onKeyboardHeightChange !== "function") return;
      s.keyboard = (r: { height: number }) => {
        this.triggerEvent("keyboard", { height: r.height });
        if (!r.height) this.listen(false);
      };
      wx.onKeyboardHeightChange(s.keyboard);
    },
  },
});
