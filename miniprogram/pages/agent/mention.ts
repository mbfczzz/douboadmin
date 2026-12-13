import { normalizeRefs } from "../../utils/agent-plan";
import { error } from "../../utils/api";
import { caretAfter } from "../../utils/prompt-delta";
import type { Input } from "../../services/types";
import type { Labelled } from "./materials";

// The picker uses this draft's attachments, keeping their project labels.
type Page = {
  data: { prompt: string; attached: Labelled[]; limit: number; mentionOpen: boolean };
  mentionAt?: { text: string; cursor: number }; // where the "@" was typed
  setData(data: Record<string, unknown>): void;
  selectComponent?(id: string): { close?(): void; render?(): void } | null;
  refreshChatPrice?(delay: number): Promise<void>;
  openSkills(): boolean;
};

const labels = (text: string) => (normalizeRefs(text).match(/[@＠]\s*(?:图片?|视频|音频)\s*(?:[\d０-９]+|[一二三四五六七八九十]+)/g) || [])
  .map((ref) => ref.slice(1).replace(/\s/g, ""));

// Older turns could name a project file without sending it to the chat
// model. Only the original turn may retain that text-only reference.
export function currentMentions({ prompt, attached, materials }: { prompt: string; attached: Labelled[]; materials: Labelled[] }, old?: Input) {
  const prior = old && labels(old.prompt);
  for (const label of labels(prompt)) {
    if (!attached.some((m) => m.label === label)) {
      const file = prior?.includes(label) && materials.find((m) => m.label === label);
      if (file && !old?.assets?.includes(file.id)) continue;
      error(new Error(label + "不在本条消息中，请添加素材后重新引用"));
      return false;
    }
  }
  return true;
}

// Only one newly inserted marker counts. Pasted links, replacements and
// markers already in the draft must not open either picker.
function typedMarker(before: string, text: string, cursor?: number) {
  if (text.length !== before.length + 1) return 0;
  const fits = (at: number) => at > 0 && /[@＠/／]/.test(text.charAt(at - 1)) && text.slice(0, at - 1) + text.slice(at) === before;
  if (cursor !== undefined && fits(cursor)) return cursor;
  const at = caretAfter(before, text);
  return fits(at) ? at : 0;
}

function closeKeyboard(page: Page, restore = false) {
  const composer = page.selectComponent?.("#composer");
  // A slash is a command. Redraw the original text and inline images
  // because the parent value is unchanged and won't refresh the editor.
  if (restore) composer?.render?.();
  composer?.close?.();
  wx.hideKeyboard?.({ fail() {} });
}

export const mentionHandlers = {
  input(this: Page, e: WechatMiniprogram.Input) {
    const before = this.data.prompt, text = e.detail.value;
    if (this.data.mentionOpen) mentionHandlers.closeMention.call(this);
    const cursor = typedMarker(before, text, e.detail.cursor);
    const slash = cursor > 0 && /[/／]/.test(text[cursor - 1]);
    if (slash && (cursor === 1 || /\s/.test(text[cursor - 2])) && this.openSkills()) {
      closeKeyboard(this, true);
      return;
    }
    this.setData({ prompt: text, undoQuick: false });
    void this.refreshChatPrice?.(400);
    if (!cursor || slash) return;
    if (!this.data.attached.length) {
      wx.showToast({ title: "请先添加素材", icon: "none" });
      return;
    }
    this.mentionAt = { text, cursor };
    // The keyboard closes first, so the list does not move under the tap.
    closeKeyboard(this);
    this.setData({ mentionOpen: true });
  },
  pickMention(this: Page, e: WechatMiniprogram.TouchEvent) {
    const at = this.mentionAt;
    const m = this.data.attached.find((a) => a.id === e.currentTarget.dataset.id);
    if (!this.data.mentionOpen) return;
    mentionHandlers.closeMention.call(this);
    if (!at || !m || this.data.prompt !== at.text) return; // changed meanwhile
    // "＠" becomes "@" so the Agent reads a standard reference.
    const head = at.text.slice(0, at.cursor - 1) + "@" + m.label + " ";
    const prompt = head + at.text.slice(at.cursor);
    if (Array.from(prompt).length > this.data.limit) {
      wx.showToast({ title: "引用后超出字数限制", icon: "none" });
      return;
    }
    this.setData({ prompt, undoQuick: false });
    void this.refreshChatPrice?.(200);
  },
  // × on the list, or typing on: the "@" stays as typed.
  closeMention(this: Page) {
    this.mentionAt = undefined;
    this.setData({ mentionOpen: false });
  },
};
