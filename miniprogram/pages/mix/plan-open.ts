import type { Input } from "../../services/types";
import type { MixEditor as Page } from "../../services/page-contracts";
import { request, error, sessionUserId } from "../../utils/api";
import { showPlans } from "./boards";
import type { Sent } from "./boards";

// What the page asked for, put back when a 看方案 task is opened again.
export function planSettings(input: Input) {
  const plans = input.mix?.plans;
  if (!plans) return {};
  return { choosing: true, planCount: plans.count, preset: 0,
    roles: Object.fromEntries(input.assets.map((id, i) => [id, plans.groups?.[i] || 0])) };
}

// The plans a finished task made (任务详情's 看方案).
export async function openPlans(page: Page, job: string, input: Input) {
  const owner = sessionUserId();
  page.setData({ planning: true });
  try {
    const { versions, notice } = await request<{ versions: Sent[]; notice?: string }>("/mix/plans/" + encodeURIComponent(job));
    if (page.destroyed || owner !== sessionUserId()) return;
    showPlans(page, versions, input.assets, notice);
  } catch (e) {
    if (page.visible && !page.destroyed) error(e);
  } finally {
    if (!page.destroyed) page.setData({ planning: false });
  }
}
