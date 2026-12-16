import { fetchBreakdown, rerunBreakdown, usableBreakdown } from "../../services/hot-breakdown";
import { restoreRemakeEntry } from "./remake-origin";
import type { Breakdown, BreakdownSubject } from "../../services/hot-breakdown";
import { chooseReferenceFile, upload, media, cancelled, error } from "../../utils/api";
import type { Swap } from "../../services/hot-import";
import { assetViews } from "./assets";
import { choose } from "../../services/choice";
import { allowDraftChange, currentRemake, remakeBusy } from "./remake-draft";
import type { DraftPage } from "./remake-draft";

const MAX_PICTURES = 3;
type AssetView = ReturnType<typeof assetViews>[number];

// 一键复刻 with the user's own pictures: the breakdown lists the original's
// subjects (主角、商品…); each one gets its own picture slot — upload there
// to replace that subject, × to keep it as it is (原样) — so the description
// says exactly what replaces what instead of leaving the model to guess.
// Pictures given on older remake pages are a first guess (people and
// products first, in order).
export type SwapRow = BreakdownSubject & { pick: string }; // pick: picture asset id, "" = keep

export type SwapPage = DraftPage & {
  data: {
    swaps: SwapRow[];
    swapUrls: Record<string, string>;
    swapLoaded: boolean;
    assets: AssetView[];
  };
  refreshRemake(force?: boolean, returning?: boolean): Promise<void>;
};

export function firstGuess(subjects: BreakdownSubject[], pictures: string[]): SwapRow[] {
  const left = [...pictures];
  // People and products take pictures first, in the order the video lists them.
  const order = [...subjects.keys()].sort((a, b) => Number(subjects[a].kind === "other") - Number(subjects[b].kind === "other"));
  const rows = subjects.map((s) => ({ ...s, pick: "" }));
  for (const i of order) if (left.length && subjects[i].kind !== "other") rows[i].pick = left.shift()!;
  return rows;
}

// The person in most shots (subjects come in that order) kept while others
// are swapped: the remake would look much like the original, so say so.
export function mainKept(rows: SwapRow[]) {
  const main = rows.find((r) => r.kind === "person");
  return main && !main.pick && rows.some((r) => r.pick) ? main.name : "";
}

// The swaps to write and the pictures to send, numbered @图片1… in that order.
export function chosenSwaps(rows: SwapRow[]): { swaps: Swap[]; pictures: string[] } {
  const pictures: string[] = [];
  const swaps: Swap[] = [];
  for (const r of rows) {
    if (!r.pick) continue;
    if (!pictures.includes(r.pick)) pictures.push(r.pick);
    swaps.push({ name: r.name, kind: r.kind, look: r.look, ref: "@图片" + (pictures.indexOf(r.pick) + 1) });
  }
  return { swaps, pictures };
}

// The breakdown's subjects, matched to the pictures (those given with the
// remake, or all shown when it is broken down again).
function showSwaps(page: SwapPage, breakdown: Breakdown | null) {
  page.breakdown = breakdown;
  const urls: Record<string, string> = {};
  for (const a of page.data.assets) if (a.isImage) urls[a.id] = a.data.url;
  const previous = page.data.swaps;
  const subjects = breakdown?.subjects || [];
  const rows = previous.length ? subjects.map((s) => {
    const old = previous.find((r) => r.name === s.name && r.kind === s.kind);
    return { ...s, pick: old?.pick && urls[old.pick] ? old.pick : "" };
  }) : firstGuess(subjects, Object.keys(urls));
  const missing = !breakdown?.shots?.length;
  page.setData({ swapLoaded: true, breakdownUnread: false, breakdownMissing: missing, breakdownStale: !missing && !usableBreakdown(breakdown), swapUrls: urls, swaps: rows, mainKept: mainKept(rows) });
  void page.refreshRemake(true);
}

async function replacement(page: SwapPage, name: string, active: () => boolean) {
  const pictures = page.entry?.pictures || [];
  if (pictures.length) {
    const id = await choose(name, [
      ...pictures.map((p) => ({ key: p.id, title: "项目" + p.label, icon: "image", thumb: p.data.thumbnailUrl || p.data.url })),
      { key: "album", title: "从手机上传", icon: "add" },
    ]);
    if (!id || !active()) return;
    if (id !== "album") return pictures.find((p) => p.id === id);
  }
  const file = await chooseReferenceFile("image");
  if (!active()) return;
  return upload(file.path);
}

