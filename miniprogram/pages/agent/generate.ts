import { error, submitInput, openTask, request } from "../../utils/api";
import { points } from "../../services/business";
import { ask } from "../../services/dialog";
import { loadConfig } from "../../utils/config-cache";
import { rememberRows } from "../../utils/view-cache";
import { planDetails, planPrompt, modePrompt, sentMaterials } from "./plan";
import { sessionToken } from "../../services/session";
import { pickerItems, saveModel } from "../../utils/model-pick";
import { modeOf } from "./review";
import type { PlanPage } from "./review";
import { patch, toEnd } from "./patch";
import type { ChatMessage, Job, Model, Input, Row, Asset } from "../../services/types";
import { loadEdit } from "./edit-mode";
import type { EditLook } from "./edit-mode";
import { autoEditPlan, pickPlanModel, pickedInput, editNote } from "./plan-pick";
import { RequestError } from "../../services/errors";

function choose(page: Page, message: ChatMessage, models: Model[], look: EditLook) {
  const picked = page.picked?.plan === message.id ? page.picked.model : "";
  const plan = message.plan!, before = plan.part ? page.history.find((j) => j.input.part && j.status !== "failed")?.input.model : "";
  const mode = page.data.planModes[message.id];
  return pickPlanModel(plan, models, page.data.materials, picked, look.edit, page.refused?.[message.id], edits(mode), before, mode === "recast");
}

// The server adds what was made here to the project as it plans with it (the
// picture a part starts from, a portrait): read once, or the plan would name
// a material this page does not have.
function unread(page: Page, { id, plan }: ChatMessage) {
  return !!plan && page.reread !== id && sentMaterials(planPrompt(plan), page.data.materials).missing.length > 0;
}

// 编辑模式 and 复刻模式 both edit the plan's original (pages/agent/edit-mode).
const edits = (mode?: string) => mode === "edit" || mode === "recast";

function activePlan(page: Page, message: ChatMessage) {
  const mode = page.data.planModes[message.id];
  if (!message.plan || !mode || mode === "ask") return message;
  if (mode === "ref") {
    const prompt = modePrompt(message.plan, mode);
    return { ...message, plan: { ...message.plan, prompt, shots: [] } };
  }
  return { ...message, plan: autoEditPlan(message.plan, "", page.data.materials, true) || message.plan };
}

type Page = PlanPage & {
  data: { generating: boolean; expanded: Record<string, boolean>; bottom?: string };
  destroyed: boolean;
  follow?: boolean;
  visible?: boolean;
  visit: number;
  priceLatest(refresh?: boolean): Promise<void>;
  priceRun?: number;
  priceKey?: string;
  reread?: string; // the plan its project was read again for
  history: Job[];
  showSession(id: string): Promise<void>;
  picked?: { plan: string; model: string }; // the model picked on a plan's card, for that plan only
  refused?: Record<string, Record<string, string>>; // per plan: models whose edit the server refused, and why
  load(force?: boolean): Promise<void>;
  poll(): void;
};

type Quote = { units: number; billingEnabled: boolean; perToken?: boolean };

const setMode = (page: Page, id: string, mode: string) => page.setData({ planModes: { ...page.data.planModes, [id]: mode } });

// A card opens on the way its plan says is best, the others a tap away.
function openOn(page: Page, message: ChatMessage) {
  const mode = modeOf(page, message);
  if (mode && !page.data.planModes[message.id]) setMode(page, message.id, mode);
  return mode;
}

