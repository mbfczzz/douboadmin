import { MAX_ATTACHED } from "./constants";
import type { Labelled } from "./materials";

// Typing "@" in the composer opens the project's materials under their
// project numbers (图片3, 视频1: the ones plans use); a pick writes "@图片3 "
// at the cursor. A picture a picture-reading model can see also goes with
// the message (mentioned), so the model looks at what is meant; once its
// @图片3 is deleted it leaves again (attached ones all go into the plan).
type Page = {
  data: { prompt: string; materials: Labelled[]; attached: Labelled[]; sees: boolean; limit: number; mentionOpen: boolean };
  mentionAt?: { text: string; cursor: number }; // where the "@" was typed
  setData(data: Record<string, unknown>): void;
};

// "@图片3" in text (not the start of "@图片30").
export const named = (text: string, label: string) => new RegExp(`[@＠]${label}(?!\\d)`).test(text);

export const mentionHandlers = {
  input(this: Page, e: WechatMiniprogram.Input) {
    const before = this.data.prompt, text = e.detail.value;
    const cursor = e.detail.cursor ?? text.length;
    const attached = this.data.attached.filter((a) => !a.mentioned || named(text, a.label));
    this.setData({ prompt: text, ...(attached.length < this.data.attached.length ? { attached } : {}) });
    if (this.data.mentionOpen) mentionHandlers.closeMention.call(this, false);
    // Only an "@" just typed (a Chinese keyboard may type ＠), not one pasted or kept.
    const typed = text.length === before.length + 1 && /[@＠]/.test(text[cursor - 1] || "") && text.slice(0, cursor - 1) + text.slice(cursor) === before;
    if (!typed) return;
    if (!this.data.materials.length) {
      wx.showToast({ title: "请先添加图片或视频", icon: "none" });
      return;
    }
    this.mentionAt = { text, cursor };
    // The keyboard closes first, so the list does not move under the tap.
    wx.hideKeyboard?.({ fail() {} });
    this.setData({ mentionOpen: true, focus: false });
  },
  pickMention(this: Page, e: WechatMiniprogram.TouchEvent) {
    const at = this.mentionAt, m = this.data.materials[Number(e.currentTarget.dataset.index)];
    mentionHandlers.closeMention.call(this, false);
    if (!at || !m || this.data.prompt !== at.text) return; // typed on meanwhile
    // "＠" becomes "@" so the Agent reads a standard reference.
    const head = at.text.slice(0, at.cursor - 1) + "@" + m.label + " ";
    const prompt = head + at.text.slice(at.cursor);
    if (prompt.length > this.data.limit) {
      wx.showToast({ title: "引用后超出字数限制", icon: "none" });
      return;
    }
    const attached = this.data.attached;
    const shown = m.isImage && this.data.sees && !attached.some((a) => a.id === m.id) && attached.length < MAX_ATTACHED;
    this.setData({ prompt, ...(shown ? { attached: [...attached, { ...m, mentioned: true }] } : {}) });
    this.setData({ cursor: head.length, focus: true }); // after the text, so the caret is not cut to its old length
  },
  // × on the list (the caret back after the "@"), or typing on: the "@" stays as typed.
  closeMention(this: Page, refocus: unknown = true) {
    const at = this.mentionAt;
    this.mentionAt = undefined;
    this.setData({ mentionOpen: false, ...(refocus === false ? {} : { focus: true, ...(at ? { cursor: at.cursor } : {}) }) });
  },
};
