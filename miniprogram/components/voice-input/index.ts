import { record, stop, holds, microphoneFailed, microphoneAllowed } from "../../services/microphone";
import type { Recorded } from "../../services/microphone";
import { openVoiceStream } from "../../services/voice-stream";
import { transcribeVoice } from "../../services/request";
import { login, sessionToken } from "../../services/session";

const MAX_SECONDS = 60;
const CANCEL_PX = 64;
type VoiceState = "" | "recording" | "cancel" | "stopping" | "working";
type Touch = WechatMiniprogram.TouchEvent;
type VoiceSelf = {
  data: { state: VoiceState; seconds: number; disabled: boolean };
  setData(v: Record<string, unknown>): void;
  triggerEvent(name: string, detail?: object): void;
  alive: boolean;
  finger?: { id: number; y: number };
  started: number;
  timer: ReturnType<typeof setInterval>;
  stopTimer: ReturnType<typeof setTimeout>;
  token: string;
  stream?: ReturnType<typeof openVoiceStream>;
  lastFrame: boolean;
  clear(): void;
  abandon(): void;
  frame(res: WechatMiniprogram.OnFrameRecordedListenerResult): void;
  stopped(res: Recorded): Promise<void>;
  failed(message: string): void;
};

const say = (title: string) => void wx.showToast({ title, icon: "none" });
const own = (event: Touch, id: number | undefined) =>
  (event.type === "touchmove" ? event.touches : event.changedTouches || []).find((touch) => touch.identifier === id);

Component({
  properties: { disabled: { type: Boolean, value: false } },
  data: { state: "" as VoiceState, seconds: 0 },
  lifetimes: {
    attached(this: VoiceSelf) { this.alive = true; },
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
    async start(this: VoiceSelf, event: Touch) {
      const touch = event.changedTouches?.[0];
      if (this.finger || this.data.state || this.data.disabled || !touch) return;
      const token = sessionToken();
      if (!token) {
        void login("upload").catch(() => undefined);
        return;
      }
      const finger = { id: touch.identifier, y: touch.clientY };
      this.finger = finger;
      const allowed = await microphoneAllowed();
      if (this.alive && allowed === "now") say("已允许使用麦克风，请再按住说话");
      if (!this.alive || this.finger !== finger) return;
      if (allowed !== "yes" || this.data.disabled || sessionToken() !== token) {
        this.clear();
        return;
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
      this.setData({ state: "recording", seconds: 0 });
      this.triggerEvent("busy", { busy: true });
      wx.vibrateShort?.({ type: "light", fail() {} });
      this.timer = setInterval(() => this.setData({
        seconds: Math.min(MAX_SECONDS, Math.floor((Date.now() - this.started) / 1000)),
      }), 1000);
    },
    move(this: VoiceSelf, event: Touch) {
      const touch = own(event, this.finger?.id);
      if (!this.finger || !touch || !holds(this)) return;
      const state = this.finger.y - touch.clientY > CANCEL_PX ? "cancel" : "recording";
      if (state !== this.data.state) this.setData({ state });
    },
    end(this: VoiceSelf, event: Touch) {
      const touch = own(event, this.finger?.id);
      if (!this.finger || !touch) return;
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
      clearInterval(this.timer);
      clearTimeout(this.stopTimer);
      if (!this.alive) return;
      this.setData({ state: "", seconds: 0 });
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
      if ((res.duration || Date.now() - this.started) < 650) {
        say("说话时间太短");
        return this.clear();
      }
      this.finger = undefined;
      this.setData({ state: "working" });
      const current = () => this.alive && this.stream === stream && sessionToken() === token;
      try {
        if (!this.lastFrame) stream.cancel();
        const answer = await stream.finish();
        if (!current()) return;
        if (answer !== "fallback" && "error" in answer) return say(answer.error);
        const text = answer === "fallback" ? await transcribeVoice(res.tempFilePath, token) : answer.text;
        if (!current()) return;
        if (text) this.triggerEvent("text", { text });
        else say("没有听清，请再说一次");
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
