import type { Input, Job } from "../../services/types";
import type { MixEditor as Page } from "../../services/page-contracts";
import { request, error, openTask, sessionUserId, uid } from "../../utils/api";

type Ask = { input: Input; count: number; groups: number[] };

// 看方案 as a task: the user may leave while the materials are watched, and
// opens the plans from 任务队列. A lost answer keeps its key, so asking again
// never makes (or pays for) the same plans twice.
export async function queuePlans(page: Page, ask: Ask) {
  const storage = "pending-mixplan:" + sessionUserId(), fingerprint = JSON.stringify(ask);
  const pending = wx.getStorageSync(storage) as { fingerprint: string; key: string } | undefined;
  const key = pending?.fingerprint === fingerprint ? pending.key : uid();
  page.setData({ planning: true });
  try {
    wx.setStorageSync(storage, { fingerprint, key });
    const job = await request<Job>("/mix/plans", "POST", ask, key);
    wx.removeStorageSync(storage);
    if (!page.visible || page.destroyed) wx.showToast({ title: "已加入任务队列", icon: "none" });
    else openTask(job.id, page);
  } catch (e) {
    if (page.visible && !page.destroyed) error(e);
  } finally {
    if (!page.destroyed) page.setData({ planning: false });
  }
}
