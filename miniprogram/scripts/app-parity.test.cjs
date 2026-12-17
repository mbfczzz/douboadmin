const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { harness } = require("./harness.cjs");

// The Android app (微信多端应用) runs the mini-program's own pages. Every page
// and component is driven twice — as the mini-program and as the app — with the
// same server answers, then every handler its WXML binds is fired. What each
// run asks the server, where it goes, what it says and the state it ends in
// must match; only the documented WeChat-only replacements may differ
// (ALLOWED, docs/android-app.md).

const FIXED = Date.UTC(2026, 11, 17, 2, 0, 0);
class FixedDate extends Date {
  constructor(...a) { a.length ? super(...a) : super(FIXED); }
  static now() { return FIXED; }
}

// Data the app is meant to set differently (WeChat-only ways in, hidden in the app).
// codeMode: the app opens activation on the invite code (its scanner may not read a mini-program code).
const APP_KEYS = new Set(["app", "wechatReady", "phoneReady", "smsOpen", "allowed", "codeMode"]);
// WeChat APIs the app replaces (docs/android-app.md); their calls are not compared.
const APP_APIS = /^wx\.(login|chooseMessageFile|miniapp\.chooseFile|previewMedia|openPrivacyContract|requestSubscribeMessage|getAppBaseInfo)$/;
// Handlers bound only to what the app hides (WeChat-only ways): fired in
// neither run here; android-app.test.cjs covers the app's own.
const HIDDEN_IN_APP = {
  "pages/login/index": ["wechat", "phoneLogin", "closeSms", "privacy", "demo"],
  "pages/activate/index": ["login", "phoneLogin", "privacy", "phoneEntry"],
  "pages/preferences/index": ["subscribe", "privacy"],
  "pages/library/index": ["officialPrivacy"],
  "pages/profile/index": ["chooseAvatar", "pickAvatar"],
  "pages/orders/index": ["pay", "repurchase"],
  "pages/wallet/index": ["pay"],
};
// The app's words for where a file comes from (services/platform wording):
// read back as the mini-program's, so only the words differ.
const WORDING = [["手机里的 MP3、WAV 转文字", "聊天里的 MP3、WAV 转文字"], ["手机文件提取", "微信文件提取"], ["手机里的图片、视频转文字", "聊天里的图片、视频转文字"],
  ["MP3 或 WAV，从手机文件中选择", "MP3 或 WAV，从微信聊天中选择"], ["手机文件", "聊天文件"], ["手机里存的", "微信里收到的"], ["暂只支持的", "暂只支持聊天里的"]];
// What the Android app cannot do (多端应用 API 支持表): never called in its run.
const UNSUPPORTED_IN_APP = /^wx\.(login|chooseMessageFile|requestSubscribeMessage|requestPayment|requestVirtualPayment|openPrivacyContract|navigateToMiniProgram|exitMiniProgram|shareVideoMessage|shareFileMessage|openVideoEditor|authorize|getPhoneNumber)$/;
// Request fields the app sends as itself.
const APP_FIELDS = new Set(["source", "wechatCode"]);

