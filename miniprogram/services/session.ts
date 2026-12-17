import { API_BASE } from "../config";
import { publicRequest } from "./transport";
import { uid } from "./ids";
import {
  AuthCancelledError,
  SessionExpiredError,
  errorMessage,
} from "./errors";
import type { LoginPurpose } from "./login-context";
import { clientSource, inApp } from "./platform";
import type { Session, LoginResponse, PendingLogin, LoginExchange } from "./session-types";
let pendingLogin: PendingLogin | undefined;
let exchange: LoginExchange | undefined;
let authGeneration = 0;
export const loginPending = () => !!pendingLogin;
function storedSession() {
  return wx.getStorageSync("douboSession") as Session | undefined;
}
export function storedToken() {
  return storedSession()?.token || "";
}
export function sessionToken() {
  const s = storedSession();
  return s && s.expiresAt > Date.now() ? s.token : "";
}
export function hasSession() {
  return !!sessionToken();
}
export function sessionUserId() {
  return storedSession()?.userId || "";
}
export function clearSession() {
  authGeneration++;
  wx.removeStorageSync("douboSession");
  wx.removeStorageSync("token");
  wx.removeStorageSync("analytics-consent");
}
export function completeLogin() {
  const p = pendingLogin;
  pendingLogin = undefined;
  if (hasSession()) p?.resolve();
  else p?.reject(new SessionExpiredError());
}
export function cancelLogin() {
  authGeneration++;
  const p = pendingLogin;
  pendingLogin = undefined;
  p?.reject(new AuthCancelledError());
}
export function captureLoginFlow() {
  const flow = pendingLogin;
  const generation = authGeneration;
  const current = () => pendingLogin === flow && authGeneration === generation;
  return {
    complete() {
      if (current()) completeLogin();
    },
    cancel() {
      if (current()) cancelLogin();
    },
  };
}
export function login(purpose: LoginPurpose = "default"): Promise<void> {
  if (hasSession()) return Promise.resolve();
  if (pendingLogin) return pendingLogin.promise;
  let resolve!: () => void, reject!: (e: Error) => void;
  const promise = new Promise<void>((yes, no) => {
    resolve = yes;
    reject = no;
  });
  const flow = { promise, resolve, reject };
  pendingLogin = flow;
  wx.navigateTo({
    url:
      "/pages/login/index" +
      (purpose === "default" ? "" : "?purpose=" + purpose),
    fail() {
      if (pendingLogin === flow) cancelLogin();
    },
  });
  return promise;
}
// "使用其他手机号": the SMS code for another phone's account; 密码登录: the
// password the account set in 设置.
export type SmsLogin = { phone: string; code: string; challenge: string };
export type PasswordLogin = { phone: string; password: string };
export function sendPhoneCode(phone: string) {
  return publicRequest<{ challenge: string; resendIn: number }>("/auth/phone/code", "POST", { phone, source: clientSource() });
}
export async function signIn(mode: "wechat" | "demo" | "phone" | "password" = "wechat", phoneCode?: string, sms?: SmsLogin | PasswordLogin) {
  const generation = authGeneration;
  if (exchange?.generation === generation) {
    if (exchange.mode !== mode || exchange.phoneCode !== phoneCode) throw new Error("请等待当前登录完成");
    return exchange.promise;
  }
  const attempt = { generation, mode, phoneCode, promise: Promise.resolve() };
  attempt.promise = (async () => {
    let body: object;
    let endpoint = "/auth/wechat";
    if (mode === "phone" || mode === "password") {
      // The WeChat code lets the session pay with WeChat; login works without
      // it (the Android app has no mini-program login).
      const wechat = inApp() ? undefined : await wx.login({ timeout: 10000 }).catch(() => undefined);
      if (generation !== authGeneration) throw new AuthCancelledError();
      body = { ...sms, source: clientSource(), ...(wechat?.code ? { wechatCode: wechat.code } : {}) };
      endpoint = mode === "phone" ? "/auth/phone/login" : "/auth/password/login";
    } else if (mode === "wechat") {
      if (inApp()) throw new Error("App 内请使用手机验证码或密码登录");
      let result: WechatMiniprogram.LoginSuccessCallbackResult;
      try {
        result = await wx.login({ timeout: 10000 });
      } catch (e) {
        if (generation !== authGeneration) throw new AuthCancelledError();
        throw new Error(
          "微信登录失败：" + errorMessage(e, "未能获取登录凭证，请重试"),
        );
      }
      if (generation !== authGeneration) throw new AuthCancelledError();
      if (!result?.code) throw new Error("未能获取微信登录凭证，请重试");
      body = { code: result.code, ...(phoneCode ? { phoneCode } : {}) };
    } else {
      let id = wx.getStorageSync("demoId");
      if (!id) {
        id = uid();
        wx.setStorageSync("demoId", id);
      }
      body = { demoId: id };
      endpoint = "/auth/login";
    }
    const result = await publicRequest<LoginResponse>(endpoint, "POST", body).catch(e => {
      if (generation !== authGeneration) throw new AuthCancelledError();
      throw e;
    });
    if (
      !result ||
      typeof result.token !== "string" ||
      !result.token ||
      typeof result.userId !== "string" ||
      !result.userId ||
      !Number.isFinite(result.expiresIn) ||
      result.expiresIn <= 30 ||
      result.provider !== mode
    ) {
      throw new Error("登录响应异常，请重试");
    }
    if (generation !== authGeneration) throw new AuthCancelledError();
    wx.setStorageSync("activation-required", !!result.activationRequired);
    wx.removeStorageSync("account-deleted");
    wx.setStorageSync("douboSession", {
      token: result.token,
      userId: result.userId,
      provider: result.provider,
      expiresAt: Date.now() + result.expiresIn * 1000 - 30000,
    });
    wx.removeStorageSync("token");
  })();
  exchange = attempt;
  try {
    await attempt.promise;
  } finally {
    if (exchange === attempt) exchange = undefined;
  }
}
export async function logout() {
  // Revocation must complete before clearing local credentials; do not silently
  // leave a live server session behind when the network is unavailable.
  const old = storedSession();
  if (old?.token) {
    await new Promise<void>((resolve, reject) =>
      wx.request({
        url: API_BASE + "/api/auth/logout",
        method: "POST",
        data: {},
        header: { Authorization: "Bearer " + old.token },
        timeout: 20000,
        success(r) {
          if (
            r.statusCode === 401 ||
            (r.statusCode >= 200 && r.statusCode < 300)
          ) {
            resolve();
            return;
          }
          reject(
            new Error(
              (r.data as { error?: string })?.error || "退出失败，请重试",
            ),
          );
        },
        fail() {
          reject(new Error("连接失败，请检查网络后重新退出"));
        },
      }),
    );
    const current = storedSession()?.token;
    if (current && current !== old.token)
      throw new Error("登录状态已更新，请重新退出");
  }
  clearLocalAccount();
}

export function forgetDeletedAccount() {
  clearLocalAccount();
  wx.setStorageSync("account-deleted", true);
}

const keptOnLogout = new Set(["pending-payments", "pending-recharge"]);

function clearLocalAccount() {
  clearSession();
  cancelLogin();
  for (const key of ["edit-draft", "mix-draft", "mix-add-asset", "mix-source-text", "remake-source"]) {
    wx.removeStorageSync(key);
  }
  for (const key of wx.getStorageInfoSync?.().keys || []) {
    // Last-seen page data (profile, works, tasks) and the cached config.
    // Payment records stay: they are kept per user (payment-status.ts) and are
    // what stops a second purchase while one is still being confirmed.
    if (keptOnLogout.has(key)) continue;
    if (key.startsWith("pending-") || key.startsWith("retry-") || key.startsWith("view-cache:") || key === "config-cache")
      wx.removeStorageSync(key);
  }
}
