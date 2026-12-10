import { record, stop, holds, microphoneFailed, microphoneAllowed, microphoneGranted, primeMicrophone } from "../../services/microphone";
import type { Recorded } from "../../services/microphone";
import { openVoiceStream } from "../../services/voice-stream";
import { transcribeVoice } from "../../services/request";
import { login, sessionToken } from "../../services/session";

const MAX_SECONDS = 60;
const CANCEL_PX = 64;
const HOLD_MS = 180;
const TAP_DRIFT_PX = 20;
const STOP_MS = 3200;
type VoiceState = "" | "recording" | "cancel" | "stopping" | "working";
type Touch = WechatMiniprogram.TouchEvent;
type Finger = { id: number; x: number; y: number; armed: boolean; key?: boolean; moved?: boolean };
type VoiceSelf = {
  data: { state: VoiceState; clock: string; disabled: boolean; mode: boolean; available: boolean };
  setData(v: Record<string, unknown>): void;
  triggerEvent(name: string, detail?: object): void;
  alive: boolean;
  finger?: Finger;
  started: number;
  timer: ReturnType<typeof setInterval>;
  stopTimer: ReturnType<typeof setTimeout>;
  holdTimer: ReturnType<typeof setTimeout>;
  token: string;
  stream?: ReturnType<typeof openVoiceStream>;
  arm(event: Touch, key?: boolean): boolean;
  holdMic(): Promise<void>;
  begin(): Promise<void>;
  setMode(mode: boolean): void;
  clear(): void;
  abandon(): void;
  finishHold(cancel?: boolean): void;
  frame(res: WechatMiniprogram.OnFrameRecordedListenerResult): void;
  stopped(res: Recorded): Promise<void>;
  failed(message: string): void;
};

const say = (title: string) => void wx.showToast({ title, icon: "none" });
const findTouch = (touches: Touch["touches"] | undefined, id: number) =>
  touches?.find((touch) => touch.identifier === id);
const released = (event: Touch, finger: Finger) =>
  Array.isArray(event.touches) && !findTouch(event.touches, finger.id);

