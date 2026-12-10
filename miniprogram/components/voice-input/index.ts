import { record, stop, holds, microphoneFailed, microphoneAllowed } from "../../services/microphone";
import type { Recorded } from "../../services/microphone";
import { transcribeVoice } from "../../services/request";

// Tap-to-record inline bar: starts on mount, runs up to a minute without
// holding the screen; × drops it, ✓ finishes and sends the audio to 豆包流式语音识别2.0
// (services/request transcribeVoice), returning text for the user to read/edit.
const MAX = 60;
const BARS = Array.from({ length: 14 }, (_, i) => ({ h: 10 + ((i * 5) % 4) * 3 + (i % 3) * 2, d: 0.45 + ((i * 5) % 6) * 0.07, o: ((i * 3) % 7) * 0.06 }));
type State = "starting" | "recording" | "busy" | "";
type VoiceSelf = {
  data: { state: State; clock: string; left: number; disabled: boolean };
  setData(v: Record<string, unknown>): void;
  triggerEvent(name: string, detail?: object): void;
  started: number;
  alive: boolean;
  dropped: boolean;
  timer: number;
  begin(): Promise<void>;
  close(): void;
  stopped(res: Recorded): void;
  failed(message: string): void;
};
const say = (title: string) => void wx.showToast({ title, icon: "none" });
const clock = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;

Component({
  properties: { disabled: { type: Boolean, value: false } },
  data: { state: "starting" as State, clock: "0:00", left: 0, bars: BARS },
  lifetimes: {
    attached(this: VoiceSelf) {
      this.alive = true;
      this.dropped = false;
      void this.begin();
    },
    detached(this: VoiceSelf) {
      this.alive = false;
      this.dropped = true;
      if (holds(this)) stop(this, true);
      clearInterval(this.timer);
    },
  },
  // Page hidden (home, a call): drop an unfinished recording so it does not keep the mic.
  pageLifetimes: {
    hide(this: VoiceSelf) {
      if (this.data.state === "busy") return;
      this.dropped = true;
      if (holds(this)) stop(this, true);
      this.close();
    },
  },
  methods: {
    async begin(this: VoiceSelf) {
      if (this.data.disabled) return this.close();
      const allowed = await microphoneAllowed();
      if (!this.alive || this.dropped) return;
      if (allowed === "no") return this.close();
      this.started = Date.now();
      try {
        record(this, { duration: MAX * 1000, format: "mp3", sampleRate: 16000, numberOfChannels: 1, encodeBitRate: 48000 });
      } catch (err) {
        return this.failed((err as Error).message || "");
      }
      wx.vibrateShort?.({ type: "light", fail: () => undefined });
      this.setData({ state: "recording", clock: "0:00", left: 0 });
      this.triggerEvent("busy", { busy: true });
      this.timer = setInterval(() => {
        const s = Math.min(MAX, Math.floor((Date.now() - this.started) / 1000));
        this.setData({ clock: clock(s), left: s >= MAX - 10 && s < MAX ? MAX - s : 0 });
      }, 1000) as unknown as number;
    },
    finish(this: VoiceSelf) {
      if (this.data.state !== "recording") return;
      stop(this);
    },
    cancel(this: VoiceSelf) {
      if (this.data.state === "busy") return;
      this.dropped = true;
      if (holds(this)) stop(this, true);
      this.close();
    },
    close(this: VoiceSelf) {
      clearInterval(this.timer);
      if (this.alive) {
        this.setData({ state: "", clock: "0:00", left: 0 });
        this.triggerEvent("busy", { busy: false });
        this.triggerEvent("close");
      }
    },
    stopped(this: VoiceSelf, res: Recorded) {
      clearInterval(this.timer);
      if (!this.alive || this.dropped) return;
      const ms = res.duration || Date.now() - this.started;
      if (ms < 1000) return say("说话时间太短"), this.close();
      this.setData({ state: "busy" });
      transcribeVoice(res.tempFilePath)
        .then((text) => {
          if (!this.alive) return;
          if (text) this.triggerEvent("text", { text });
          else say("没有听清，请再说一次");
        })
        .catch((err: Error) => this.alive && say(err.message || "没有识别成功，请再说一次"))
        .finally(() => this.close());
    },
    failed(this: VoiceSelf, message: string) {
      if (!microphoneFailed(message)) say(/还在结束/.test(message) ? message : "录音没有成功，请重试");
      this.close();
    },
  },
});
