import { draftKey } from "./remember";
import { draftFor } from "./materials";
import type { Labelled } from "./materials";

type FileRef = Pick<Labelled,"id"|"label"|"fresh">;
type Draft = { prompt: string; files: FileRef[]; editing: string };
type Saved = { current: Draft; original?: Draft };
type Page = {
  data: { session: {id:string} | null; attached: Labelled[]; prompt: string; editing: string; materials: Labelled[] };
  account?: string;
  homeDraftKey?: string;
  original?: Draft;
  refreshChatPrice?(delay?: number): Promise<void>;
  setData(data: Record<string, unknown>): void;
};

// Keep no signed URLs in storage. Reconnect IDs only to fresh project files.
export function snapshot(page: Page): Draft {
  const { prompt, attached, editing } = page.data;
  return { prompt, editing, files: attached.map(({id,label,fresh}) => ({id,label,fresh})) };
}

export function saveDraft(page: Page) {
  const { session, prompt } = page.data;
  const k = draftKey(session?.id || "new", page.account);
  // The project list may be ready before a remembered project has opened.
  if (!k || (!session && !prompt && page.homeDraftKey !== k)) return;
  const current = snapshot(page);
  try {
    if (current.prompt || current.files.length || current.editing) {
      wx.setStorageSync(k, { current, original: page.original });
    } else wx.removeStorageSync(k);
    if (!session) page.homeDraftKey = k;
  } catch {
    wx.showToast({ title: "草稿未保存，设备空间不足", icon: "none" });
  }
}

export function forgetDraft(id: string) {
  const k = draftKey(id);
  if (k) wx.removeStorageSync(k);
}

function restore(saved: Draft | undefined, materials: Labelled[]) {
  if (typeof saved?.prompt !== "string" || !Array.isArray(saved.files) || saved.files.some(f => !f?.id || !f.label))
    return { prompt: "", editing: "", attached: [] };
  const { prompt, files, editing } = saved;
  const update = draftFor(files, materials, files, prompt);
  if (files.length !== update.attached.length) wx.showToast({ title: "部分草稿素材已失效，请检查", icon: "none" });
  return { prompt, editing: typeof editing === "string" ? editing : "", ...update };
}

export function resumeDraft(page: Page, id: string, materials: Labelled[]) {
  const k = draftKey(id);
  // A refresh of the same home must respect edits, including a cleared input.
  if (id === "new" && !page.data.session && k && page.homeDraftKey === k) return {};
  page.homeDraftKey = id === "new" ? k : undefined;
  const saved = k ? wx.getStorageSync(k) as Saved | undefined : undefined;
  page.original = saved?.original;
  return { ...restore(saved?.current, materials), mentionOpen: false, undoQuick: false };
}

export function finishEdit(page: Page) {
  page.setData({ ...restore(page.original, page.data.materials), undoQuick: false, mentionOpen: false });
  page.original = undefined;
  saveDraft(page);
  void page.refreshChatPrice?.();
}

export type DraftState = Draft;
