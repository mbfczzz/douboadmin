import { resolvePrompt } from "./context-refs";
import { loadConfig } from "../../utils/config-cache";
import { audioLimit } from "./audio";
import { patch } from "./patch";
import { request } from "../../services/request";
import { points } from "../../services/business";
import { hasSession, sessionToken } from "../../utils/api";
import type { Config } from "../../services/types";
import type { ChatPricePage as Page } from "../../services/page-contracts";
import { CHAT_CHOICE, chatItems, preferredChat } from "../../services/chat-model";
import { recastOn } from "../../services/recast";

// Which chat model the Agent talks to (DeepSeek / 豆包 / relay chat models),
// remembered across visits, and what one turn costs on it.
// sees: reads pictures; rec: the recommended default; description: picker text.
// watches: no chat model takes videos itself any more; the server has 视频理解 watch each video once.
// limit: the most characters one message may have (模型管理 → 提示词字数上限).
export type ChatModel = ReturnType<typeof chatItems>[number];

export const chatModels = (config: Config) => chatItems(config.models.filter(m => m.kind === "chat"));

type Quote = { units: number; billingEnabled: boolean; perToken?: boolean };

// Quote the real attachment IDs and character count without transmitting
// draft text. Only the explicit send action submits the user's words.
async function estimate(page: Page, model: string) {
  const { session, attached } = page.data;
  const typed = Array.from(resolvePrompt(page.data).prompt).length;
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
  if (delay && !this.data.modelsOpen) {
    if (this.data.priceHint !== "核价中…") this.setData({ priceHint: "核价中…" });
    this.priceTimer = setTimeout(() => void refreshChatPrice.call(this), delay);
    return;
  }
  const owner = sessionToken(), project = this.data.session?.id;
  const active = () => !this.destroyed && run === this.quoteRun && this.data.model === model && owner === sessionToken() && this.data.session?.id === project;
  const showPrice = (id: string, text: string) => {
    if (text && active() && this.data.modelsOpen) this.setData({ modelPrices: { ...this.data.modelPrices, [id]: text } });
  };
  if (this.data.modelsOpen) {
    this.setData({ modelPrices: {} });
    for (const m of this.data.models) {
      if (m.id !== model) void estimate(this, m.id).then(({ text }) => showPrice(m.id, text)).catch(() => undefined);
    }
  }
  try {
    const quote = await estimate(this, model);
    if (!active()) return;
    this.chatCeiling = quote.units;
    patch(this, { priceHint: quote.text });
    showPrice(model, quote.text);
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
      audio: audioLimit(config.models), voiceReady, recastOn: recastOn(config.models),
      ...(model && model === this.data.model && hasSession() ? {} : { priceHint: "" }),
    });
    loaded?.();
    if (model) await refreshChatPrice.call(this);
  },
  // The picker sheet: each model with what one turn can cost on it.
  openModels(this: Page) {
    if (this.data.busy || this.data.models.length < 2) return;
    this.setData({ modelsOpen: true });
    void refreshChatPrice.call(this);
  },
  closeModels(this: Page) {
    this.setData({ modelsOpen: false });
  },
  async pickModel(this: Page, e: WechatMiniprogram.CustomEvent<{ id: string }>) {
    const model = e.detail.id;
    this.setData({ modelsOpen: false });
    const current = this.data.models.find((m) => m.id === model);
    if (!current || this.data.busy || model === this.data.model) return;
    wx.setStorageSync(CHAT_CHOICE, model);
    this.setData({ model, current, priceHint: "", sees: current.sees, limit: current.limit });
    this.chatCeiling = 0;
    await refreshChatPrice.call(this);
  },
};
