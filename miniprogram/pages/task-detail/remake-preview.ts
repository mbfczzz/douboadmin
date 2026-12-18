import type { RemakeBrief } from "../../services/hot-import";
import type { RemakePlan } from "./remake-plan";
import type { RemakePage } from "./remake-page";

type Preview = { at: number; value?: RemakeBrief; pending?: Promise<RemakeBrief> };
const previews = new WeakMap<RemakePage, Map<string, Preview>>();

export function clearPreviews(page: RemakePage) {
  previews.delete(page);
}

// Only for display. Submission always reads the server again. The brief
// endpoint takes the binding and prompt limit, not model ID or resolution.
export function preview(page: RemakePage, plan: RemakePlan): Preview {
  let cache = previews.get(page);
  if (!cache) {
    cache = new Map();
    previews.set(page, cache);
  }
  const key = plan.binding + ":" + plan.limit;
  const hit = cache.get(key);
  if (hit && (hit.pending || Date.now() - hit.at < 60000)) return hit;
  cache.delete(key);
  if (cache.size >= 4) cache.delete(cache.keys().next().value!);
  const entry: Preview = { at: Date.now() };
  cache.set(key, entry);
  entry.pending = plan.brief().then(value => {
    if (!value?.prompt?.trim()) throw new Error("复刻提示词为空，请重试");
    entry.value = value;
    entry.at = Date.now();
    entry.pending = undefined;
    return value;
  }).catch(e => {
    if (cache.get(key) === entry) cache.delete(key);
    throw e;
  });
  return entry;
}
