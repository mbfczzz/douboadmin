// 录音 for a reference audio: up to max seconds (what the model still
// takes; the recorder stops itself there), at least min, MP3. Played back
// before 使用, which hands the file to the page ("done": path, duration
// in seconds, size); "close" when left.
type Recorded = { tempFilePath: string; duration: number; fileSize: number };
type Data = { show: boolean; max: number; min: number; state: string; clock: string; maxClock: string; percent: number; playing: boolean; hint: string };
type Self = {
  data: Data;
  setData(v: Partial<Data>): void;
  triggerEvent(name: string, detail?: object): void;
  recorded?: Recorded;
  started: number;
  timer: number;
  player?: WechatMiniprogram.InnerAudioContext;
  reset(): void;
  quiet(): void;
  stopped(res: Recorded): void;
  failed(message: string): void;
  play(): void;
  close(): void;
};

// The recorder is one for the whole mini-program: its events go to the sheet recording.
let active: Self | null = null;
let wired = false;
function recorder() {
  const r = wx.getRecorderManager();
  if (!wired) {
    wired = true;
    r.onStop((res) => active?.stopped(res as unknown as Recorded));
    r.onError((e) => active?.failed(e.errMsg || ""));
    // A call or another app's sound: the recording ends there, kept so far.
    r.onInterruptionBegin(() => active && r.stop());
  }
  return r;
}
const clock = (s: number) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, "0")}`;

Component({
  properties: {
    show: { type: Boolean, value: false },
    max: { type: Number, value: 15 },
    min: { type: Number, value: 2 },
  },
  data: { state: "idle", clock: "0:00", maxClock: "0:15", percent: 0, playing: false, hint: "" },
  observers: {
    "show, max, min"(this: Self, show: boolean) {
      if (show) this.reset();
      else this.quiet();
    },
  },
  lifetimes: {
    detached(this: Self) {
      this.quiet();
      this.player?.destroy();
      this.player = undefined;
    },
  },
  // The page hidden (home, another app): a recording stops and the sheet closes.
  pageLifetimes: {
    hide(this: Self) {
      if (this.data.show) this.close();
    },
  },
  methods: {
    reset(this: Self) {
      this.recorded = undefined;
      this.setData({ state: "idle", clock: "0:00", maxClock: clock(this.data.max), percent: 0, playing: false, hint: `点击开始录音，最短 ${this.data.min} 秒，最长 ${this.data.max} 秒` });
    },
    // Leaving: a recording stops and is dropped, a playback stops.
    quiet(this: Self) {
      clearInterval(this.timer);
      if (active === this && this.data.state === "recording") (active = null), recorder().stop();
      this.player?.stop();
      this.setData({ playing: false });
    },
    toggle(this: Self) {
      if (this.data.state === "recording") return recorder().stop();
      if (this.data.state === "done") return this.play();
      active = this;
      this.started = Date.now();
      recorder().start({ duration: this.data.max * 1000, format: "mp3", sampleRate: 44100, numberOfChannels: 1, encodeBitRate: 128000 });
      this.setData({ state: "recording", hint: "录音中，再点一次结束" });
      this.timer = setInterval(() => {
        const s = Math.min(this.data.max, (Date.now() - this.started) / 1000);
        this.setData({ clock: clock(s), percent: Math.round((s / this.data.max) * 100) });
      }, 100) as unknown as number;
    },
    stopped(this: Self, res: Recorded) {
      clearInterval(this.timer);
      active = null;
      const seconds = (res.duration || Date.now() - this.started) / 1000;
      if (seconds < this.data.min) {
        this.reset();
        return this.setData({ hint: `录音太短，至少需要 ${this.data.min} 秒，请重新录` });
      }
      this.recorded = { ...res, duration: seconds };
      this.setData({ state: "done", clock: clock(seconds), percent: Math.round((Math.min(seconds, this.data.max) / this.data.max) * 100), hint: "可以先试听，满意就点「使用」" });
    },
    failed(this: Self, message: string) {
      clearInterval(this.timer);
      active = null;
      this.reset();
      if (/auth|permission|deny/i.test(message))
        return void wx.showModal({ title: "需要麦克风权限", content: "请在设置中允许使用麦克风后再录音", confirmText: "去设置", success: (r) => r.confirm && wx.openSetting({}) });
      this.setData({ hint: "录音没有成功，请重试" });
    },
    play(this: Self) {
      if (!this.recorded) return;
      if (!this.player) {
        this.player = wx.createInnerAudioContext();
        this.player.onEnded(() => this.setData({ playing: false }));
        this.player.onStop(() => this.setData({ playing: false }));
      }
      if (this.data.playing) return this.player.pause(), this.setData({ playing: false });
      this.player.src = this.recorded.tempFilePath;
      this.player.play();
      this.setData({ playing: true });
    },
    redo(this: Self) {
      this.player?.stop();
      this.reset();
    },
    use(this: Self) {
      if (!this.recorded) return; // a second tap: already on its way
      this.player?.stop();
      const { tempFilePath: path, duration, fileSize: size } = this.recorded;
      this.recorded = undefined;
      this.triggerEvent("done", { path, duration, size });
    },
    close(this: Self) {
      this.quiet();
      this.triggerEvent("close");
    },
  },
});