async function pickPicture(page: SwapPage, index = -1) {
  const d = page.data;
  if (remakeBusy(d) || (index < 0 ? d.assets.filter(a => a.isImage).length >= MAX_PICTURES : !d.swaps[index])) return;
  const active = currentRemake(page);
  if (page.dirtyDraft && !(await allowDraftChange(page))) return;
  if (!active() || remakeBusy(d)) return;
  page.setData({ swapUploading: Math.max(index, 0) });
  try {
    const row = await replacement(page, index < 0 ? "选择替换图片" : "替换「" + d.swaps[index].name + "」", active);
    if (!row || !active()) return;
    const swaps = d.swaps.map((r, i) => i === index ? { ...r, pick: row.id } : r);
    const keep = d.assets.filter(a => a.id !== row.id && (index < 0 || swaps.some(r => r.pick === a.id)));
    const assets = assetViews([...keep, row]);
    page.setData({ assets, swaps, mainKept: mainKept(swaps), swapUrls: { ...d.swapUrls, [row.id]: media(row.data.url) } });
  } catch (e) {
    if (!cancelled(e) && active()) error(e);
  } finally {
    if (!page.destroyed) page.setData({ swapUploading: -1 });
    if (active()) void page.refreshRemake();
  }
}

export const swapHandlers = {
  // Once the remake is ready: its subjects, matched to the user's pictures.
  async loadSwaps(this: SwapPage) {
    const job = this.data.job;
    if (!job || job.deleted || job.input.purpose !== "remake" || job.status !== "succeeded" || this.data.swapLoaded || this.breakdown !== undefined) return;
    this.breakdown = null; // loading (once)
    await restoreRemakeEntry(this, job as never); // opened again: the Agent project it began in
    try {
      const breakdown = await fetchBreakdown(job.input.sourceId || "");
      if (!this.destroyed && this.data.job?.id === job.id) showSwaps(this, breakdown);
    } catch {
      // Not read (network): said as such, with 重新读取; 生成同款 still
      // works, the server reads the breakdown itself.
      this.breakdown = undefined;
      if (!this.destroyed && this.data.job?.id === job.id) {
        this.setData({ swapLoaded: true, breakdownUnread: true, breakdownMissing: false, swaps: [], mainKept: "" });
        void this.refreshRemake(true);
      }
    }
  },
  async reloadSwaps(this: SwapPage) {
    if (remakeBusy(this.data)) return;
    if (this.dirtyDraft && !(await allowDraftChange(this))) return;
    this.setData({ swapLoaded: false, breakdownUnread: false });
    void swapHandlers.loadSwaps.call(this);
  },
  // Without a breakdown 生成同款 has only the title to go on: run it again.
  async retryBreakdown(this: SwapPage) {
    const job = this.data.job;
    if (!job?.resultAssetId || remakeBusy(this.data)) return;
    if (this.dirtyDraft && !(await allowDraftChange(this))) return;
    this.setData({ rebreaking: true });
    try {
      const breakdown = await rerunBreakdown(job.input.sourceId || "", job.resultAssetId, () => !this.destroyed);
      if (this.destroyed) return;
      if (!breakdown) throw new Error("原视频还是没有拆解成功，可稍后再试");
      this.setData({ rebreaking: false });
      showSwaps(this, breakdown);
      if (!usableBreakdown(breakdown)) error(new Error("重新拆解完成，但仍没认出可替换的人物或商品"));
    } catch (e) {
      if (!this.destroyed) error(e);
    } finally {
      if (!this.destroyed) this.setData({ rebreaking: false });
    }
  },
  addGenericPicture(this: SwapPage) {
    return pickPicture(this);
  },
  async removeGenericPicture(this: SwapPage, e: WechatMiniprogram.TouchEvent) {
    if (remakeBusy(this.data)) return;
    if (this.dirtyDraft && !(await allowDraftChange(this))) return;
    const id = String(e.currentTarget.dataset.id || "");
    this.setData({ assets: this.data.assets.filter((a) => a.id !== id) });
    void this.refreshRemake();
  },
  // The subject's slot: pick a picture from the phone; it replaces this subject.
  uploadSwap(this: SwapPage, e: WechatMiniprogram.TouchEvent) {
    return pickPicture(this, Number(e.currentTarget.dataset.index));
  },
  // × on the slot: the subject stays as in the original.
  async clearSwap(this: SwapPage, e: WechatMiniprogram.TouchEvent) {
    const index = Number(e.currentTarget.dataset.index);
    if (remakeBusy(this.data)) return;
    if (this.dirtyDraft && !(await allowDraftChange(this))) return;
    const rows = this.data.swaps.map((r, i) => (i === index ? { ...r, pick: "" } : r));
    const assets = this.data.assets.filter((a) => rows.some((r) => r.pick === a.id));
    this.setData({ assets, swaps: rows, mainKept: mainKept(rows) });
    void this.refreshRemake();
  },
};
