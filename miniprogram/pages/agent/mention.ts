import { MAX_ATTACHED } from "./constants";
import type { Labelled } from "./materials";

// Typing "@" in the composer opens the project's materials under their
// project numbers (图片3, 视频1: the ones plans use); a pick writes "@图片3 "
// at the cursor, which the composer shows as its thumbnail. A picture a picture-reading model can see also goes with
// the message (mentioned), so the model looks at what is meant; once its
// @图片3 is gone it leaves again (attached ones all go into the plan).
type Page = {
  data: { prompt: string; materials: Labelled[]; attached: Labelled[]; sees: boolean; limit: number; mentionOpen: boolean };
  mentionAt?: { text: string; cursor: number }; // where the "@" was typed
  setData(data: Record<string, unknown>): void;
  selectComponent?(id: string): { close?(): void } | null;
};

// "@图片3" in text (not the start of "@图片30").
export const named = (text: string, label: string) => new RegExp(`[@＠]${label}(?!\\d)`).test(text);

// The attachments that stay with text: an @-brought picture only while named.
export const namedOnly = (attached: Labelled[], text: string) => attached.filter((a) => !a.mentioned || named(text, a.label));

const isAt = (c = "") => c === "@" || c === "＠"; // a Chinese keyboard may type ＠

// Where one "@" was just typed into before (the caret after it), else 0. The
// caret the composer reports is used when it agrees; it may give none.
function typedAt(before: string, text: string, cursor?: number) {
  if (text.length !== before.length + 1) return 0;
  const fits = (at: number) => at > 0 && isAt(text[at - 1]) && text.slice(0, at - 1) + text.slice(at) === before;
  if (cursor !== undefined && fits(cursor)) return cursor;
  let i = 0;
  while (i < before.length && text[i] === before[i]) i++;
  return fits(i + 1) ? i + 1 : 0;
}

export const mentionHandlers = {
  input(this: Page, e: WechatMiniprogram.Input) {
    const before = this.data.prompt, text = e.detail.value;
    const attached = namedOnly(this.data.attached, text);
    this.setData({ prompt: text, ...(attached.length < this.data.attached.length ? { attached } : {}) });
    if (this.data.mentionOpen) mentionHandlers.closeMention.call(this);
    const cursor = typedAt(before, text, e.detail.cursor); // not one pasted along or kept
    if (!cursor) return;
    if (!this.data.materials.length) {
      wx.showToast({ title: "请先添加素材", icon: "none" });
      return;
    }
    this.mentionAt = { text, cursor };
    // The keyboard closes first, so the list does not move under the tap.
    this.selectComponent?.("#composer")?.close?.();
    wx.hideKeyboard?.({ fail() {} });
    this.setData({ mentionOpen: true });
  },
  pickMention(this: Page, e: WechatMiniprogram.TouchEvent) {
    const at = this.mentionAt, m = this.data.materials[Number(e.currentTarget.dataset.index)];
    mentionHandlers.closeMention.call(this);
    if (!at || !m || this.data.prompt !== at.text) return; // changed meanwhile
    // "＠" becomes "@" so the Agent reads a standard reference.
    const head = at.text.slice(0, at.cursor - 1) + "@" + m.label + " ";
    const prompt = head + at.text.slice(at.cursor);
    if (Array.from(prompt).length > this.data.limit) {
      wx.showToast({ title: "引用后超出字数限制", icon: "none" });
      return;
    }
    const attached = this.data.attached;
    const shown = m.isImage && this.data.sees && !attached.some((a) => a.id === m.id);
    const room = attached.length < MAX_ATTACHED;
    if (shown && !room) wx.showToast({ title: `附件已满 ${MAX_ATTACHED} 个，${m.label}只引用名字`, icon: "none" });
    this.setData({ prompt, ...(shown && room ? { attached: [...attached, { ...m, mentioned: true }] } : {}) });
  },
  // × on the list, or typing on: the "@" stays as typed.
  closeMention(this: Page) {
    this.mentionAt = undefined;
    this.setData({ mentionOpen: false });
  },
};
