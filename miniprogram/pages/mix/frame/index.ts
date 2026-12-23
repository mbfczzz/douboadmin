import { request } from "../../../services/request";
import type { Asset, Row } from "../../../services/types";
import type { Frame } from "../removal-data";

// <mix-frame>: the video as stills, to choose a moment by what is seen then
// (videos play on the approved player's page only). Reports `at` in seconds
// as the slider moves; the still is read once it rests.
type Run = { timer: number; seq: number; tick: number; id: string; kept: Map<number, string> };
type Self = {
  data: { source: Row<Asset> | null; at: number; frames: boolean; last: number };
  setData(v: Record<string, unknown>): void;
  triggerEvent(name: string, detail: unknown): void;
  open(): void;
  load(id: string): void;
  read(tick: number, wait: number): void;
};
type Slide = WechatMiniprogram.CustomEvent<{ value: number }>;
const runs = new WeakMap<object, Run>();
const rest = 300; // ms the slider rests before its still is read
const keep = 8; // stills kept, so going back costs nothing

function runOf(owner: object) {
  let run = runs.get(owner);
  if (!run) runs.set(owner, (run = { timer: 0, seq: 0, tick: 0, id: "", kept: new Map() }));
  return run;
}

Component({
  options: { multipleSlots: false },
  properties: {
    source: { type: Object, value: null as unknown as Row<Asset> },
    at: { type: Number, value: 0 },
    marks: { type: Array, value: [] }, // { start, end } shown on the track
    active: { type: Number, value: -1 },
    frames: { type: Boolean, value: false }, // the server can read a still
    disabled: { type: Boolean, value: false },
  },
  data: { image: "", loading: false, missed: false, value: 0, last: 1, seconds: 0, now: "0.0", bars: [] as { left: number; width: number }[] },
  observers: {
    source(this: Self) {
      this.open();
    },
    at(this: Self, at: number) {
      const run = runOf(this), tick = Math.round(at * 10);
      if (tick === run.tick) return; // its own move, come back
      run.tick = tick;
      this.setData({ value: tick, now: (tick / 10).toFixed(1) });
      this.read(tick, rest);
    },
    "marks, seconds"(this: Self, marks: { start: number; end: number }[], seconds: number) {
      const share = (n: number) => Math.round((n / (seconds || 1)) * 1000) / 10;
      this.setData({ bars: marks.map((m) => ({ left: share(m.start), width: share(m.end - m.start) })) });
    },
  },
  lifetimes: {
    attached(this: Self) {
      this.open();
    },
    detached(this: Self) {
      const run = runOf(this);
      clearTimeout(run.timer);
      run.seq++;
    },
  },
  methods: {
    // A video given, or another one.
    open(this: Self) {
      const { source } = this.data;
      const seconds = source?.data.duration || 0, tick = Math.round(this.data.at * 10);
      if (!source || source.id === runOf(this).id) return;
      this.load(source.id);
      runOf(this).tick = tick;
      this.setData({ image: "", loading: false, missed: false, value: tick, now: (tick / 10).toFixed(1),
        seconds: Math.round(seconds * 10) / 10, last: Math.max(1, Math.ceil(seconds * 10 - 1e-6) - 1) });
      if (tick) this.read(tick, rest);
    },
    load(this: Self, id: string) {
      const run = runOf(this);
      clearTimeout(run.timer);
      Object.assign(run, { id, tick: 0, kept: new Map(), seq: run.seq + 1 });
    },
    changing(this: Self, e: Slide) {
      const run = runOf(this);
      run.tick = e.detail.value;
      this.setData({ now: (run.tick / 10).toFixed(1) });
      this.triggerEvent("at", { at: run.tick / 10 });
    },
    change(this: Self, e: Slide) {
      const run = runOf(this);
      run.tick = e.detail.value;
      this.setData({ value: run.tick, now: (run.tick / 10).toFixed(1) });
      this.triggerEvent("at", { at: run.tick / 10 });
      this.read(run.tick, rest);
    },
    mark(this: Self, e: WechatMiniprogram.TouchEvent) {
      this.triggerEvent("mark", { index: Number(e.currentTarget.dataset.i) });
    },
    play(this: Self) {
      this.triggerEvent("play", {});
    },
    read(this: Self, tick: number, wait: number) {
      const run = runOf(this), id = run.id, seq = ++run.seq;
      clearTimeout(run.timer);
      if (!this.data.frames || !id) return;
      const kept = run.kept.get(tick);
      if (kept) return this.setData({ image: kept, loading: false, missed: false });
      this.setData({ loading: true });
      run.timer = setTimeout(async () => {
        let image = "";
        try {
          image = (await request<Frame>("/mix/subtitle-frame", "POST", { assetId: id, at: tick / 10 })).image;
        } catch { /* the last still stays, and says so */ }
        if (seq !== run.seq) return;
        if (image) {
          run.kept.set(tick, image);
          if (run.kept.size > keep) run.kept.delete(run.kept.keys().next().value!);
        }
        this.setData({ loading: false, missed: !image, ...(image ? { image } : {}) });
      }, wait) as unknown as number;
    },
  },
});
