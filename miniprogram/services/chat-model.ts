import type { Config, Model } from "./types";
import { loadConfig } from "../utils/config-cache";
// Through utils/api, like loadConfig, so both see the same request.
import { request, login, SessionExpiredError } from "../utils/api";

// The chat model the Agent and AI写剧本 talk to: the user's choice, else
// DeepSeek Flash (fast, cheap, reads pictures), else the first one listed.
export const DEFAULT_CHAT = "deepseek:deepseek-flash";
export const CHAT_CHOICE = "agent-model";

const family = (m: Model) => m.key?.startsWith("ark:") ? "豆包" : m.key?.startsWith("deepseek:") ? "DeepSeek" : "其他";

// Preserve operator names. A provider-only name needs a version when
// another model of that provider is offered. Never expose an endpoint ID.
export function chatItems(list: Model[]) {
  return list.map(m => {
    const group = family(m);
    const peers = list.filter(x => family(x) === group);
    let label = m.name?.startsWith("豆包 ep-") ? group : m.name || group;
    if (peers.length > 1 && group !== "其他") {
      const id = m.key!.split(":")[1];
      if (label === group || label === group + " " + id || peers.some(x => x.id !== m.id && x.name === label)) {
        const version = id.startsWith("ep-") ? "" : id.replace(/^(deepseek|doubao)-/i, "")
          .replace(/(\d)-(\d)(?=-|$)/g, "$1.$2").replace(/-/g, " ").replace(/\b[a-z]/g, c => c.toUpperCase());
        label = group + " " + (version || ("模型 " + (peers.map(p => p.id).sort().indexOf(m.id) + 1)));
      }
    }
    return {
      id: m.id, key: m.key, name: m.name, label, group, iconURL: m.icon || "",
      description: m.settings?.description || "", rec: m.key === DEFAULT_CHAT,
      limit: m.settings?.maxPromptChars || 500,
      sees: !!m.referenceTypes?.includes("image"), watches: !!m.referenceTypes?.includes("video"),
    };
  });
}

export function preferredChat<T extends { id: string; key?: string }>(models: T[], saved = wx.getStorageSync(CHAT_CHOICE) as string): T | undefined {
  return models.find((m) => m.id === saved) || models.find((m) => m.key === DEFAULT_CHAT) || models[0];
}

// The model to send with (id: the one picked on the page). No chat model
// usually means a login the server no longer knows (it lists models only to
// signed-in users): check it, sign in again if needed, then read afresh.
export async function chatModel(id?: string): Promise<Model> {
  const pick = (c: Config) => {
    const list = c.models.filter(m => m.kind === "chat");
    if (id && list.length && !list.some(m => m.id === id)) throw new Error("对话模型已下架，请重新选择");
    return preferredChat(list, id || undefined);
  };
  const found = pick(await loadConfig());
  if (found) return found;
  try {
    await request("/me/identity");
  } catch (e) {
    if (!(e instanceof SessionExpiredError)) throw e;
    await login();
  }
  const fresh = pick(await loadConfig(true));
  if (!fresh) throw new Error("创作助手暂未开放，请稍后再试");
  return fresh;
}
