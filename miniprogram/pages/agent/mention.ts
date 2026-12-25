import { resolvePrompt, withoutPrior } from "./context-refs";
import type { SourceContext } from "./context-refs";
import { normalizeRefs } from "../../utils/agent-plan";
import { error } from "../../utils/api";
import { caretAfter } from "../../utils/prompt-delta";
import type { Input } from "../../services/types";
import type { Labelled } from "./materials";
import { openMention, picked } from "../../utils/mention-position";
import type { MentionHost } from "../../utils/mention-position";

export type Composer = MentionHost & {
  data: { limit: number };
  refreshChatPrice?(delay: number): Promise<void>;
};

// The picker uses this draft's attachments, with the project labels.
type Page = Composer & {
  data: { attached: Labelled[] };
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

// Files sent without a word are for the plan above, or what the last reply
// asked for (its 上传…), else to be looked at.
export function unsaid({ attached, messages = [] }: Pick<SourceContext, "messages"> & { attached: Labelled[] }, forPlan = false) {
  const last = messages[messages.length - 1], video = attached.some((m) => !m.isImage && !m.isAudio), image = attached.some((m) => m.isImage);
  if (forPlan && last?.plan) return "参考图换成这张";
  if (last?.next?.some((t) => t.startsWith("上传"))) return "按刚才说的，就用这" + (video ? "段视频" : image ? "张图" : "段音频");
  return video ? "分析这个视频" : image ? "分析这张图片" : "";
}

export function sendText(data: Omit<SourceContext,"attached"|"materials"> & {attached: Labelled[];materials:Labelled[]}, old?:Input) {
  if(!currentMentions({...data,prompt:withoutPrior(data.prompt)},old))return;
  if(!data.prompt.trim()){
    const words=unsaid(data);
    if(words)return words;
    error(new Error(data.attached.length?"说说这段音频怎么用，例如做背景音乐或口播":"请输入要发送的内容"));
    return;
  }
  const {prompt,issue}=resolvePrompt(data);
  if(issue){error(new Error(issue));return}
  return prompt;
}

// Only one newly inserted marker counts. Pasted links, replacements and
// markers already in the draft must not open either picker.
function typedMarker(before: string, text: string, cursor?: number) {
  if (text.length !== before.length + 1) return 0;
  const match = (i: number) => i > 0 && /[@＠/／]/.test(text[i - 1]) && text.slice(0, i - 1) + text.slice(i) === before ? i : 0;
  return match(cursor || 0) || match(caretAfter(before, text));
}

export function closeKeyboard(page: Composer, slash = false) {
  const composer = page.selectComponent?.("#composer");
  // A slash is a command. Redraw the original text and inline images
  // because the parent value is unchanged and won't refresh the editor.
  composer?.close?.();
  if (slash) composer?.render?.();
  wx.hideKeyboard?.({ fail() {} });
  page.setData({ mentionOpen: false, typing: false });
}

export const mentionHandlers = {
  holdMentionTap() {},
  input(this: Page, e: WechatMiniprogram.Input) {
    const before = this.data.prompt, text = e.detail.value;
    if (!this.visible || this.destroyed || before === text) return;
    const cursor = typedMarker(before, text, e.detail.cursor);
    const slash = cursor > 0 && /[/／]/.test(text[cursor - 1]);
    if (slash && (cursor === 1 || /\s/.test(text[cursor - 2])) && this.openSkills()) {
      closeKeyboard(this, true);
      return;
    }
    this.setData({ prompt: text, undoQuick: false, mentionOpen: false });
    void this.refreshChatPrice?.(400);
    if (cursor && !slash) openMention(this, cursor);
  },
  pickMention(this: Page, e: WechatMiniprogram.TouchEvent) {
    const prompt = picked(this, this.data.limit, e.currentTarget.dataset.id);
    if (!prompt) return mentionHandlers.closeMention.call(this);
    this.setData({ prompt, undoQuick: false, mentionOpen: false });
    void this.refreshChatPrice?.(200);
  },
  // × on the list, or typing on: the "@" stays as typed.
  closeMention(this: Page) {
    if (!this.data.mentionOpen) return;
    this.setData({ mentionOpen: false });
  },
};