const SYNC = {
  getSystemInfoSync: () => ({ platform: "android", windowWidth: 390, windowHeight: 844, statusBarHeight: 24, screenHeight: 844, SDKVersion: "3.6.0" }),
  getDeviceInfo: () => ({ platform: "android", model: "test" }),
  getAccountInfoSync: () => ({ miniProgram: { envVersion: "release", appId: "wx-test" } }),
  getStorageInfoSync: () => ({ keys: [], currentSize: 0, limitSize: 10240 }),
  canIUse: () => true,
  nextTick: (f) => setTimeout(f, 0),
  createSelectorQuery: () => {
    const q = { in: () => q, select: () => q, selectAll: () => q, selectViewport: () => q, boundingClientRect: () => q, scrollOffset: () => q, fields: () => q, node: () => q, exec: (f) => f && f([]) };
    return q;
  },
  getFileSystemManager: () => ({ readFile: (o) => o.fail?.({ errMsg: "readFile:fail" }), readFileSync: () => "", getFileInfo: (o) => o.fail?.({ errMsg: "fail" }), access: (o) => o.fail?.({ errMsg: "fail" }) }),
  getRecorderManager: () => ({ start() {}, stop() {}, pause() {}, resume() {}, onStart() {}, onStop() {}, onError() {}, onFrameRecorded() {}, onInterruptionBegin() {}, onInterruptionEnd() {} }),
  createInnerAudioContext: () => ({ play() {}, pause() {}, stop() {}, destroy() {}, onPlay() {}, onEnded() {}, onError() {}, onTimeUpdate() {}, onCanplay() {}, offTimeUpdate() {} }),
  connectSocket: () => ({ onOpen() {}, onMessage() {}, onClose() {}, onError() {}, send() {}, close() {} }),
  getUpdateManager: () => ({ onCheckForUpdate() {}, onUpdateReady() {}, onUpdateFailed() {}, applyUpdate() {} }),
  getMenuButtonBoundingClientRect: () => ({ left: 294, top: 30, height: 32, width: 87, right: 381, bottom: 62 }),
  getWindowInfo: () => ({ windowWidth: 390, windowHeight: 844, screenHeight: 844, statusBarHeight: 24, safeArea: { bottom: 810 } }),
};

const CONFIG = {
  models: [
    { id: "img", name: "图片", kind: "image", key: "relay:img", modes: ["t2i", "i2i"], resolutions: ["1K"], ratios: ["1:1"], qualities: [], referenceTypes: ["image"], settings: {} },
    { id: "vid", name: "视频", kind: "video", key: "relay:vid", modes: ["t2v", "omni_ref"], resolutions: ["720p"], ratios: ["9:16"], durations: [5], referenceTypes: ["image", "video"], settings: {} },
    { id: "chat", name: "DeepSeek", kind: "chat", key: "deepseek:deepseek-chat", referenceTypes: ["image"] },
  ],
  categories: ["推荐"], uiArt: {}, wechatLogin: true, wechatPhoneLogin: true, demoLogin: false, relayConfigured: true,
  activationRequired: false, storage: "mysql", mixAvailable: false, demo: false, voiceInput: true, extractAudio: true,
};

// One answer per path, the same for both runs.
function answer(url, method) {
  const p = url.replace(/^https?:\/\/[^/]+/, "").replace(/\?.*$/, "");
  if (p === "/api/config") return CONFIG;
  if (/\/api\/auth\//.test(p)) return { token: "opaque-token", userId: "u1", expiresIn: 86400, provider: "phone", isNewUser: false, challenge: "c".repeat(32), resendIn: 60 };
  if (p === "/api/mix/config") return { enabled: false, message: "AI混剪暂未开放", styles: [], voiceModels: [] };
  // A list with one row, so list pages render and their row actions run.
  const row = { id: "r1", version: 1, createdAt: "2026-12-17T00:00:00Z", data: { title: "示例", name: "示例", type: "image/jpeg", url: "/media/a.jpg", cover: "/media/a.jpg", status: "succeeded", kind: "image" } };
  if (method === "GET") return { items: [row], total: 1, page: 1, size: 20 };
  return {};
}

// A handler fired with a bare event can fail later in its own async work
// (the same in both runs): kept in the log being written, not a test failure.
let current;
process.on("unhandledRejection", (e) => current?.push("late:" + (e?.message || e?.errMsg || e)));

// PARITY_LIVE="5198,5199": each run talks to its own fresh local API (the
// mini-program to the first, the app to the second), signed in for real as a
// demo account, so the pages see the server's own answers.
const LIVE = (process.env.PARITY_LIVE || "").split(",").filter(Boolean);
let inflight = 0; // live requests still on their way (each step waits for them)
// A fresh sign-in for every run: a page that signs out (退出登录 is tapped
// too) must not leave a dead session to the pages after it.
async function liveSession(port) {
  const r = await fetch(`http://127.0.0.1:${port}/api/auth/login`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ demoId: "parity-demo-0001" }) });
  const d = await r.json();
  return { token: d.token, userId: d.userId, expiresAt: FIXED + 86400000, provider: d.provider };
}

