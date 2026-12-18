import { removing, reviewedText } from "../../services/video-subtitles";
import { error, submitInput, openTask, request } from "../../utils/api";
import { points } from "../../services/business";
import { ask } from "../../services/dialog";
import { loadConfig } from "../../utils/config-cache";
import { rememberRows } from "../../utils/view-cache";
import { planDetails } from "./plan";
import { sessionToken } from "../../services/session";
import { pickerItems, saveModel } from "../../utils/model-pick";
import type { PlanPage } from "./review";
import { patch } from "./patch";
import type { ChatMessage, Model, Input, Row, Asset } from "../../services/types";
import { loadEdit, editSource } from "./edit-mode";
import type { EditLook } from "./edit-mode";
import { manualPlan, pickPlanModel, pickedInput, editNote } from "./plan-pick";
import { RequestError } from "../../services/errors";

// 确认生成 on the newest plan (pickPlanModel: the card's pick, the best fit,
// 编辑模式 models first for an edit plan); the price confirmed once (the
// usual dialog), then the generation joins the conversation as its own card.
function choose(page: Page, message: ChatMessage, models: Model[], look: EditLook) {
  const picked = page.picked?.plan === message.id ? page.picked.model : "";
  return pickPlanModel(message.plan!, models, page.data.materials, picked, look.edit, page.refused?.[message.id], page.data.manualPlan === message.id);
}

function activePlan(page: Page, message: ChatMessage) {
  if (!message.latest || !message.plan || page.data.manualPlan !== message.id) return message;
  return { ...message, plan: manualPlan(message.plan, page.data.materials) };
}

// Only an edit plan waits for its edit options (an await of anything else
// would still yield): other plans go on exactly as before.
const editing = (message: ChatMessage, materials: Row<Asset>[]) => !!editSource(message.plan!, materials);
type Page = PlanPage & {
  data: { generating: boolean; expanded: Record<string, boolean> };
  destroyed: boolean;
  visible?: boolean;
  visit: number;
  priceRun?: number;
  priceKey?: string;
  picked?: { plan: string; model: string }; // the model picked on a plan's card, for that plan only
  refused?: Record<string, Record<string, string>>; // per plan: models whose edit the server refused, and why
  load(force?: boolean): Promise<void>;
  poll(): void;
};

type Quote = { units: number; billingEnabled: boolean; perToken?: boolean };

