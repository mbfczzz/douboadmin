import { ask } from "../../services/dialog";
import { confirmBudget } from "../../services/business";
import { request } from "../../services/request";
import { sessionToken, sessionUserId } from "../../services/session";
import { AuthCancelledError } from "../../services/errors";
import { uid } from "../../services/ids";
import { track } from "../../services/analytics";
import type { Input, Job } from "../../services/types";

type Pending = { key: string; sent: number; lanes: number[] };
const sending = new Set<string>();

// Preserve one batch ID and its original lane numbers across lost responses.
// All versions share duration and resolution. Quote the still outstanding ones.
export async function submitMixVersions(inputs: Input[], active: () => boolean): Promise<Job[]> {
  const first = inputs[0], owner = sessionUserId();
  const fingerprint = JSON.stringify(inputs);
  const storage = "mix-versions:" + owner;
  const valid = () => active() && owner === sessionUserId();
  if (sending.has(storage)) throw new Error("正在提交混剪");
  sending.add(storage);
  try {
    const get = (): Record<string, Pending> => wx.getStorageSync(storage) || {};
    let pending = get()[fingerprint];
    if (!pending) {
      const versions = first.mix?.board ? inputs.map(i => i.mix!.board) : undefined;
      const { lanes } = await request<{ lanes: number[] }>("/mix/variants", "POST", {
        input: first, versions, count: inputs.length,
      });
      if (!valid()) throw new AuthCancelledError();
      if (!lanes?.length || new Set(lanes).size !== lanes.length || lanes.some(i => !Number.isInteger(i) || !inputs[i]))
        throw new Error("没有可用的剪辑方案");
      if (lanes.length < inputs.length && !(await ask({
        title: "有重复的剪辑方案",
        content: `这批素材预计能剪出 ${lanes.length} 种不同画面，已排除重复组合。也可以返回补充素材。`,
        confirmText: `只做 ${lanes.length} 条`, cancelText: "返回调整",
      }))) throw new AuthCancelledError();
      pending = { key: uid(), sent: 0, lanes };
    }
    const { key, lanes } = pending;
    if (!valid()) throw new AuthCancelledError();
    // The dearest version left: one without 配音 must not price the others.
    const left = lanes.slice(pending.sent).map(i => inputs[i]);
    const quote = await confirmBudget(left.find(i => i.mix?.narration) || left[0], false,
      { rows: [], notes: [], active: valid }, lanes.length - pending.sent);
    if (!valid()) throw new AuthCancelledError();
    const save = () => wx.setStorageSync(storage, { ...get(), [fingerprint]: pending });
    save();
    const token = sessionToken(), jobs: Job[] = [];
    for (let n = pending.sent; n < lanes.length; n++) {
      if (!valid() || sessionToken() !== token) throw new AuthCancelledError();
      const i = lanes[n], input = inputs[i];
      const mix = { ...input.mix!, batch: key, variant: i, unique: true };
      jobs.push(await request<Job>("/jobs", "POST", { ...input, mix, expectedCostUnits: quote.expectedCostUnits },
        key + "-" + i, true, token));
      if (n + 1 < lanes.length) {
        pending = { ...pending, sent: n + 1 };
        save();
      }
    }
    try {
      const other = get();
      delete other[fingerprint];
      if (Object.keys(other).length) wx.setStorageSync(storage, other);
      else wx.removeStorageSync(storage);
      track("generate_submit", "create", jobs[0].id);
    } catch { /* Already accepted, as in submitInput. */ }
    return jobs;
  } finally {
    sending.delete(storage);
  }
}
