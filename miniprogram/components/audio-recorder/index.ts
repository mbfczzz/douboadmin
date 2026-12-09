// 录音 for a reference audio: up to max seconds (what the model still
// takes; the recorder stops itself there), at least min, MP3. Played back
// before 使用, which hands the file to the page ("done": path, duration
// in seconds, size); "close" when left.
type Recorded = { tempFilePath: string; duration: number; fileSize: number };
type RecorderData = { show: boolean; max: number; min: number; state: string; clock: string; maxClock: string; percent: number; run: number; playing: boolean; hint: string };
type RecorderSelf = {
  data: RecorderData;
  setData(v: Partial<RecorderData>): void;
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
let active: RecorderSelf | null = null;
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
// While recording the screen stays on; a light buzz marks start and end.
const awake = (on: boolean) => wx.setKeepScreenOn?.({ keepScreenOn: on, fail: () => undefined });
const buzz = () => wx.vibrateShort?.({ type: "light", fail: () => undefined });
const clock = (s: number) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, "0")}`;

Component({
  properties: {
    show: { type: Boolean, value: false },
    max: { type: Number, value: 15 },
    min: { type: Number, value: 2 },
  },
  data: { state: "idle", clock: "0:00", maxClock: "0:15", percent: 0, run: 0, playing: false, hint: "" },
  observers: {
    "show, max, min"(this: RecorderSelf, show: boolean) {
      if (show) this.reset();
      else this.quiet();
    },
  },
  lifetimes: {
    detached(this: RecorderSelf) {
      this.quiet();
      this.player?.destroy();
      this.player = undefined;
    },
  },
  // The page hidden (home, another app): a recording stops and the sheet closes.
  pageLifetimes: {
    hide(this: RecorderSelf) {
      if (this.data.show) this.close();
    },
  },
  methods: {
    reset(this: RecorderSelf) {
      this.recorded = undefined;
      this.setData({ state: "idle", clock: "0:00", maxClock: clock(this.data.max), percent: 0, run: 0, playing: false, hint: `点击开始录音，最短 ${this.data.min} 秒，最长 ${this.data.max} 秒` });
    },
    // Leaving: a recording stops and is dropped, a playback stops.
    quiet(this: RecorderSelf) {
      clearInterval(this.timer);
      if (active === this && this.data.state === "recording") (active = null), recorder().stop(), awake(false);
      this.player?.stop();
      this.setData({ playing: false });
    },
    toggle(this: RecorderSelf) {
      if (this.data.state === "recording") return recorder().stop();
      if (this.data.state === "done") return this.play();
      active = this;
      this.started = Date.now();
      try {
        recorder().start({ duration: this.data.max * 1000, format: "mp3", sampleRate: 44100, numberOfChannels: 1, encodeBitRate: 128000 });
      } catch (e) {
        this.failed((e as Error).message);
        return;
      }
      awake(true);
      buzz();
      // The bar is one CSS transition to the end over max seconds; the
      // clock is set only when its second changes (no redraw every frame).
      this.setData({ state: "recording", percent: 100, run: this.data.max, hint: "录音中，再点一次结束" });
      this.timer = setInterval(() => {
        const now = clock(Math.min(this.data.max, (Date.now() - this.started) / 1000));
        if (now !== this.data.clock) this.setData({ clock: now });
      }, 250) as unknown as number;
    },
    stopped(this: RecorderSelf, res: Recorded) {
      clearInterval(this.timer);
      active = null;
      awake(false);
      buzz();
      const seconds = (res.duration || Date.now() - this.started) / 1000;
      if (seconds < this.data.min) {
        this.reset();
        return this.setData({ hint: `录音太短，至少需要 ${this.data.min} 秒，请重新录` });
      }
      this.recorded = { ...res, duration: seconds };
      this.setData({ state: "done", clock: clock(seconds), run: 0, percent: Math.round((Math.min(seconds, this.data.max) / this.data.max) * 100), hint: "可以先试听，满意就点「使用」" });
    },
    failed(this: RecorderSelf, message: string) {
      clearInterval(this.timer);
      active = null;
      awake(false);
      this.reset();
      if (/privacy agreement|scope is not declared/i.test(message)) {
        this.setData({ hint: "录音功能尚未完成微信隐私配置，请联系管理员" });
        return void wx.showModal({
          title: "录音功能暂不可用",
          content: "当前小程序尚未在微信《用户隐私保护指引》中声明录音用途，请联系管理员完成配置后再试。",
          showCancel: false,
        });
      }
      if (/auth|permission|deny/i.test(message))
        return void wx.showModal({ title: "需要麦克风权限", content: "请在设置中允许使用麦克风后再录音", confirmText: "去设置", success: (r) => r.confirm && wx.openSetting({}) });
      this.setData({ hint: "录音没有成功，请重试" });
    },
    play(this: RecorderSelf) {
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
    redo(this: RecorderSelf) {
      this.player?.stop();
      this.reset();
    },
    use(this: RecorderSelf) {
      if (!this.recorded) return; // a second tap: already on its way
      this.player?.stop();
      const { tempFilePath: path, duration, fileSize: size } = this.recorded;
      this.recorded = undefined;
      this.triggerEvent("done", { path, duration, size });
    },
    close(this: RecorderSelf) {
      this.quiet();
      this.triggerEvent("close");
    },
  },
});