async function run(asApp, drive, signedIn = false) {
  const port = LIVE.length ? LIVE[asApp ? 1 : 0] : "";
  const h = harness({ Date: FixedDate });
  const log = [];
  const say = (...a) => log.push(a.map((x) => (typeof x === "string" ? clean(x) : JSON.stringify(clean(x)))).join(" "));
  const stub = (name) => (o = {}) => {
    say("wx." + name, typeof o === "object" ? o.url || o.title || o.content || o.itemList || "" : "");
    o?.fail?.({ errMsg: name + ":fail cancel" });
    o?.complete?.();
    return { then: (_, no) => (no ? no({ errMsg: name + ":fail cancel" }) : undefined), catch: (no) => no({ errMsg: name + ":fail cancel" }) };
  };
  const src = fs.readFileSync(__filename, "utf8");
  for (const name of new Set(scanApis())) if (!(name in h.wx) || ["navigateTo", "showToast", "showModal", "login"].includes(name)) h.wx[name] = stub(name);
  Object.assign(h.wx, SYNC);
  h.wx.getStorageSync = (k) => h.storage.get(k);
  h.wx.setStorageSync = (k, v) => h.storage.set(k, v);
  h.wx.removeStorageSync = (k) => h.storage.delete(k);
  h.wx.request = (o) => {
    say("request", (o.method || "GET") + " " + o.url.replace(/^https?:\/\/[^/]+/, "").replace(/\?.*$/, ""), clean(o.data));
    setTimeout(() => o.success?.({ statusCode: 200, data: answer(o.url, o.method || "GET"), header: {} }), 0);
    return { abort() {} };
  };
  h.wx.uploadFile = (o) => (say("uploadFile", o.url), setTimeout(() => o.fail?.({ errMsg: "uploadFile:fail" }), 0), { abort() {}, onProgressUpdate() {} });
  h.wx.getAppBaseInfo = () => ({ host: { env: asApp ? "SAAASDK" : "WeChat" }, SDKVersion: "3.6.0", theme: "dark" });
  if (asApp) h.wx.miniapp = { chooseFile: stub("miniapp.chooseFile") };
  if (signedIn) h.storage.set("douboSession", port ? await liveSession(port) : { token: "opaque-token", userId: "u1", expiresAt: FIXED + 86400000, provider: "phone" });
  if (port) {
    h.wx.request = (o) => {
      const p = o.url.replace(/^https?:\/\/[^/]+/, "");
      say("request", (o.method || "GET") + " " + p.replace(/\?.*$/, ""), clean(o.data));
      inflight++;
      fetch(`http://127.0.0.1:${port}${p}`, { method: o.method || "GET", headers: { "Content-Type": "application/json", ...(o.header || {}) }, body: (o.method || "GET") === "GET" ? undefined : JSON.stringify(o.data ?? {}) })
        .then(async (r) => { const t = await r.text(); let data; try { data = JSON.parse(t); } catch { data = t; } o.success?.({ statusCode: r.status, data, header: {} }); })
        .catch((e) => o.fail?.({ errMsg: "request:fail " + e.message }))
        .finally(() => inflight--);
      return { abort() {}, onChunkReceived() {}, offChunkReceived() {} };
    };
  }
  void src;
  current = log;
  await drive(h, log);
  await settle(20);
  current = undefined;
  return log;
}

