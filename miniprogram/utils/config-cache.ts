import { AuthCancelledError, request, sessionToken, sessionUserId } from "./api";
import { rememberModels } from "../services/model-names";
import type { Config } from "../services/types";

// /config is heavy on the server (all models and templates) and many pages
// ask for it. One copy per account is shared: concurrent callers share one
// request, a fresh copy is reused for two minutes, and the last copy is kept
// in storage so a cold start can paint before the network answers.
const FRESH_MS = 2 * 60 * 1000;
// A copy without models is the guest one (signed out, or a login the server
// no longer knows): kept only briefly and never stored, so signing in again
// shows the models at once.
const GUEST_MS = 10 * 1000;
const STORE = "config-cache";
type Entry = { owner: string; at: number; value: Config };
let memory: Entry | undefined;
let currentToken = "";
let revision = 0;
let pending: { token: string; promise: Promise<Config> } | undefined;

export function clearGuestConfig() {
  if (!memory?.value.models?.length) memory = undefined;
  pending = undefined;
  revision++;
}

// The last known config for this account, for first paint only. Pages that
// let the user act on it (create) pass a short age limit.
export function peekConfig(maxAgeMs = Infinity): Config | undefined {
  const owner = sessionUserId();
  if (owner && !sessionToken()) return;
  let entry = memory?.owner === owner && currentToken === sessionToken() ? memory : undefined;
  if (!entry) {
    try {
      const saved = wx.getStorageSync(STORE) as Entry | "";
      if (saved && saved.owner === owner && saved.value) entry = saved;
    } catch {
      // no stored copy
    }
  }
  if (!entry || !Array.isArray(entry.value?.models) || !Number.isFinite(entry.at) || Date.now() - entry.at > maxAgeMs) return undefined;
  rememberModels(entry.value.models);
  return entry.value;
}

export function loadConfig(force = false): Promise<Config> {
  const owner = sessionUserId(), token = sessionToken();
  if (!force && pending?.token === token) return pending.promise;
  if (!force && memory?.owner === owner && currentToken === token &&
    Date.now() - memory.at < (memory.value.models?.length ? FRESH_MS : GUEST_MS)) return Promise.resolve(memory.value);
  const read = ++revision;
  const promise = request<Config>("/config", "GET", undefined, undefined, false, token).then((value) => {
    if (sessionToken() !== token || sessionUserId() !== owner) throw new AuthCancelledError();
    if (read !== revision) {
      if (pending?.token === token) return pending.promise;
      if (memory?.owner === owner && currentToken === token) return memory.value;
      throw new AuthCancelledError();
    }
    currentToken = token;
    rememberModels(value.models);
    memory = { owner, at: Date.now(), value };
    try {
      if (value.models?.length) wx.setStorageSync(STORE, memory);
      else if (owner) wx.removeStorageSync(STORE);
    } catch {
      // storage full: memory copy still serves this session
    }
    return value;
  });
  const attempt = { token, promise };
  pending = attempt;
  const settle = () => {
    if (pending === attempt) pending = undefined;
  };
  promise.then(settle, settle);
  return promise;
}
