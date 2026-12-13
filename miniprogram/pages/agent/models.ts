import { loadConfig } from "../../utils/config-cache";
import { audioLimit } from "./audio";
import { patch } from "./patch";
import { request } from "../../services/request";
import { points } from "../../services/business";
import { hasSession, sessionToken } from "../../utils/api";
import type { Config } from "../../services/types";
import { CHAT_CHOICE, DEFAULT_CHAT, preferredChat } from "../../services/chat-model";

// Which chat model the Agent talks to (DeepSeek / 豆包 / relay chat models),
// remembered across visits, and what one turn costs on it.
// sees: reads pictures; rec: the recommended default; desc: one line for the picker.
// watches: no chat model takes videos itself any more; the server has 视频理解 watch each video once.
// limit: the most characters one message may have (模型管理 → 提示词字数上限).
export type ChatModel = { id: string; name: string; sees: boolean; watches: boolean; key?: string; icon: string; desc: string; rec: boolean; limit: number };

export const chatModels = (config: Config): ChatModel[] =>
  config.models
    .filter((m) => m.kind === "chat")
    .map((m) => ({ id: m.id, name: m.name, key: m.key, icon: m.icon || "", desc: m.settings?.description || "", rec: m.key === DEFAULT_CHAT, limit: m.settings?.maxPromptChars || 500, sees: (m.referenceTypes || []).includes("image"), watches: (m.referenceTypes || []).includes("video") }));

type Quote = { units: number; billingEnabled: boolean; perToken?: boolean };
type Page = {
  data: { models: ChatModel[]; model: string; modelPrices: Record<string, string>; session?: { id: string } | null;
    attached: { id: string }[]; prompt: string; priceHint: string };
  destroyed: boolean;
  chatCeiling?: number;
  quoteRun?: number;
  priceTimer?: number;
  setData(data: Record<string, unknown>): void;
};

// Quote the real attachment IDs and character count without transmitting
// draft text. Only the explicit send action submits the user's words.
async function estimate(page: Page, model: string) {
  const { session, prompt, attached } = page.data;
  const typed = Array.from(prompt).length;
  const length = typed || (attached.length ? 6 : 1);
  const input = { kind: "chat", model, prompt: "字".repeat(length), resolution: "", ratio: "", duration: 0,
    assets: attached.map((a) => a.id), purpose: "agent", sessionId: session?.id };
  const q = await request<Quote>("/jobs/quote", "POST", input);
  const units = q.billingEnabled ? q.units : 0;
  const text = !units ? "" : q.perToken ? `每轮最多约 ${points(units)} 积分` : `每轮 ${points(units)} 积分`;
  return { units, text };
}

export async function refreshChatPrice(this: Page, delay = 0) {
  if (this.priceTimer) clearTimeout(this.priceTimer);
  const run = this.quoteRun = (this.quoteRun || 0) + 1;
  const { model } = this.data;
  if (!hasSession() || !model || this.destroyed) return;
  if (delay) {
    if (this.data.priceHint !== "核价中…") this.setData({ priceHint: "核价中…" });
    this.priceTimer = setTimeout(() => void refreshChatPrice.call(this), delay);
    return;
  }
  const owner = sessionToken(), project = this.data.session?.id;
  const active = () => !this.destroyed && run === this.quoteRun && this.data.model === model && owner === sessionToken() && this.data.session?.id === project;
  try {
    const quote = await estimate(this, model);
    if (!active()) return;
    this.chatCeiling = quote.units;
    patch(this, { priceHint: quote.text });
  } catch {
    if (!active()) return;
    this.chatCeiling = 0;
    this.setData({ priceHint: "发送前核价" });
  }
}

export const agentModels = {
  refreshChatPrice,
  async loadModels(this: Page, loaded?: () => void) {
    this.chatCeiling = 0;
    const config = await loadConfig();
    const models = chatModels(config);
    if (this.destroyed) return;
    // 音频: only while a video model takes it; 按住说话: while recognition is set up.
    const voiceReady = !!config.voiceInput;
    const current = preferredChat(models);
    const model = current?.id || "";
    patch(this, {
      models, model, current: current || null, sees: !!current?.sees, limit: current?.limit || 20000,
      audio: audioLimit(config.models), voiceReady,
      ...(model && model === this.data.model && hasSession() ? {} : { priceHint: "" }),
    });
    loaded?.();
    if (model) await refreshChatPrice.call(this);
  },
  // The picker sheet: each model with what one turn can cost on it.
  openModels(this: Page) {
    if (this.data.models.length < 2) return;
    this.setData({ modelsOpen: true, modelPrices: {} });
    const owner = sessionToken(), run = this.quoteRun;
    for (const m of this.data.models) {
      if (owner) void estimate(this,m.id).then(({text}) => {
        if (!this.destroyed && run === this.quoteRun && owner === sessionToken() && text) this.setData({ modelPrices: { ...this.data.modelPrices, [m.id]: text } });
      }).catch(() => undefined);
    }
  },
  closeModels(this: Page) {
    this.setData({ modelsOpen: false });
  },
  async pickModel(this: Page, e: WechatMiniprogram.TouchEvent) {
    const model = e.currentTarget.dataset.id as string;
    this.setData({ modelsOpen: false });
    if (model === this.data.model) return;
    wx.setStorageSync(CHAT_CHOICE, model);
    const current = this.data.models.find((m) => m.id === model);
    this.setData({ model, current, priceHint: "", sees: !!current?.sees, limit: current?.limit || 500 });
    this.chatCeiling = 0;
    await refreshChatPrice.call(this);
  },
};