Component({
  properties: {
    disabled: { type: Boolean, value: false },
    available: { type: Boolean, value: true, observer(this: VoiceSelf, available: boolean) {
      if (available) return;
      if (this.finger) this.abandon();
      this.setMode(false);
    } },
  },
  data: { state: "" as VoiceState, clock: "0:00", mode: false },
  lifetimes: {
    attached(this: VoiceSelf) {
      this.alive = true;
      primeMicrophone();
    },
    detached(this: VoiceSelf) {
      this.alive = false;
      this.abandon();
    },
  },
  pageLifetimes: {
    hide(this: VoiceSelf) {
      if (this.data.state !== "working") this.abandon();
    },
  },
  methods: {
    setMode(this: VoiceSelf, mode: boolean) {
      if (this.data.mode === mode) return;
      this.setData({ mode });
      this.triggerEvent("mode", { active: mode });
    },
    touchKey(this: VoiceSelf, event: Touch) {
      if (!this.arm(event, true)) return;
      if (!this.data.mode) {
        this.holdTimer = setTimeout(() => { void this.holdMic(); }, HOLD_MS);
      }
    },
    arm(this: VoiceSelf, event: Touch, key = false) {
      const touch = event.changedTouches?.[0];
      const finger = this.finger;
      if (finger) {
        // A new touch cannot be the same press, even if the device reused its ID.
        if (released(event, finger) || findTouch(event.changedTouches, finger.id)) this.finishHold();
        return false;
      }
      if (this.data.state || this.data.disabled || !this.data.available || !touch) return false;
      this.finger = { id: touch.identifier, x: touch.clientX ?? 0, y: touch.clientY, armed: true, key, moved: false };
      return true;
    },
    async start(this: VoiceSelf, event: Touch) {
      if (this.arm(event)) await this.begin();
    },
    async holdMic(this: VoiceSelf) {
      clearTimeout(this.holdTimer);
      if (!this.data.mode && this.finger?.armed && !this.finger.moved) await this.begin();
    },
    async begin(this: VoiceSelf) {
      const finger = this.finger;
      if (!finger?.armed || this.data.disabled || !this.data.available) return;
      finger.armed = false;
      const token = sessionToken();
      if (!token) {
        this.clear();
        void login("upload").catch(() => undefined);
        return;
      }
      if (!microphoneGranted()) {
        const allowed = await microphoneAllowed();
        if (this.alive && allowed === "now") say("已允许使用麦克风，请再按住说话");
        if (!this.alive || this.finger !== finger) return;
        if (allowed !== "yes" || this.data.disabled || !this.data.available || sessionToken() !== token) {
          this.clear();
          return;
        }
      }
      this.token = token;
      try {
        record(this, { duration: MAX_SECONDS * 1000, format: "mp3", sampleRate: 16000, numberOfChannels: 1, encodeBitRate: 48000, frameSize: 1 });
      } catch (err) {
        this.failed((err as Error).message || "");
        return;
      }
      if (!holds(this)) return; // WeChat can report a start failure before returning.
      this.started = Date.now();
      this.stream = openVoiceStream(token);
      this.setData({ state: "recording", clock: "0:00" });
      this.timer = setInterval(() => {
        const seconds = Math.floor((Date.now() - this.started) / 1000);
        if (seconds >= MAX_SECONDS || !holds(this)) return this.finishHold();
        this.setData({ clock: `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}` });
      }, 1000);
      this.triggerEvent("busy", { busy: true });
      wx.vibrateShort?.({ type: "light", fail() {} });
    },
    move(this: VoiceSelf, event: Touch) {
      const finger = this.finger;
      if (!finger) return;
      const touch = findTouch(event.touches, finger.id);
      if (!touch) {
        if (released(event, finger)) this.finishHold();
        return;
      }
      if (!holds(this)) {
        if (finger.key && (Math.abs((touch.clientX ?? 0) - finger.x) > TAP_DRIFT_PX || Math.abs(touch.clientY - finger.y) > TAP_DRIFT_PX)) {
          finger.moved = true;
          clearTimeout(this.holdTimer);
        }
        return;
      }
      const state = finger.y - touch.clientY > CANCEL_PX ? "cancel" : "recording";
      if (state !== this.data.state) this.setData({ state });
    },
    end(this: VoiceSelf, event: Touch) {
      const finger = this.finger;
      if (!finger) return;
      const touch = findTouch(event.changedTouches, finger.id);
      if (!touch && !released(event, finger)) return;
      this.finishHold(touch && Number.isFinite(touch.clientY) ? finger.y - touch.clientY > CANCEL_PX : undefined);
      if (touch && finger.key && finger.armed && !finger.moved && !this.data.disabled && this.data.available) {
        this.setMode(!this.data.mode);
      }
    },
    finishHold(this: VoiceSelf, cancel = this.data.state === "cancel") {
      clearTimeout(this.holdTimer);
      this.finger = undefined;
      if (this.data.state === "stopping") return;
      if (!holds(this)) {
        if (this.data.state) this.clear();
        return;
      }
      if (cancel) return this.abandon();
      clearInterval(this.timer);
      this.setData({ state: "stopping" });
      this.stopTimer = setTimeout(() => this.failed(""), STOP_MS);
      stop(this);
    },
    cancel(this: VoiceSelf, event: Touch) {
      const finger = this.finger;
      if (finger && (findTouch(event.changedTouches, finger.id) || released(event, finger) ||
        (!event.changedTouches?.length && !event.touches?.length))) this.abandon();
    },
    frame(this: VoiceSelf, res: WechatMiniprogram.OnFrameRecordedListenerResult) {
      this.stream?.frame(res.frameBuffer);
    },
    clear(this: VoiceSelf) {
      this.finger = undefined;
      this.stream?.cancel();
      this.stream = undefined;
      clearTimeout(this.holdTimer);
      clearInterval(this.timer);
      clearTimeout(this.stopTimer);
      if (!this.alive) return;
      this.setData({ state: "", clock: "0:00" });
      this.triggerEvent("busy", { busy: false });
    },
    abandon(this: VoiceSelf) {
      if (holds(this)) stop(this, true);
      this.clear();
    },
    async stopped(this: VoiceSelf, res: Recorded) {
      clearInterval(this.timer);
      clearTimeout(this.stopTimer);
      const stream = this.stream, token = this.token;
      if (!stream || !this.alive) return;
      if (this.data.state === "cancel") return this.clear();
      const duration = res.duration || Date.now() - this.started;
      if (duration < 500) {
        say(duration < 250 && this.data.mode ? "请按住说话，松手转文字" : "说话时间太短");
        return this.clear();
      }
      this.finger = undefined;
      this.setData({ state: "working" });
      const current = () => this.alive && this.stream === stream && sessionToken() === token;
      try {
        const answer = await stream.finish();
        if (!current()) return;
        if (answer !== "fallback" && "error" in answer) return say(answer.error);
        const text = answer === "fallback" ? await transcribeVoice(res.tempFilePath, token) : answer.text;
        if (!current()) return;
        if (text) {
          this.clear();
          this.setMode(false);
          this.triggerEvent("text", { text });
        } else {
          say("没有听清，请再说一次");
        }
      } catch (err) {
        if (current()) say((err as Error).message || "没有识别成功，请再说一次");
      } finally {
        if (this.stream === stream) this.clear();
      }
    },
    failed(this: VoiceSelf, message: string) {
      if (this.alive && !microphoneFailed(message)) say(/还在结束/.test(message) ? message : "录音没有成功，请重试");
      this.abandon();
    },
  },
});
