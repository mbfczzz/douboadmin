// The 混剪 preview: pictures cut one after another the way the chosen
// 混剪风格 cuts them (its pace, transitions, punch zooms and colour, as the
// server's mixplan/looks.go and mixrender grade do). It shows the look's
// example photos, the user's own materials, or a plan's scenes with their
// words, and only the pictures it is given: nothing is fetched or rendered.
type Shot = { src: string; seconds: number; text?: string };
type Material = { isImage?: boolean; data?: { url?: string; thumbnailUrl?: string } };
type Layer = { key: number; src: string; fx: string; seconds: number };
type Run = {
  timer: number; left: number; started: number; seq: number; reading: number;
  sig: string; shots: Shot[]; hidden: boolean; away: boolean;
  io?: WechatMiniprogram.IntersectionObserver;
};
type Props = { shots: Shot[]; assets: Material[]; demo: string[]; look: string; scanning: boolean };

// pace: how long a cut holds; every so many cuts one is the look's
// transition (the rest are hard cuts); punch: every other cut zooms in.
const LOOKS: Record<string, { pace: number; every: number; enter: string; punch?: boolean }> = {
  beat: { pace: 1.4, every: 4, enter: "flash", punch: true },
  sell: { pace: 2.2, every: 3, enter: "left" },
  outfit: { pace: 2, every: 2, enter: "left" },
  food: { pace: 2, every: 3, enter: "up" },
  mood: { pace: 3.2, every: 1, enter: "fade" },
  story: { pace: 2.6, every: 3, enter: "fade" },
};
const CHOOSING = { pace: 2, every: 1, enter: "fade" }; // AI 来选: no look yet
const NOTES = ["正在看素材", "挑出好看的画面", "排镜头和节奏", "写字幕文案"];
const NOTE_EVERY = 2400; // ms each note shows while AI reads
const runs = new WeakMap<object, Run>();
function runOf(owner: object) {
  let run = runs.get(owner);
  if (!run) runs.set(owner, (run = { timer: 0, left: 0, started: 0, seq: 0, reading: 0, sig: "", shots: [], hidden: false, away: false }));
  return run;
}
// How cut k (from 1) comes in; the loop starts over with a fade.
function cutFx(look: string, k: number) {
  const l = LOOKS[look] || CHOOSING;
  if (k === 0) return "fade";
  if (l.every && k % l.every === 0) return l.enter;
  return l.punch && k % 2 === 1 ? "punch" : "cut";
}
function shotsOf(d: Props): Shot[] {
  if (d.shots.length) return Array.from(d.shots, (s) => ({ src: s?.src || "", seconds: Math.max(0.3, Number(s?.seconds) || 1), text: s?.text || "" }));
  const pace = d.scanning ? 0.6 : (LOOKS[d.look] || CHOOSING).pace;
  const srcs = d.assets.length ? d.assets.map((a) => a.data?.thumbnailUrl || (a.isImage && a.data?.url) || "") : d.demo;
  return srcs.filter(Boolean).map((src) => ({ src, seconds: pace }));
}

