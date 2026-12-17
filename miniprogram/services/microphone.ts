import { inApp, openPermissionSettings } from "./platform";
// The microphone is one for the whole mini-program (wx.getRecorderManager):
// whoever records holds it and gets its stop and error; a call or another
// app's sound ends the recording there, kept so far. Used by the 录音 sheet
// (components/audio-recorder) and 语音输入 (components/voice-input).
//
// WeChat's recorder is slow to start and stop: a stop asked before it has
// started is kept until it starts, and the stop of a recording given up
// (dropped) is swallowed, not handed to the next one; a new one waits until
// the old one has stopped (record throws "录音还在结束"). Should WeChat
// never answer a start or a stop (some phones, an interruption), the
// microphone is taken back after a few seconds instead of staying stuck.
export type Recorded = { tempFilePath: string; duration: number; fileSize: number };
export type Listener = {
  stopped(res: Recorded): void;
  failed(message: string): void;
  frame?(res: WechatMiniprogram.OnFrameRecordedListenerResult): void;
};

let holder: Listener | null = null;
let errorsTo: Listener | null = null; // a dropped one still hears why it failed (no permission)
let phase: "idle" | "starting" | "live" | "stopping" = "idle";
let since = 0; // when the phase last changed (a start or stop asked)
const STUCK_MS = 3000;
let stopWhenStarted = false;
let wired = false;
let announcesStart = false; // the recorder says when it has started (onStart)
let lastFrame = false;
let pendingStop: Recorded | undefined;
let frameTimer: ReturnType<typeof setTimeout>;

function release() {
  clearTimeout(frameTimer);
  pendingStop = undefined;
  stopWhenStarted = lastFrame = false;
  phase = "idle";
  holder = errorsTo = null;
}

function finishRecording(res: Recorded) {
  const who = holder;
  release();
  who?.stopped(res);
}

function stopRecorder(r: WechatMiniprogram.RecorderManager) {
  phase = "stopping";
  since = Date.now();
  try {
    r.stop();
  } catch (e) {
    const who = holder;
    release();
    who?.failed((e as Error).message || "");
  }
}

export function microphone() {
  const r = wx.getRecorderManager();
  if (!wired) {
    wired = true;
    announcesStart = typeof r.onStart === "function";
    r.onStart?.(() => {
      if (phase !== "starting") return; // taken back meanwhile
      phase = "live";
      if (stopWhenStarted) {
        stopWhenStarted = false;
        stopRecorder(r);
      }
    });
    r.onStop((res) => {
      if (phase === "idle" || pendingStop) return;
      const file = res as unknown as Recorded;
      if (!holder?.frame || lastFrame) return finishRecording(file);
      // On some recorders the trailing frame is delivered around onStop.
      phase = "stopping";
      since = Date.now();
      pendingStop = file;
      frameTimer = setTimeout(() => {
        if (pendingStop === file) finishRecording(file);
      }, 250);
    });
    r.onError((e) => {
      const who = holder || errorsTo;
      release();
      who?.failed(e.errMsg || "");
    });
    r.onInterruptionBegin(() => holder && stop(holder));
    r.onFrameRecorded?.((res) => {
      if (phase === "idle" || !holder?.frame) return;
      lastFrame = lastFrame || res.isLastFrame; // no ||= (older WeChat base libraries)
      holder.frame(res);
      if (lastFrame && pendingStop) finishRecording(pendingStop);
    });
  }
  return r;
}

// Starts recording for who; throws while another is still stopping.
export function record(who: Listener, options: WechatMiniprogram.RecorderManagerStartOption) {
  const r = microphone();
  if (holder && holder !== who) stop(holder, true);
  // Waiting on WeChat for long (a start or stop never answered): taken back.
  if (phase !== "idle" && (phase !== "live" || !holder) && Date.now() - since > STUCK_MS) {
    release();
  }
  if (phase !== "idle") throw new Error("录音还在结束，请稍后再试");
  holder = errorsTo = who;
  phase = announcesStart ? "starting" : "live";
  since = Date.now();
  try {
    r.start(options);
  } catch (e) {
    release(); // never started: nothing to deliver
    throw e;
  }
}

export const holds = (who: Listener) => holder === who;

// Stops who's recording; drop: its stop is not delivered (left or cancelled).
export function stop(who: Listener, drop = false) {
  if (holder !== who) return;
  if (drop) holder = null;
  if (phase === "starting") {
    stopWhenStarted = true;
  } else if (phase === "live") {
    stopRecorder(microphone());
  }
}

// Why recording failed, said the same everywhere: the privacy guide not
// declaring 录音 (the admin's to fix), the permission refused (settings).
export function microphoneFailed(message: string) {
  if (!inApp() && /privacy agreement|scope is not declared/i.test(message)) {
    wx.showModal({ title: "录音功能暂不可用", content: "当前小程序尚未在微信《用户隐私保护指引》中声明录音用途，请联系管理员完成配置后再试。", showCancel: false });
    return "privacy";
  }
  if (/auth|permission|deny/i.test(message)) {
    granted = false;
    wx.showModal({ title: "需要麦克风权限", content: "请在设置中允许使用麦克风后再录音", confirmText: "去设置", success: (r) => r.confirm && openPermissionSettings() });
    return "permission";
  }
  return "";
}

// 按住说话 asks for the microphone before a press records (WeChat's dialog
// would take the finger off the bar): "yes" it may record, "now" just
// allowed (the next press records), "no" refused (said).
let granted = false;
export function primeMicrophone() {
  if (granted || inApp()) return; // the app: the recorder asks Android itself
  wx.getSetting?.({
    success: (s) => {
      if (s.authSetting["scope.record"]) granted = true;
    },
  });
}
export const microphoneGranted = () => granted;
export function microphoneAllowed(): Promise<"yes" | "now" | "no"> {
  // The app has no WeChat scope.record: the recorder asks Android's own
  // permission when it starts (its refusal comes back as a recorder error).
  if (granted || inApp()) return Promise.resolve("yes");
  return new Promise((resolve) => {
    wx.getSetting({
      success: (s) => {
        if (s.authSetting["scope.record"]) return (granted = true), resolve("yes");
        wx.authorize({
          scope: "scope.record",
          success: () => ((granted = true), resolve("now")),
          fail: (e) => (microphoneFailed(e.errMsg || "authorize:fail auth deny"), resolve("no")),
        });
      },
      fail: () => resolve("yes"), // not known: the recorder asks itself
    });
  });
}
