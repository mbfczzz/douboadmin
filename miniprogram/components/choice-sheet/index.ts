// <choice-sheet id="choice-sheet" />: the page's own dark sheet for a few
// ways to go on (services/choice.ts opens it); closed: none chosen.
import type { Choice as ChoiceItem } from "../../services/choice";
type ChoiceSelf = {
  data: { visible: boolean; title: string; items: ChoiceItem[] };
  setData(v: Record<string, unknown>): void;
  answer?: (key: string | null) => void;
  opened?: number;
  painted?: number; // when its rows were filled in after it opened (their points)
  shown?: string; // what the row chosen had at its right, as far as it had been there to read
  settle(key: string | null): void;
  resting(): boolean;
};
// A sheet may come up under the finger that asked for it, or take the place of
// the one a row was just chosen on: a second tap of that finger is no choice.
const REST_MS = 400;
// Within that moment of at. A clock put back meanwhile does not hold a sheet shut.
const just = (at?: number) => Date.now() - (at || 0) >= 0 && Date.now() - (at || 0) < REST_MS;

Component({
  data: { visible: false, title: "", items: [] as ChoiceItem[] },
  lifetimes: {
    detached(this: ChoiceSelf) {
      this.settle(null);
    },
  },
  methods: {
    open(this: ChoiceSelf, { title, items, later }: { title: string; items: ChoiceItem[]; later?: Promise<ChoiceItem[]> }): Promise<string | null> {
      this.settle(null); // one asked before and left open: none
      this.opened = Date.now();
      this.painted = 0;
      this.setData({ visible: true, title, items });
      return new Promise((resolve) => {
        this.answer = resolve;
        void later?.then((rows) => {
          if (this.answer !== resolve) return;
          this.painted = Date.now();
          this.setData({ items: rows });
        });
      });
    },
    settle(this: ChoiceSelf, key: string | null) {
      const answer = this.answer;
      this.answer = undefined;
      answer?.(key);
    },
    resting(this: ChoiceSelf) {
      return just(this.opened);
    },
    pick(this: ChoiceSelf, e: WechatMiniprogram.TouchEvent) {
      if (this.resting()) return;
      const { key, value } = e.currentTarget.dataset;
      // Points painted under a finger already on its way (they may have moved the rows too) were not read: asked before it is sent.
      this.shown = just(this.painted) ? "" : String(value || "");
      this.setData({ visible: false });
      this.settle(String(key));
    },
    close(this: ChoiceSelf) {
      if (this.resting()) return;
      this.setData({ visible: false });
      this.settle(null);
    },
  },
});
