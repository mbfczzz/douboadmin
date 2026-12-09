// <choice-sheet id="choice-sheet" />: the page's own dark sheet for a few
// ways to go on (services/choice.ts opens it); closed: none chosen.
type ChoiceItem = { key: string; title: string; hint?: string; icon?: string; glyph?: string; off?: boolean }; // off: shown dimmed (a tap still says why)
type ChoiceSelf = {
  data: { visible: boolean; title: string; items: ChoiceItem[] };
  setData(v: Record<string, unknown>): void;
  answer?: (key: string | null) => void;
  settle(key: string | null): void;
};

Component({
  data: { visible: false, title: "", items: [] as ChoiceItem[] },
  lifetimes: {
    detached(this: ChoiceSelf) {
      this.settle(null);
    },
  },
  methods: {
    open(this: ChoiceSelf, options: { title: string; items: ChoiceItem[] }): Promise<string | null> {
      this.settle(null); // one asked before and left open: none
      this.setData({ visible: true, title: options.title, items: options.items });
      return new Promise((resolve) => (this.answer = resolve));
    },
    settle(this: ChoiceSelf, key: string | null) {
      const answer = this.answer;
      this.answer = undefined;
      answer?.(key);
    },
    pick(this: ChoiceSelf, e: WechatMiniprogram.TouchEvent) {
      this.setData({ visible: false });
      this.settle(String(e.currentTarget.dataset.key));
    },
    close(this: ChoiceSelf) {
      this.setData({ visible: false });
      this.settle(null);
    },
  },
});
