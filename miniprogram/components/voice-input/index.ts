import { record, stop, holds, microphoneFailed, microphoneAllowed } from "../../services/microphone";
import type { Recorded } from "../../services/microphone";
import { transcribeVoice } from "../../services/request";

// 语音输入 (as WeChat's): hold to talk, up to a minute; let go and the words
// come back as "text" for the page to put in its input (read before sending);
// slide up and let go to drop it. "busy" says when it holds the microphone or
// is turning words into text (the page keeps it in place meanwhile). Recognition is 豆包流式语音识别2.0 on the
// server (services/request transcribeVoice); the audio is not kept.
const MAX = 60, CANCEL_PX = 70; // past the bar's top by this (the × is above it)
// The wave: bars of their own height and pace, so it moves like a voice.
const BARS = Array.from({ length: 18 }, (_, i) => ({ h: 14 + ((i * 7) % 5) * 5 + (i % 3) * 3, d: 0.42 + ((i * 5) % 7) * 0.07, o: ((i * 3) % 8) * 0.06 }));
type State = "" | "recording" | "cancel" | "busy";
type VoiceSelf = {
  data: { state: State; clock: string; left: number; disabled: boolean; above: number };
  setData(v: Record<string, unknown>): void;
  triggerEvent(name: string, detail?: object): void;
  startY: number;
  barTop: number; // the bar's top on screen (0: not measured yet)
  finger: number; // the touch holding the bar (another finger is ignored)
  pressing: boolean;
  started: number;
  measure(): void;
  timer: number;
  reset(): void;
  stopped(res: Recorded): void;
  failed(message: string): void;
};
const say = (title: string) => void wx.showToast({ title, icon: "none" });
// The touch of the finger holding the bar among those this event is about
// (touchend's touches still list the fingers left down: not those).
const own = (e: WechatMiniprogram.TouchEvent, finger: number) =>
  (e.type === "touchmove" ? e.touches : e.changedTouches || e.touches || []).find((t) => t.identifier === finger);
const clock = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;

Component({
  properties: { disabled: { type: Boolean, value: false } },
  data: { state: "" as State, clock: "0:00", left: 0, above: 120, bars: BARS },
  lifetimes: {
    ready(this: VoiceSelf) {
      this.measure(); // where the bubble and × go, before the first press
    },
    detached(this: VoiceSelf) {
      if (holds(this)) stop(this, true);
      clearInterval(this.timer);
    },
  },
  // The page hidden (home, a call): what was said so far is dropped.
  pageLifetimes: {
    hide(this: VoiceSelf) {
      this.pressing = false;
      if (holds(this)) stop(this, true);
      if (this.data.state !== "busy") this.reset();
    },
  },
  methods: {
    // The bar's place on screen: the overlay above it, the line to cancel.
    measure(this: VoiceSelf) {
      const height = wx.getWindowInfo?.().windowHeight || 0;
      const query = (this as unknown as Partial<WechatMiniprogram.Component.TrivialInstance>).createSelectorQuery?.();
      query?.select("#hold").boundingClientRect((r) => {
        if (!r) return;
        this.barTop = r.top;
        if (height) this.setData({ above: Math.max(0, Math.round(height - r.top)) });
      }).exec();
    },
    async start(this: VoiceSelf, e: WechatMiniprogram.TouchEvent) {
      const touch = e.changedTouches?.[0] || e.touches?.[0];
      if (this.data.state || this.data.disabled || this.pressing || !touch) return;
      this.pressing = true;
      this.finger = touch.identifier;
      this.startY = touch.clientY;
      // Asked first (WeChat's dialog would take the finger off the bar).
      const allowed = await microphoneAllowed();
      if (allowed === "now") say("已允许使用麦克风，请按住说话");
      if (allowed !== "yes" || !this.pressing) return void (this.pressing = false); // let go meanwhile
      this.started = Date.now();
      try {
        record(this, { duration: MAX * 1000, format: "mp3", sampleRate: 16000, numberOfChannels: 1, encodeBitRate: 48000 });
      } catch (err) {
        this.pressing = false;
        return this.failed((err as Error).message || "");
      }
      wx.vibrateShort?.({ type: "light", fail: () => undefined });
      this.setData({ state: "recording", clock: "0:00", left: 0 });
      this.triggerEvent("busy", { busy: true });
      this.measure();
      this.timer = setInterval(() => {
        const s = Math.min(MAX, Math.floor((Date.now() - this.started) / 1000));
        this.setData({ clock: clock(s), left: s >= MAX - 10 && s < MAX ? MAX - s : 0 });
      }, 1000) as unknown as number;
    },
    move(this: VoiceSelf, e: WechatMiniprogram.TouchEvent) {
      if (this.data.state !== "recording" && this.data.state !== "cancel") return;
      const touch = own(e, this.finger);
      if (!touch) return;
      const up = this.barTop ? this.barTop - touch.clientY > CANCEL_PX : this.startY - touch.clientY > CANCEL_PX + 20;
      const state = up ? "cancel" : "recording";
      if (state === this.data.state) return;
      if (state === "cancel") wx.vibrateShort?.({ type: "light", fail: () => undefined }); // crossed the line
      this.setData({ state });
    },
    end(this: VoiceSelf, e: WechatMiniprogram.TouchEvent) {
      if (e && !own(e, this.finger)) return; // another finger let go
      this.pressing = false;
      if (this.data.state === "cancel") return stop(this, true), this.reset();
      if (this.data.state === "recording") stop(this); // its stop brings the words
    },
    cancel(this: VoiceSelf, e?: WechatMiniprogram.TouchEvent) {
      if (e?.changedTouches?.length && !own(e, this.finger)) return; // another finger's
      this.pressing = false;
      if (this.data.state === "busy") return;
      stop(this, true);
      this.reset();
    },
    reset(this: VoiceSelf) {
      clearInterval(this.timer);
      this.setData({ state: "", clock: "0:00", left: 0 });
      this.triggerEvent("busy", { busy: false });
    },
    stopped(this: VoiceSelf, res: Recorded) {
      clearInterval(this.timer);
      // Stopped by itself (the minute, a call) while over the ×: as cancelled.
      if (this.data.state === "cancel") return this.reset();
      const ms = res.duration || Date.now() - this.started;
      if (ms < 1000) return this.reset(), say("说话时间太短");
      this.setData({ state: "busy" });
      transcribeVoice(res.tempFilePath)
        .then((text) => {
          if (text) this.triggerEvent("text", { text });
          else say("没有听清，请再说一次");
        })
        .catch((err: Error) => say(err.message || "没有识别成功，请再说一次"))
        .finally(() => this.reset());
    },
    failed(this: VoiceSelf, message: string) {
      this.reset();
      if (!microphoneFailed(message)) say(/还在结束/.test(message) ? message : "录音没有成功，请重试");
    },
  },
});