let apis;
function scanApis() {
  if (apis) return apis;
  apis = new Set();
  const walk = (d) => {
    for (const e of fs.readdirSync(d, { withFileTypes: true })) {
      if (["node_modules", "miniprogram_npm", "scripts", "typings"].includes(e.name)) continue;
      const p = path.join(d, e.name);
      if (e.isDirectory()) walk(p);
      else if (p.endsWith(".ts")) for (const m of fs.readFileSync(p, "utf8").matchAll(/\bwx\.([a-zA-Z]+)\b/g)) apis.add(m[1]);
    }
  };
  walk(process.cwd());
  return apis;
}

// Random ids and the like are not differences.
function clean(v) {
  return JSON.parse(JSON.stringify(v ?? null, (k, x) => {
    if (APP_FIELDS.has(k) || APP_KEYS.has(k)) return undefined;
    if (typeof x === "string") return WORDING.reduce((t, [app, mp]) => t.split(app).join(mp), x.replace(/[a-z0-9]{6,}-[a-z0-9]{4,}-[a-z0-9]{4,}/g, "<uid>").replace(/\b[0-9a-f]{32}\b/g, "<id>").replace(/\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)/g, "<time>").replace(/opaque-token|[A-Za-z0-9_-]{40,}/g, "<token>"));
    return x;
  }));
}

const settle = async (n = 6) => {
  for (let i = 0; i < n; i++) await new Promise((r) => setTimeout(r, 0));
  // Live: until the server has answered everything asked, and what that set off.
  for (let waited = 0; LIVE.length && waited < 5000; waited += 20) {
    if (!inflight) {
      await new Promise((r) => setTimeout(r, 20));
      if (!inflight) break;
    }
    await new Promise((r) => setTimeout(r, 20));
  }
  for (let i = 0; i < n; i++) await new Promise((r) => setTimeout(r, 0));
};
const within = (p, ms = 400) => Promise.race([Promise.resolve(p).catch((e) => "threw:" + (e?.message || e?.errMsg || e)), new Promise((r) => setTimeout(() => r("pending"), ms))]);

function handlers(wxml) {
  const names = new Set();
  for (const m of wxml.matchAll(/\b(?:bind|catch)(?::)?([a-z-]+)="([a-zA-Z_][a-zA-Z0-9_]*)"/g)) names.add(m[2]);
  return [...names];
}

// A tap's dataset answers "" for any key it is asked (a bare WXML binding).
const dataset = () => new Proxy({}, { get: (o, k) => (typeof k === "string" ? (k in o ? o[k] : "") : undefined) });
const event = (name) => ({ type: name, currentTarget: { dataset: dataset() }, target: { dataset: dataset() }, detail: { value: "", cursor: 0 }, touches: [{ clientX: 0, clientY: 0 }], changedTouches: [{ clientX: 0, clientY: 0 }] });

// "Filled": what a user types or ticks before acting, set where the page
// has such a field (of the same type), so gated actions (发送验证码, 登录,
// 生成, 充值…) really run.
const FILL = {
  legalAgreed: true, agreed: true, smsPhone: "13800000000", phone: "13800000000", smsCode: "123456", code: "123456",
  smsChallenge: "c".repeat(32), password: "Passw0rd!2026", prompt: "海边日落，女孩回头微笑", hasPrompt: true, query: "美食",
  link: "https://v.douyin.com/iAbC/", amount: "10", nickname: "小明", name: "小明", text: "你好", script: "大家好，欢迎光临",
  inviteCode: "ABCD1234", keyword: "美食", title: "示例", content: "示例",
};
function fill(page) {
  const patch = {};
  for (const [k, v] of Object.entries(FILL)) if (k in page.data && typeof page.data[k] === typeof v) patch[k] = v;
  page.setData(patch);
}

