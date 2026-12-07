import { API_BASE } from "../config";
import { login, sessionToken, storedToken, forgetDeletedAccount, clearSession } from "./session";
import {
  AuthCancelledError,
  SessionExpiredError,
  RequestError,
  sessionEnded,
} from "./errors";
import { media } from "./media";
import type { Row, Asset, ResponseMeta } from "./types";
import { requestPurpose } from "./login-context";
import { activationRedirect } from "./access";
import { trialDebug } from "./trial-debug";
import { clientCapabilityHeaders } from "./client-capabilities";
import { sessionReplaced } from "./session-notice";
function accountFailure(meta: ResponseMeta, status: number) {
  if (status !== 403 || !["ACCOUNT_DELETED", "ACCOUNT_DISABLED"].includes(meta?.code || "")) return;
  if (meta.code === "ACCOUNT_DELETED") forgetDeletedAccount();
  activationRedirect();
  return new RequestError(status, meta.error || "账号不可用，请重新确认账号状态", meta.code);
}

export function request<T>(
  path: string,
  method: "GET" | "POST" | "PUT" | "DELETE" = "GET",
  data?: unknown,
  key?: string,
  auth = true,
  expectedToken?: string,
): Promise<T> {
  return (
    auth ? login(requestPurpose(path, method, data)) : Promise.resolve()
  ).then(
    () =>
      trialDebug(() => new Promise<T>((resolve, reject) => {
        const sentToken = sessionToken();
        const storedAtSend = storedToken();
        if (expectedToken !== undefined && sentToken !== expectedToken) {
          reject(new AuthCancelledError());
          return;
        }
        if (auth && !sentToken) {
          reject(
            storedToken()
              ? new SessionExpiredError()
              : new AuthCancelledError(),
          );
          return;
        }
        wx.request({
          url: API_BASE + "/api" + path,
          method,
          data: data as object,
          header: {
            "Content-Type": "application/json",
            ...clientCapabilityHeaders,
            ...(sentToken ? { Authorization: "Bearer " + sentToken } : {}),
            ...(key ? { "Idempotency-Key": key } : {}),
          },
          // Large video operations may first fetch the original file.
          timeout: path.endsWith("/reference-clip") || path === "/jobs/quote" ? 180000 : path.startsWith("/hot/") ? 45000 : 20000,
          success(res) {
            const meta = res.data as ResponseMeta;
            if (storedToken() !== storedAtSend) {
              reject(new AuthCancelledError());
              return;
            }
            const blocked = accountFailure(meta, res.statusCode);
            if (blocked) { reject(blocked); return; }
            if (auth && res.statusCode === 401) {
              if (meta?.code === "SESSION_REPLACED" && sentToken) sessionReplaced(sentToken, meta.error);
              if (storedToken() === sentToken) clearSession();
              if (wx.getStorageSync("activation-required"))
                activationRedirect();
              reject(sessionEnded(meta));
              return;
            }
            if (
              auth &&
              res.statusCode === 403 &&
              meta?.code === "ACTIVATION_REQUIRED" &&
              !meta.access?.canBrowse
            ) {
              activationRedirect();
              reject(new AuthCancelledError());
              return;
            }
            if (
              auth &&
              res.statusCode === 401 &&
              !sentToken &&
              wx.getStorageSync("activation-required")
            ) {
              activationRedirect();
              reject(new AuthCancelledError());
              return;
            }
            if (res.statusCode >= 400) {
              reject(
                new RequestError(res.statusCode, meta?.error || "请求失败"),
              );
              return;
            }
            if (
              path === "/config" &&
              typeof meta?.activationRequired === "boolean"
            )
              wx.setStorageSync("activation-required", meta.activationRequired);
            resolve(res.data as T);
          },
          fail() {
            reject(new Error("连接失败，请检查网络后重试"));
          },
        });
      })),
  );
}
// onProgress (0–100) is for large files such as videos; they also get twenty
// minutes instead of ninety seconds (the server allows the same for a 500 MB
// video).
export function upload(
  path: string,
  avatar = false,
  expectedToken?: string,
  onProgress?: (percent: number) => void,
): Promise<Row<Asset>> {
  return login(avatar ? "profile" : "upload").then(
    () =>
      trialDebug(() => new Promise<Row<Asset>>((resolve, reject) => {
        const sentToken = sessionToken();
        if (expectedToken !== undefined && sentToken !== expectedToken) {
          reject(new AuthCancelledError());
          return;
        }
        if (!sentToken) {
          reject(
            storedToken()
              ? new SessionExpiredError()
              : new AuthCancelledError(),
          );
          return;
        }
        const task = wx.uploadFile({
          url: API_BASE + "/api/assets" + (avatar ? "?purpose=avatar" : ""),
          filePath: path,
          name: "file",
          header: { ...clientCapabilityHeaders, Authorization: "Bearer " + sentToken },
          timeout: onProgress ? 1200000 : 90000,
          success(r) {
            try {
              if (storedToken() !== sentToken) throw new AuthCancelledError();
              if (r.statusCode === 401) {
                if (storedToken() === sentToken) clearSession();
                let meta: ResponseMeta | undefined;
                try { meta = JSON.parse(r.data); } catch { meta = undefined; }
                if (meta?.code === "SESSION_REPLACED") sessionReplaced(sentToken, meta.error);
                throw sessionEnded(meta);
              }
              const d = JSON.parse(r.data);
              const blocked = accountFailure(d, r.statusCode);
              if (blocked) throw blocked;
              if (
                r.statusCode === 403 &&
                d.code === "ACTIVATION_REQUIRED" &&
                !d.access?.canBrowse
              ) {
                activationRedirect();
                throw new AuthCancelledError();
              }
              if (r.statusCode >= 400)
                throw new RequestError(r.statusCode, d.error || "上传失败");
              d.data.url = media(d.data.url);
              resolve(d);
            } catch (e) {
              reject(e);
            }
          },
          fail() {
            reject(new Error("上传失败，请检查网络"));
          },
        });
        if (onProgress) task?.onProgressUpdate?.((p) => onProgress(p.progress));
      })),
  );
}
