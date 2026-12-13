import type { VisibleEditor } from "./editor-types";
import { openMention, picked, withMention } from "../../utils/mention-position";
import { clearMentions, removeMention } from "../../utils/mention-text";

export { clearMentions };

// Typing "@" opens a caret-adjacent picker of the uploaded images and videos;
// picking one inserts "@图片N " / "@视频N " at the cursor (numbered per kind,
// in strip order, as on task detail). A snapshot guards against stale picks.
type Asset = VisibleEditor["data"]["assets"][number];

export function cancelMention(page: VisibleEditor) {
  if (!page.visible || page.destroyed) page.setData({ promptFocus: false, keyboardHeight: 0 });
  if (page.data.mentionOpen) page.setData({ mentionOpen: false, mentionReady: false, mentionPrefix: "" });
}

export function chooseMention(page: VisibleEditor, cursor: number) {
  if (page.visible && !page.destroyed && !page.data.busy && /[@＠]/.test(page.data.prompt[cursor - 1]))
    openMention(page, cursor);
  else cancelMention(page);
}

export function pickMention(page: VisibleEditor, index: number, id?: string) {
  const prompt = picked(page, page.data.maxPromptChars, id, index);
  cancelMention(page);
  if (prompt) page.setData({ prompt, hasPrompt: true });
}

// Appends a mention at the end of the prompt (used from the image viewer).
export function appendMention(page: VisibleEditor, label: string) {
  const base = page.data.prompt;
  const text = base + (base && !/\s$/.test(base) ? " @" : "@");
  const prompt = withMention(text, text.length, label, page.data.maxPromptChars);
  if (prompt) page.setData({ prompt, hasPrompt: true });
  return !!prompt;
}

// The prompt without the removed reference's mention; later ones of the same
// kind shift down.
export function promptWithout(text: string, assets: Asset[], id: string) {
  const asset = assets.find((a) => a.id === id);
  if (!asset) return text;
  // @音频N comes with an Agent plan (去编辑页精调); 创作 itself names none.
  const kind = (a: Asset) => (a.isImage ? "图片" : a.isVideo ? "视频" : a.data.type.startsWith("audio/") ? "音频" : "");
  const word = kind(asset);
  if (!word) return text;
  const same = assets.filter((a) => kind(a) === word);
  return removeMention(text, word, same.findIndex((a) => a.id === id) + 1);
}