async function drivePage(h, log, route, filled = false) {
  const dir = path.dirname(route), file = path.basename(route) + ".ts";
  let page;
  try {
    page = h.page(dir.startsWith("pages/") ? dir.slice(6) : "../" + dir, file);
  } catch (e) {
    log.push("load threw " + e.message);
    return log;
  }
  page.route = route;
  h.pages.splice(0, h.pages.length, page);
  const step = async (label, fn) => {
    log.push("· " + label);
    const r = await within((async () => fn())());
    if (typeof r === "string" && (r === "pending" || r.startsWith("threw:"))) log.push(r);
    await settle();
  };
  await step("onLoad", () => page.onLoad?.({}));
  await step("onShow", () => page.onShow?.());
  await step("onReady", () => page.onReady?.());
  const wxml = fs.existsSync(route + ".wxml") ? fs.readFileSync(route + ".wxml", "utf8") : "";
  const parts = path.join(path.dirname(route), "parts");
  const extra = fs.existsSync(parts) ? fs.readdirSync(parts).filter((f) => f.endsWith(".wxml")).map((f) => fs.readFileSync(path.join(parts, f), "utf8")).join("\n") : "";
  for (const name of handlers(wxml + extra)) {
    if (typeof page[name] !== "function" || (HIDDEN_IN_APP[route] || []).includes(name)) continue;
    if (filled) fill(page);
    await step(name, () => page[name](event(name)));
  }
  await step("onHide", () => page.onHide?.());
  await step("onUnload", () => page.onUnload?.());
  log.push("data " + JSON.stringify(clean(page.data)));
  return log;
}

// The log as compared: the replaced WeChat APIs left out.
// Within one step, what it did is compared in any order (debounced quotes
// and parallel loads settle in either order, in the mini-program too).
const comparable = (log) => {
  const out = [];
  let step = [];
  for (const l of log.filter((x) => !APP_APIS.test(x.split(" ")[0]))) {
    if (l.startsWith("· ")) out.push(...step.sort(), l), (step = []);
    else step.push(l);
  }
  // Requests are compared all together: a debounced one (the Agent's quote)
  // may leave in the next step's time, in either run.
  const all = [...out, ...step.sort()];
  return [...all.filter((l) => !l.startsWith("request ")), ...all.filter((l) => l.startsWith("request ")).sort()];
};

function routes() {
  const app = JSON.parse(fs.readFileSync("app.json", "utf8"));
  const all = [...app.pages];
  for (const s of app.subpackages || app.subPackages || []) for (const p of s.pages) all.push(s.root + "/" + p);
  return all;
}

// PARITY_REPORT=1 prints what each page did (handlers fired, requests, failures).
if (process.env.PARITY_REPORT) {
  test("report", async () => {
    for (const route of routes()) {
      const log = await run(true, (h, l) => drivePage(h, l, route), true);
      const steps = log.filter((l) => l.startsWith("· ")).length - 5;
      const req = log.filter((l) => l.startsWith("request")).length;
      const threw = log.filter((l) => l.startsWith("threw") || l.startsWith("load threw"));
      console.log(route.padEnd(40), "handlers", steps, "requests", req, "threw", threw.length, threw.slice(0, 2).join(" | ").slice(0, 120));
    }
  });
}

for (const route of process.env.PARITY_REPORT ? [] : routes()) {
  for (const [signedIn, filled] of [[false, false], [true, false], [false, true], [true, true]]) {
    test(`app and mini-program behave alike: ${route} (${signedIn ? "signed in" : "signed out"}${filled ? ", filled" : ""})`, async () => {
      const mp = comparable(await run(false, (h, log) => drivePage(h, log, route, filled), signedIn));
      const raw = await run(true, (h, log) => drivePage(h, log, route, filled), signedIn);
      assert.deepEqual(raw.filter((l) => UNSUPPORTED_IN_APP.test(l.split(" ")[0])), [], route + ": the app called what it cannot do");
      const app = comparable(raw);
      assert.deepEqual(app, mp, route + ": the app diverges from the mini-program");
    });
  }
}