export const generateHandlers = {
  toggleSubtitles(this: Page & { priceLatest(): Promise<void> }, e: WechatMiniprogram.CustomEvent<{ value: boolean }>) {
    const latest = this.data.messages.find(m => m.latest);
    if (this.data.generating || latest?.plan?.kind !== "video") return;
    this.quoted = undefined;
    // A refusal can depend on the prompt length. Recheck the changed input.
    if (this.refused) delete this.refused[latest.id];
    this.setData({ subtitlePick: { id: latest.id, remove: e.detail.value } });
    return this.priceLatest();
  },
  toggleManual(this: Page & { priceLatest(): Promise<void> }) {
    const latest = this.data.messages.find(m => m.latest);
    if (this.data.generating || latest?.plan?.kind !== "video") return;
    this.priceKey = "";
    this.quoted = undefined;
    this.picked = undefined;
    this.setData({ manualPlan: this.data.manualPlan === latest.id ? "" : latest.id, planModel: "", planModels: [] });
    return this.priceLatest();
  },
  // The newest plan's points, shown on its 确认生成 before the tap; quoted
  // again when the plan or the materials change. Never show another model’s quote.
  async priceLatest(this: Page, refresh = false) {
    const { messages, session } = this.data;
    const latest = messages.find((m) => m.latest);
    const message = latest && activePlan(this, latest);
    if (!message?.plan || !session) {
      this.priceKey = undefined;
      this.setData({ planPrice: { id: "", text: "" }, planModels: [], planModel: "" });
      return;
    }
    const materials = this.data.materials;
    const pick = this.data.subtitlePick;
    const remove = pick?.id === message.id ? pick.remove : removing(message.plan.prompt);
    const prefix = JSON.stringify([session.id, remove, this.data.manualPlan, message.id, message.plan, materials.map((m) => m.id)]);
    const key = prefix + this.data.planModel;
    const same = this.priceKey === key;
    if (same && !refresh) return;
    const run = this.priceRun = (this.priceRun || 0) + 1;
    this.priceKey = key;
    const active = () => !this.destroyed && run === this.priceRun && this.data.session?.id === session.id;
    const pending = { planPrice: { id: message.id, text: "", pending: true } };
    if (!same) this.setData({ ...pending, removeCaptions: remove });
    let text = "", note = "", spec = "", failed = false, count = 0;
    try {
      const config = await loadConfig();
      const look: EditLook = editing(message, materials) ? await loadEdit(message.plan, materials) : {};
      const choice = choose(this, message, config.models, look);
      const { fits, model: chosen } = choice;
      const model = chosen?.id || "";
      if (!active() || this.priceKey !== key) return;
      patch(this, { planModels: pickerItems(fits), planModel: model, ...(model !== this.data.planModel ? pending : {}) });
      this.priceKey = prefix + model;
      let input: Input | undefined;
      try {
        // The server could not say which models edit it: asked again on 重试.
        if (look.failed) throw new Error("编辑能力暂时无法读取");
        input = pickedInput(message.plan, config.models, materials, session.id, choice, look.edit);
        input.prompt = reviewedText(input.prompt, message.id, pick);
      } catch (e) {
        note = (e as Error).message; // no model can make it, or a material is gone: why, on the card
        failed = !!look.failed;
      }
      if (input) {
        count = input.assets.length;
        const details = planDetails(message.plan, input, config.models, materials);
        spec = details.spec;
        note = [details.changes, editNote(message.plan, input, choice, config.models, materials, look.edit, this.refused?.[message.id])].filter(Boolean).join("；");
        const q = await request<Quote>("/jobs/quote", "POST", input).catch((e) => {
          // An edit the server turns down (its checks are fuller): that model
          // makes this plan from the references instead, and the card says why.
          if (active() && input!.mode === "video_edit" && e instanceof RequestError && e.status >= 400 && e.status < 500) {
            this.refused = { ...this.refused, [message.id]: { ...this.refused?.[message.id], [input!.model]: e.message } };
            return undefined;
          }
          throw e;
        });
        if (!q) {
          if (active()) { this.priceKey = ""; void (this as unknown as { priceLatest(r: boolean): Promise<void> }).priceLatest(true); }
          return;
        }
        if (!active()) return;
        this.quoted = { id: message.id, model: input.model, mode: input.mode || "" };
        // 按量 (火山方舟 models): the most it can cost, settled on what is made.
        text = !q.billingEnabled || !q.units ? "不扣积分" : (q.perToken ? "最多 " : "") + points(q.units) + " 积分";
      }
    } catch {
      // Keep any known changes to the requested specifications.
      failed = true;
    }
    // Only the newest look shows: an older quote answering late (another
    // model, other materials) never overwrites it.
    if (active() && this.priceKey) {
      patch(this, { planPrice: { id: message.id, text, note, spec, count, ...(failed ? { failed } : {}) } });
    }
  },
  retryQuote(this: Page & { priceLatest(): Promise<void> }) {
    this.priceKey = "";
    return this.priceLatest();
  },
  async generatePlan(this: Page, e: WechatMiniprogram.TouchEvent) {
    const { index, id } = e.currentTarget.dataset;
    const original = id ? this.data.messages.find((m) => m.id === id) : this.data.messages[Number(index)];
    const message = original && activePlan(this, original);
    const session = this.data.session;
    // The newest plan, or an earlier one the user opened to use instead.
    if (!message?.plan || !(message.latest || this.data.expanded[message.id]) || !session || this.data.generating) return;
    const visit = this.visit, owner = sessionToken(), model = this.data.planModel;
    const materials = this.data.materials.slice();
    const plan = message.plan;
    const sameProject = () => !this.destroyed && this.visible !== false && sessionToken() === owner && this.data.session?.id === session.id;
    const active = () => visit === this.visit && sameProject() && model === this.data.planModel &&
      materials.length === this.data.materials.length && materials.every((a, i) => a.id === this.data.materials[i].id) &&
      this.data.messages.some((m) => m.id === message.id && JSON.stringify(m.plan) === JSON.stringify(original?.plan));
    this.setData({ generating: true });
    try {
      const config = await loadConfig();
      const look: EditLook = editing(message, materials) ? await loadEdit(plan, materials) : {};
      if (!active()) return;
      const choice = choose(this, message, config.models, look);
      let input: Input;
      try {
        if (look.failed) throw new Error("编辑能力暂时无法读取，请稍后再试"); // never quietly made another way
        input = pickedInput(plan, config.models, materials, session.id, choice, look.edit);
        input.prompt = reviewedText(input.prompt, message.id, this.data.subtitlePick);
      } catch (why) {
        // It cannot be made as it is (the card says so too): said whole, not in a toast.
        if (active()) await ask({ title: "暂时不能生成", content: (why as Error).message, confirmText: "知道了", showCancel: false });
        return;
      }
      // What will be made (model, length, references, limits, changes from
      // the plan) is confirmed with the points, in one dialog.
      if (!active()) return;
      // Made as the card was priced (model and way), else priced again first.
      const q = this.quoted;
      if (q?.id === message.id && (q.model !== input.model || q.mode !== (input.mode || ""))) {
        this.priceKey = "";
        void (this as unknown as { priceLatest(r: boolean): Promise<void> }).priceLatest(true);
        await ask({ title: "生成方式有变化", content: "可用的模型或生成方式刚刚有变化，已重新核价，请看过价格后再确认生成。", confirmText: "知道了", showCancel: false });
        return;
      }
      const details = planDetails(plan, input, config.models, materials);
      const why = editNote(plan, input, choice, config.models, materials, look.edit, this.refused?.[message.id]);
      const job = await submitInput(input, "agent-gen", false, { ...details, notes: why ? [why, ...details.notes] : details.notes, active });
      if (!sameProject()) return;
      rememberRows([job]);
      await this.load(true);
      this.poll();
    } catch (err) {
      if (!this.destroyed) error(err); // a declined charge stays silent
    } finally {
      if (!this.destroyed) this.setData({ generating: false });
    }
  },
  openPlanPicker(this: { selectComponent(id: string): { show(): void } | null }) {
    wx.hideKeyboard?.({ fail() {} });
    this.selectComponent("#plan-picker")?.show();
  },
  // 确认生成's model (the plan card's picker): remembered per kind, priced again.
  choosePlanModel(this: Page, e: WechatMiniprogram.CustomEvent<{ id: string }>) {
    if (this.data.generating) return;
    const latest = this.data.messages.find((m) => m.latest);
    if (latest?.plan && this.data.manualPlan !== latest.id) saveModel("agent-" + latest.plan.kind, e.detail.id);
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