Component({
  properties: {
    shots: { type: Array, value: [] }, // a plan's scenes: { src, seconds, text }
    assets: { type: Array, value: [] }, // the user's materials
    demo: { type: Array, value: [] }, // the look's example photos
    look: { type: String, value: "" },
    ratio: { type: String, value: "9:16" },
    caption: { type: String, value: "" }, // 字幕样式; "" shows no words
    scanning: { type: Boolean, value: false }, // AI is reading the materials
    size: { type: String, value: "hero" }, // hero | plan
  },
  // tick: the cut being shown (its bar fills anew); held: off screen or away.
  data: { layers: [] as Layer[], at: 0, tick: 0, text: "", bars: [] as number[], flashes: [] as number[], paused: false, held: false, note: "", frame: "portrait" },
  observers: {
    "shots, assets, demo, look, scanning"() {
      this.refresh();
    },
    ratio(ratio: string) {
      this.setData({ frame: ratio === "16:9" ? "wide" : ratio === "1:1" ? "square" : "portrait" });
    },
  },
  lifetimes: {
    attached() {
      const run = runOf(this);
      // Off screen (scrolled away) it holds its cut, as on a hidden page.
      run.io = this.createIntersectionObserver?.({});
      run.io?.relativeToViewport().observe(".stage", (r) => {
        run.hidden = !r.intersectionRatio;
        this.hold();
      });
      this.refresh();
    },
    detached() {
      const run = runOf(this);
      this.halt();
      clearInterval(run.reading);
      run.reading = 0;
      run.io?.disconnect();
    },
  },
  pageLifetimes: {
    hide() {
      runOf(this).away = true;
      this.hold();
    },
    show() {
      runOf(this).away = false;
      this.hold();
    },
  },
  methods: {
    // New pictures, times or look start over; edited words play on.
    refresh() {
      const run = runOf(this), d = this.data as unknown as Props, shots = shotsOf(d);
      const sig = JSON.stringify([shots.map((s) => [s.src, s.seconds]), d.look, d.scanning]);
      this.reading(!!d.scanning);
      run.shots = shots;
      if (sig === run.sig) return this.setData({ text: shots[this.data.at]?.text || "" });
      run.sig = sig;
      this.halt();
      this.setData({ bars: d.shots.length > 1 ? shots.map((s) => s.seconds) : [], paused: false });
      if (shots.length) this.show(0, this.data.layers.length ? "fade" : "cut");
      else this.setData({ layers: [], text: "", at: 0 });
    },
    // The new cut lies over the last one, which slides away under a slide.
    // Whoever lists the cuts hears which one plays (a start over too).
    show(i: number, fx: string) {
      const run = runOf(this), s = run.shots[i], layers = this.data.layers;
      const last = layers[layers.length - 1];
      const layer = { key: ++run.seq, src: s.src, fx, seconds: s.seconds };
      const out = fx === "left" ? "out-left" : fx === "up" ? "out-up" : "";
      this.setData({
        layers: last ? [{ ...last, fx: out }, layer] : [layer],
        at: i,
        tick: run.seq,
        text: s.text || "",
        ...(fx === "flash" ? { flashes: [run.seq] } : {}),
      });
      run.left = s.seconds * 1000;
      this.go();
      this.triggerEvent("cut", { index: i });
    },
    // Off screen or on a hidden page it holds its cut, its bar and drift too.
    hold() {
      const run = runOf(this), held = run.hidden || run.away;
      if (held !== this.data.held) this.setData({ held });
      if (held) this.halt();
      else this.go();
    },
    // While AI reads the materials its notes go on by themselves, so one
    // picture, or none, still shows it at work.
    reading(on: boolean) {
      const run = runOf(this);
      if (on === !!run.reading) return;
      clearInterval(run.reading);
      run.reading = 0;
      let k = 0;
      this.setData({ note: on ? NOTES[0] : "" });
      if (on) run.reading = setInterval(() => {
        if (!run.hidden && !run.away) this.setData({ note: NOTES[++k % NOTES.length] });
      }, NOTE_EVERY) as unknown as number;
    },
    go() {
      const run = runOf(this);
      if (run.timer || run.hidden || run.away || this.data.paused || run.shots.length < 2) return;
      run.started = Date.now();
      run.timer = setTimeout(() => {
        run.timer = 0;
        this.next();
      }, Math.max(0, run.left)) as unknown as number;
    },
    halt() {
      const run = runOf(this);
      if (!run.timer) return;
      clearTimeout(run.timer);
      run.timer = 0;
      run.left -= Date.now() - run.started;
    },
    next() {
      const d = this.data as unknown as Props, k = (this.data.at + 1) % runOf(this).shots.length;
      this.show(k, d.scanning ? "cut" : cutFx(d.look, k));
    },
    toggle() {
      if (this.data.scanning || runOf(this).shots.length < 2) return;
      const paused = !this.data.paused;
      this.setData({ paused });
      if (paused) this.halt();
      else this.go();
    },
    // A tap on a plan's bar plays from that cut.
    seek(e: WechatMiniprogram.TouchEvent) {
      const i = Number(e.currentTarget.dataset.i);
      if (!runOf(this).shots[i]) return;
      this.halt();
      this.show(i, "cut");
    },
  },
});
