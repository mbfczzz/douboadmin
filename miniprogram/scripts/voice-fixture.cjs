const settle = async () => { for (let i = 0; i < 6; i++) await new Promise(setImmediate); };

function mic(h, granted = true) {
  const m = { started: [], stops: 0 };
  const recorder = {
    onStart: (f) => { m.start = f; },
    onStop: (f) => { m.stop = f; },
    onError: (f) => { m.error = f; },
    onInterruptionBegin: (f) => { m.interrupt = f; },
    onFrameRecorded: (f) => { m.frame = f; },
    start: (o) => m.started.push(o),
    stop: () => m.stops++,
  };
  m.recorder = recorder;
  h.wx.getRecorderManager = () => recorder;
  h.wx.getSetting = (o) => o.success({ authSetting: { "scope.record": granted } });
  return m;
}

function voice(h) {
  const c = h.component("components/voice-input"), words = [], busy = [], modes = [];
  c.setData({ available: true });
  c.triggerEvent = (name, detail) => {
    if (name === "text") words.push(detail.text);
    if (name === "busy") busy.push(detail.busy);
    if (name === "mode") modes.push(detail.active);
  };
  c.lifetimes.attached.call(c);
  return { c, words, busy, modes };
}

function socket(h) {
  const s = { sent: [], closes: 0 };
  h.wx.connectSocket = (o) => {
    s.options = o;
    return {
      onOpen: (f) => { s.open = f; },
      onMessage: (f) => { s.message = f; },
      onError: (f) => { s.error = f; },
      onClose: (f) => { s.closed = f; },
      send: (msg) => { s.sent.push(msg.data); msg.success(); },
      close: () => s.closes++,
    };
  };
  return s;
}

function touch(type, id = 1, y = 200, x = 300, active = ["touchend", "touchcancel"].includes(type) ? [] : [id]) {
  const point = (identifier) => ({ identifier, clientX: x, clientY: y });
  return { type, changedTouches: [point(id)], touches: active.map(point) };
}

const recorded = { duration: 2400, tempFilePath: "voice.mp3" };

module.exports = { settle, mic, voice, socket, touch, recorded };
