import { sessionDetail } from "../../services/agent";
import { RequestError } from "../../services/errors";
import { mention, normalizeRefs } from "../../utils/agent-plan";
import type { Candidate } from "../../services/remake-entry";
import type { Job } from "../../services/types";
import type { RemakePage } from "./remake-page";
import { assetViews } from "./assets";

// The request's 图片N / 视频N renamed to what those materials are called now;
// one since removed becomes 图片0 (no material: 「请补充」 asks, as when unbound).
export function renumber(note: string, refs: Record<string, string>, now: Candidate[]) {
  return normalizeRefs(note).replace(mention, (whole, at, kind: string, n: string, unit = "") => {
    if (!at && unit) return whole;
    const found = now.find(m => m.id === refs[kind + n]);
    return (at || "") + (found ? found.label : kind + "0") + unit;
  });
}

// Reopening an Agent remake restores its project, attached pictures and
// request by ID. Omit a deleted project, but keep it on network failure
// so the server can check it again at generation.
export async function restoreRemakeEntry(page: RemakePage, job: Job) {
  const origin = job.input.remakeOrigin;
  if (page.entry || !origin?.project) return;
  const refs = origin.refs || {};
  let project: string | undefined = origin.project, now: ReturnType<typeof assetViews> = [];
  try {
    now = assetViews((await sessionDetail(origin.project)).assets);
  } catch (e) {
    if (e instanceof RequestError && e.status >= 400 && e.status < 500) project = undefined;
  }
  if (page.entry || page.destroyed || page.data.job?.id !== job.id) return;
  const ids = new Set(Object.values(refs));
  const pictures = now.filter((m) => m.isImage && ids.has(m.id));
  const video = now.find((m) => m.isVideo && ids.has(m.id));
  page.entry = { project, link: "", pictures, video, note: renumber(origin.note || "", refs, now) };
  page.setData({ candidateCount: pictures.length });
}
