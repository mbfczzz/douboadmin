import { sessionDetail } from "../../services/agent";
import { RequestError } from "../../services/errors";
import { mention } from "../../utils/agent-plan";
import type { Candidate, RemakeEntry } from "../../services/remake-entry";
import type { Asset, Job, Row } from "../../services/types";

type Page = { entry?: RemakeEntry; destroyed: boolean; data: { job: { id: string } | null }; setData(data: Record<string, unknown>): void };

const word = (a: Row<Asset>) => (a.data.type.startsWith("image/") ? "图片" : a.data.type.startsWith("audio/") ? "音频" : "视频");

// The project's materials as it numbers them now (图片1, 视频1… per type, in order).
function labelled(assets: Row<Asset>[]): Candidate[] {
  const counts: Record<string, number> = {};
  return assets.map((a) => ({ ...a, label: word(a) + (counts[word(a)] = (counts[word(a)] || 0) + 1) }));
}

// The request's 图片N / 视频N renamed to what those materials are called now;
// one since removed becomes 图片0 (no material: 「请补充」 asks, as when unbound).
export function renumber(note: string, refs: Record<string, string>, now: Candidate[]) {
  return note.replace(/＠/g, "@").replace(mention, (whole, at, kind: string, n: string, unit = "") => {
    if (!at && unit) return whole;
    const id = refs[kind + n];
    const found = id ? now.find((m) => m.id === id) : undefined;
    return (at || "") + (found ? found.label : kind + "0") + unit;
  });
}

// A 一键复刻 begun in an Agent project keeps that project, the request and
// its materials on its task (input.remakeOrigin). Opened again from the
// queue, or after WeChat closed the mini-program, the page rebuilds what the
// Agent handed over: the project (the remake is filed back into it), the
// pictures attached then (to pick from) and the request, renumbered. A
// project since deleted is left out; a network failure keeps it (checked on 生成).
export async function restoreRemakeEntry(page: Page, job: Job) {
  const origin = job.input.remakeOrigin;
  if (page.entry || !origin?.project) return;
  const refs = origin.refs || {};
  let project: string | undefined = origin.project, now: Candidate[] = [];
  try {
    now = labelled((await sessionDetail(origin.project)).assets);
  } catch (e) {
    if (e instanceof RequestError && e.status >= 400 && e.status < 500) project = undefined;
  }
  if (page.entry || page.destroyed || page.data.job?.id !== job.id) return;
  const ids = new Set(Object.values(refs));
  const pictures = now.filter((m) => m.label.startsWith("图片") && ids.has(m.id));
  const video = now.find((m) => !m.label.startsWith("图片") && !m.label.startsWith("音频") && ids.has(m.id));
  page.entry = { project, link: "", pictures, ...(video ? { video } : {}), note: renumber(origin.note || "", refs, now) };
  page.setData({ candidateCount: pictures.length });
}
