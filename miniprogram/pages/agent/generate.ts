import { error, submitInput, openTask, request } from "../../utils/api";
import { points } from "../../services/business";
import { ask } from "../../services/dialog";
import { loadConfig } from "../../utils/config-cache";
import { rememberRows } from "../../utils/view-cache";
import { planChoice, planDetails, planInput } from "./plan";
import { pickerItems, savedModel, saveModel } from "../../utils/model-pick";
import type { ChatMessage } from "../../services/types";
import type { SessionDetail } from "../../services/agent";
import type { Row, Asset, Model, Input } from "../../services/types";

// 确认生成 on the newest plan: the model picked on its card, else the one
// fitting the plan best (planFit: its length, resolution, ratio), the one
// last picked for this kind when it fits as well; the price confirmed once
// (the usual dialog), then the generation joins the conversation as its own card.
function choose(page: Page, message: ChatMessage, models: Model[]) {
  const plan = message.plan!;
  const remembered = savedModel("agent-" + plan.kind, models.filter((m) => m.kind === plan.kind))?.id;
  return planChoice(plan, models, page.data.materials, page.picked?.plan === message.id ? page.picked.model : "", remembered);
}
type Page = {
  data: { messages: ChatMessage[]; session: SessionDetail | null; materials: Row<Asset>[]; generating: boolean; planPrice: { id: string; text: string; note?: string; spec?: string }; expanded: Record<string, boolean>; planModel: string };
  destroyed: boolean;
  priceKey?: string;
  picked?: { plan: string; model: string }; // the model picked on a plan's card, for that plan only
  setData(data: Record<string, unknown>): void;
  load(force?: boolean): Promise<void>;
  poll(): void;
};

type Quote = { units: number; billingEnabled: boolean; perToken?: boolean };

export const generateHandlers = {
  // The newest plan's points, shown on its 确认生成 before the tap; quoted
  // again when the plan or the materials change. Failures just hide it.
  async priceLatest(this: Page) {
    const messages = this.data.messages;
    let i = messages.length - 1;
    while (i >= 0 && !messages[i].latest) i--;
    const message = messages[i], session = this.data.session;
    if (!message?.plan || !session) return;
    const key = message.id + ":" + this.data.materials.map((m) => m.id).join(",") + ":" + this.data.planModel;
    if (this.priceKey === key) return;
    this.priceKey = key;
    let text = "", note = "", spec = "", failed = false, final = "";
    try {
      const config = await loadConfig();
      const { fits, model: chosen } = choose(this, message, config.models);
      const model = chosen?.id || "";
      if (this.destroyed || this.priceKey !== key) return;
      this.setData({ planModels: pickerItems(fits), planModel: model });
      final = this.priceKey = key.slice(0, key.lastIndexOf(":") + 1) + model;
      let input: Input | undefined;
      try {
        input = planInput(message.plan, config.models, this.data.materials, session.id, model);
      } catch (e) {
        note = (e as Error).message; // no model can make it, or a material is gone: why, on the card
      }
      if (input) {
        const details = planDetails(message.plan, input, config.models, this.data.materials);
        spec = details.spec;
        note = details.changes;
        const q = await request<Quote>("/jobs/quote", "POST", input);
        // 按量 (火山方舟 models): the most it can cost, settled on what is made.
        text = !q.billingEnabled || !q.units ? "不扣积分" : (q.perToken ? "最多 " : "") + points(q.units) + " 积分";
      }
    } catch {
      text = ""; // a preview account or an outage: the dialog still says it
      failed = true;
    }
    // Only the newest look shows: an older quote answering late (another
    // model, other materials) never overwrites it.
    if (!this.destroyed && this.priceKey === final) {
      this.setData({ planPrice: { id: message.id, text, note, spec } });
      if (failed) this.priceKey = ""; // a network failure is tried again next time
    }
  },
  async generatePlan(this: Page, e: WechatMiniprogram.TouchEvent) {
    const message = this.data.messages[Number(e.currentTarget.dataset.index)];
    const session = this.data.session;
    // The newest plan, or an earlier one the user opened to use instead.
    if (!message?.plan || !(message.latest || this.data.expanded[message.id]) || !session || this.data.generating) return;
    this.setData({ generating: true });
    try {
      const config = await loadConfig();
      let input: Input;
      try {
        input = planInput(message.plan, config.models, this.data.materials, session.id, choose(this, message, config.models).model?.id);
      } catch (why) {
        // It cannot be made as it is (the card says so too): said whole, not in a toast.
        if (!this.destroyed) await ask({ title: "暂时不能生成", content: (why as Error).message, confirmText: "知道了", showCancel: false });
        return;
      }
      // What will be made (model, length, references, limits, changes from
      // the plan) is confirmed with the points, in one dialog.
      if (this.destroyed) return;
      const job = await submitInput(input, "agent-gen", false, planDetails(message.plan, input, config.models, this.data.materials));
      rememberRows([job]);
      if (this.destroyed) return;
      await this.load(true);
      this.poll();
    } catch (err) {
      if (!this.destroyed) error(err); // a declined charge stays silent
    } finally {
      if (!this.destroyed) this.setData({ generating: false });
    }
  },
  // 确认生成's model (the plan card's picker): remembered per kind, priced again.
  choosePlanModel(this: Page, e: WechatMiniprogram.CustomEvent<{ id: string }>) {
    const latest = this.data.messages.find((m) => m.latest);
    if (latest?.plan) saveModel("agent-" + latest.plan.kind, e.detail.id);
    if (latest) this.picked = { plan: latest.id, model: e.detail.id };
    this.setData({ planModel: e.detail.id });
    void (this as unknown as { priceLatest(): Promise<void> }).priceLatest();
  },
  // An earlier plan opens to its full card (and can be used), or folds back.
  togglePlan(this: Page, e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id as string;
    this.setData({ expanded: { ...this.data.expanded, [id]: !this.data.expanded[id] } });
  },
  openGen(this: Page, e: WechatMiniprogram.TouchEvent) {
    openTask(e.currentTarget.dataset.id, this);
  },
};