export const generateHandlers = {
  selectMode(this: Page, e: WechatMiniprogram.TouchEvent) {
    const { id, mode } = e.currentTarget.dataset;
    const msg = this.data.messages.find(m => m.id === id);
    if (this.data.generating || msg?.plan?.kind !== "video" || !["ref","edit","recast"].includes(mode) || this.data.planModes[id] === mode) return;
    setMode(this, id, mode);
    if (!msg.latest) return;
    this.priceKey = "";
    this.quoted = undefined;
    this.picked = undefined;
    this.setData({ planModel: "", planModels: [] });
    return this.priceLatest();
  },
  // The newest plan's points, shown on its 确认生成 before the tap; quoted
  // again when the plan or the materials change. Never show another model’s quote.
  async priceLatest(this: Page, refresh = false) {
    const { messages, session } = this.data;
    const latest = messages.find((m) => m.latest);
    const mode = latest && openOn(this, latest);
    const message = latest && activePlan(this, latest);
    if (!message?.plan || !session || mode === "ask") {
      this.priceRun = (this.priceRun || 0) + 1;
      this.priceKey = "";
      this.quoted = undefined;
      this.setData({ planPrice: { id: message?.id || "", text: "" }, planModels: [], planModel: "" });
      return;
    }
    if (unread(this, message)) {
      this.reread = message.id;
      await this.showSession(session.id).catch(() => undefined);
      return this.destroyed ? undefined : this.priceLatest(refresh);
    }
    const materials = this.data.materials;
    const prefix = JSON.stringify([session.id, mode, message.id, message.plan, materials.map(m => m.id)]);
    const key = prefix + this.data.planModel;
    const same = this.priceKey === key;
    if (same && !refresh) return;
    const run = this.priceRun = (this.priceRun || 0) + 1;
    this.priceKey = key;
    const active = () => !this.destroyed && run === this.priceRun && this.data.session?.id === session.id;
    // 仅用编辑模式 is offered where it can be: the plan has one video to edit.
    const price = { id: message.id, ...(!mode && !message.plan.part && autoEditPlan(message.plan, "", materials, true) ? { edit: true } : {}) };
    const pending = { planPrice: { ...price, text: "", pending: true } };
    if (!same) this.setData(pending);
    let text = "", note = "", spec = "", failed = false, count = 0;
    try {
      const config = await loadConfig();
      const look: EditLook = edits(mode) ? await loadEdit(message.plan, materials) : {};
      if (!active() || this.priceKey !== key) return;
      const choice = choose(this, message, config.models, look);
      const { fits, model: chosen } = choice;
      const model = chosen?.id || "";
      patch(this, { planModels: pickerItems(fits), planModel: model, ...(model !== this.data.planModel ? pending : {}) });
      this.priceKey = prefix + model;
      let input: Input | undefined;
      try {
        // The server could not say which models edit it: asked again on 重试.
        if (look.failed) throw new Error("编辑能力暂时无法读取");
        input = pickedInput(message.plan, config.models, materials, session.id, choice, look.edit);
      } catch (e) {
        note = (e as Error).message; // no model can make it, or a material is gone: why, on the card
        failed = !!look.failed;
      }
      if (input) {
        count = input.assets.length;
        const details = planDetails(message.plan, input, config.models, materials, choice.recast);
        spec = details.spec;
        note = [details.changes, mode === "ref" && message.plan.prefer === mode ? "" : editNote(message.plan, input, choice.recast)].filter(Boolean).join("；"); // never a doubt beside 推荐: the dialog says it
        const q = await request<Quote>("/jobs/quote", "POST", input).catch((e) => {
          // A rejected editor may only be replaced by another editor.
          if (active() && input!.mode === "video_edit" && e instanceof RequestError && e.status >= 400 && e.status < 500) {
            this.refused = { ...this.refused, [message.id]: { ...this.refused?.[message.id], [input!.model]: e.message } };
            return undefined;
          }
          throw e;
        });
        if (!q) {
          if (active()) { this.priceKey = ""; void this.priceLatest(true); }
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
      // The card grew: its button stays in view, unless there is a storyboard to read or the user scrolled up.
      const rows = this.data.messages, down = this.follow && !latest!.plan!.shots.length && rows[rows.length - 1]?.id === message.id;
      patch(this, { planPrice: { ...price, text, note, spec, count, ...(failed ? { failed } : {}) }, ...(down ? toEnd(this) : {}) });
    }
  },
  retryQuote(this: Page) {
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
    const mode = modeOf(this, message);
    if (mode === "ask") return;
    const visit = this.visit, owner = sessionToken(), model = this.data.planModel;
    const materials = this.data.materials.slice();
    const plan = message.plan;
    const sameProject = () => !this.destroyed && this.visible !== false && sessionToken() === owner && this.data.session?.id === session.id;
    const active = () => visit === this.visit && sameProject() && model === this.data.planModel &&
      materials.length === this.data.materials.length && materials.every((a, i) => a.id === this.data.materials[i].id) &&
      this.data.messages.some((m) => m.id === message.id && JSON.stringify(m.plan) === JSON.stringify(original?.plan));
    this.setData({ generating: true });
    try {
      const config = await loadConfig(plan.kind === "video");
      const look: EditLook = edits(mode) ? await loadEdit(plan, materials) : {};
      if (!active()) return;
      const choice = choose(this, message, config.models, look);
      let input: Input;
      try {
        if (look.failed) throw new Error("编辑能力暂时无法读取，请稍后再试"); // never quietly made another way
        input = pickedInput(plan, config.models, materials, session.id, choice, look.edit);
      } catch (why) {
        if (!active()) return;
        if (message.latest && !choice.fits.length && !look.failed) {
          this.quoted = undefined;
          this.setData({ planModels: [], planModel: "", planPrice: { id: message.id, note: (why as Error).message } });
        }
        await ask({ title: "暂时不能生成", content: (why as Error).message, confirmText: "知道了", showCancel: false });
        return;
      }
      // What will be made (model, length, references, limits, changes from
      // the plan) is confirmed with the points, in one dialog.
      if (!active()) return;
      // Made as the card was priced (model and way), else priced again first.
      const q = this.quoted;
      if (q?.id === message.id && (q.model !== input.model || q.mode !== (input.mode || ""))) {
        this.priceKey = "";
        void this.priceLatest(true);
        await ask({ title: "生成方式有变化", content: "可用的模型或生成方式刚刚有变化，已重新核价，请看过价格后再确认生成。", confirmText: "知道了", showCancel: false });
        return;
      }
      const details = planDetails(plan, input, config.models, materials, choice.recast);
      const why = editNote(plan, input, choice.recast);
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
    if (!latest || modeOf(this, latest) === "ask" || !this.data.planModels.some(m => m.id === e.detail.id)) return;
    if (latest.plan && !edits(this.data.planModes[latest.id])) saveModel("agent-" + latest.plan.kind, e.detail.id);
    this.picked = { plan: latest.id, model: e.detail.id };
    this.setData({ planModel: e.detail.id });
    void this.priceLatest();
  },
  // An earlier plan opens to its full card (and can be used), or folds back.
  togglePlan(this: Page, e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id as string;
    const msg = this.data.messages.find(m => m.id === id);
    if (msg) openOn(this, msg);
    this.setData({ expanded: { ...this.data.expanded, [id]: !this.data.expanded[id] } });
  },
  openGen(this: Page, e: WechatMiniprogram.TouchEvent) {
    openTask(e.currentTarget.dataset.id, this);
  },
};
