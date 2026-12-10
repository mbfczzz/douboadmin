import { record, stop, holds, microphoneFailed, microphoneAllowed, microphoneGranted, primeMicrophone } from "../../services/microphone";
import type { Recorded } from "../../services/microphone";
import { openVoiceStream } from "../../services/voice-stream";
import { transcribeVoice } from "../../services/request";
import { login, sessionToken } from "../../services/session";

const MAX_SECONDS = 60;
const CANCEL_PX = 64;
const HOLD_MS = 180;
const TAP_DRIFT_PX = 20;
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
  lastFrame: boolean;
  arm(event: Touch, key?: boolean): boolean;
  holdMic(): Promise<void>;
  begin(): Promise<void>;
  setMode(mode: boolean): void;
  toggleMode(): void;
  clear(): void;
  abandon(): void;
  frame(res: WechatMiniprogram.OnFrameRecordedListenerResult): void;
  stopped(res: Recorded): Promise<void>;
  failed(message: string): void;
  end(event: Touch): void;
};

const say = (title: string) => void wx.showToast({ title, icon: "none" });
const own = (event: Touch, id: number | undefined) =>
  (event.type === "touchmove" ? event.touches : event.changedTouches || []).find((touch) => touch.identifier === id);

Component({
  properties: {
    disabled: { type: Boolean, value: false },
    available: { type: Boolean, value: true, observer(this: VoiceSelf, available: boolean) {
      if (!available && this.data.mode) this.setMode(false);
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
    toggleMode(this: VoiceSelf) {
      if (!this.data.state && !this.data.disabled && this.data.available) this.setMode(!this.data.mode);
    },
    touchKey(this: VoiceSelf, event: Touch) {
      if (!this.arm(event, true)) return;
      if (!this.data.mode) {
        clearTimeout(this.holdTimer);
        this.holdTimer = setTimeout(() => { void this.holdMic(); }, HOLD_MS);
      } else if (this.finger) {
        this.finger.armed = false;
      }
    },
    arm(this: VoiceSelf, event: Touch, key = false) {
      const touch = event.changedTouches?.[0];
      if (this.finger || this.data.state || this.data.disabled || !this.data.available || !touch) return false;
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
      this.lastFrame = false;
      try {
        record(this, { duration: MAX_SECONDS * 1000, format: "mp3", sampleRate: 16000, numberOfChannels: 1, encodeBitRate: 48000, frameSize: 1 });
      } catch (err) {
        this.failed((err as Error).message || "");
        return;
      }
      this.started = Date.now();
      this.stream = openVoiceStream(token);
      this.setData({ state: "recording", clock: "0:00" });
      this.triggerEvent("busy", { busy: true });
      wx.vibrateShort?.({ type: "light", fail() {} });
      this.timer = setInterval(() => {
        const seconds = Math.min(MAX_SECONDS, Math.floor((Date.now() - this.started) / 1000));
        this.setData({ clock: `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}` });
      }, 1000);
    },
    move(this: VoiceSelf, event: Touch) {
      const touch = own(event, this.finger?.id);
      if (!this.finger || !touch) return;
      if (!holds(this)) {
        if (this.finger.key && (Math.abs((touch.clientX ?? 0) - this.finger.x) > TAP_DRIFT_PX || Math.abs(touch.clientY - this.finger.y) > TAP_DRIFT_PX)) {
          this.finger.moved = true;
          clearTimeout(this.holdTimer);
        }
        return;
      }
      const state = this.finger.y - touch.clientY > CANCEL_PX ? "cancel" : "recording";
      if (state !== this.data.state) this.setData({ state });
    },
    endKey(this: VoiceSelf, event: Touch) {
      const touch = own(event, this.finger?.id);
      if (!this.finger || !touch) return;
      clearTimeout(this.holdTimer);
      if (!holds(this) && this.finger.key) {
        const moved = this.finger.moved;
        this.finger = undefined;
        if (!moved) this.toggleMode();
        return;
      }
      this.end(event);
    },
    end(this: VoiceSelf, event: Touch) {
      const touch = own(event, this.finger?.id);
      if (!this.finger || !touch) return;
      clearTimeout(this.holdTimer);
      const cancel = this.finger.y - touch.clientY > CANCEL_PX;
      this.finger = undefined;
      if (!holds(this)) return;
      if (cancel) return this.abandon();
      this.setData({ state: "stopping" });
      this.stopTimer = setTimeout(() => this.failed(""), 3200);
      stop(this);
    },
    cancel(this: VoiceSelf, event: Touch) {
      if (event.changedTouches?.length && !own(event, this.finger?.id)) return;
      clearTimeout(this.holdTimer);
      if (this.finger) this.abandon();
    },
    frame(this: VoiceSelf, res: WechatMiniprogram.OnFrameRecordedListenerResult) {
      this.stream?.frame(res.frameBuffer);
      this.lastFrame ||= res.isLastFrame;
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
