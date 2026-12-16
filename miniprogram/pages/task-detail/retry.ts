import { error, request, sessionToken, sessionUserId, uid } from "../../utils/api";
import type { Job } from "../../services/types";
import { confirmBudget } from "../../services/business";
import { generationDetails } from "../../services/generation-confirm";
import { knownModels } from "../../services/model-names";
import type { RemakePage } from "./remake-page";

export async function retry(this: RemakePage) {
  const job = this.data.job;
  if (!job || this.data.busy) return;
  const remake = job.input.feature === "remake" && job.input.kind === "video";
  const visit = this.remakeVisit, token = sessionToken();
  const active = () => !this.destroyed && (!remake || this.visible && this.remakeVisit === visit &&
    this.data.job?.id === job.id && this.data.job.status === "failed" && !this.data.job.deleted &&
    sessionToken() === token && sessionUserId() === job.userId);
  if (!active()) return;
  const key = "retry-" + this.id, price = "retry-approval-" + this.id;
  this.setData({ busy: true });
  try {
    // Reuse the request ID across network failures. A remake's approval is
    // only valid for this attempt, even when an older client saved one.
    let units = wx.getStorageSync(price);
    if (remake || typeof units !== "number") {
      const details = remake ? { ...generationDetails(job.input, knownModels()), active } : undefined;
      const approved = await confirmBudget(job.input, false, details);
      if (!active()) return;
      units = approved.expectedCostUnits || 0;
      if (!remake) wx.setStorageSync(price, units);
    }
    const id = wx.getStorageSync(key) || uid();
    wx.setStorageSync(key, id);
    const j = await request<Job>("/jobs/" + this.id + "/retry", "POST",
      { expectedCostUnits: units }, id, true, remake ? token : undefined);
    wx.removeStorageSync(key);
    wx.removeStorageSync(price);
    if (active()) wx.redirectTo({ url: "/pages/task-detail/index?id=" + j.id });
  } catch (e) {
    if ((e as { status?: number }).status === 409 && (e as Error).message.includes("积分价格")) wx.removeStorageSync(price);
    if (active()) error(e);
  } finally {
    if (!this.destroyed) this.setData({ busy: false });
  }
}
