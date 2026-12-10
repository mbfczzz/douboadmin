import { API_BASE } from "../config";
import { sessionToken } from "./session";
import { trialDebug } from "./trial-debug";

type Result = { text: string } | { error: string } | "fallback";

// One socket per recording. Frames may arrive while the handshake is pending.
export function openVoiceStream(token: string) {
  let socket: WechatMiniprogram.SocketTask | undefined;
  let open = false, sending = false, ended = false, finishing = false, frames = 0;
  let result: (value: Result) => void;
  const answer = new Promise<Result>((resolve) => { result = resolve; });
  const queue: Array<string | ArrayBuffer> = [];
  let timer: ReturnType<typeof setTimeout>;
  const close = () => {
    try { socket?.close({ code: 1000, fail() {} }); } catch { /* already closed */ }
  };
  const settle = (value: Result) => {
    if (ended) return;
    ended = true;
    clearTimeout(timer);
    queue.length = 0;
    result(value);
    close();
  };
  const disconnected = () => settle("fallback");
  function send() {
    if (!socket || !open || sending || ended || !queue.length) return;
    sending = true;
    try {
      socket.send({
        data: queue.shift()!,
        success() { sending = false; send(); },
        fail: disconnected,
      });
    } catch { disconnected(); }
  }
  timer = setTimeout(() => settle("fallback"), 4000);
  void trialDebug(async () => {
    if (ended) return;
    if (typeof wx.connectSocket !== "function" || sessionToken() !== token) return settle("fallback");
    socket = wx.connectSocket({
      url: API_BASE.replace(/^http/, "ws") + "/api/speech/stream",
      header: { Authorization: "Bearer " + token },
      fail: disconnected,
    });
    if (ended) return close();
    socket.onOpen(() => {
      if (ended) return;
      clearTimeout(timer);
      open = true;
      if (finishing) {
        timer = setTimeout(() => settle({ error: "语音识别超时，请再说一次" }), 12000);
      }
      send();
    });
    socket.onError(disconnected);
    socket.onClose(disconnected);
    socket.onMessage(({ data }) => {
      try {
        const msg = typeof data === "string" ? JSON.parse(data) : null;
        if (typeof msg?.error === "string") settle({ error: msg.error });
        else if (finishing && typeof msg?.text === "string") settle({ text: msg.text });
        else disconnected();
      } catch { disconnected(); }
    });
  }).catch(disconnected);
  return {
    frame(bytes: ArrayBuffer) {
      if (ended || finishing || !bytes.byteLength) return;
      frames++;
      queue.push(bytes);
      send();
    },
    finish() {
      if (!ended && !finishing) {
        if (!frames) settle("fallback");
        else {
          finishing = true;
          if (open) {
            clearTimeout(timer);
            timer = setTimeout(() => settle({ error: "语音识别超时，请再说一次" }), 12000);
          }
          queue.push("finish");
          send();
        }
      }
      return answer;
    },
    cancel() { settle("fallback"); },
  };
}
