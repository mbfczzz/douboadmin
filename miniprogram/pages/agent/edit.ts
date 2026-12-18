import type { Job } from "../../services/types";
import { error } from "../../utils/api";
import { reopenPrompt } from "./draft-labels";
import { dropDraft, draftFor } from "./materials";
import { snapshot, finishEdit } from "./drafts";

// 编辑: a sent question comes back into the input box (with its
// attachments); sending it asks again as a new turn that revises the old
// one, which then leaves the conversation the model sees.
type Suggestions = {
  data: { prompt: string; busy: boolean; limit: number; undoQuick: boolean };
  previousText: string;
  setData(data: Record<string, unknown>): void;
  refreshChatPrice(delay?: number): Promise<void>;
};
type Page = Parameters<typeof finishEdit>[0] & Parameters<typeof dropDraft>[0] & {
  data: { voiceBusy?: boolean };
  history: Job[];
};

export const editHandlers = {
  previousText: "",
  quick(this: Suggestions, e: WechatMiniprogram.TouchEvent) {
    const value = String(e.currentTarget.dataset.value || ""), before = this.data.prompt;
    if (!value || this.data.busy || before.trim().endsWith(value)) return;
    const prompt = before.trim() ? before.replace(/\s+$/, "") + " " + value : value;
    if (Array.from(prompt).length > this.data.limit) return error(new Error("内容过长，已保留原稿"));
    this.previousText = before;
    this.setData({ prompt, undoQuick: !!before, mentionOpen: false });
    void this.refreshChatPrice(250);
  },
  undoSuggestion(this: Suggestions) {
    if (!this.data.undoQuick || this.data.busy) return;
    this.setData({ prompt: this.previousText, undoQuick: false });
    void this.refreshChatPrice(250);
  },

  editMessage(this: Page, e: WechatMiniprogram.TouchEvent) {
    if (this.data.busy || this.data.uploading || this.data.voiceBusy) return;
    const id = String(e.currentTarget.dataset.id || "").replace(/u$/, ""); // the user message id is job id + "u"
    const job = this.history.find((j) => j.id === id);
    if (!job) return;
    if (this.data.editing === id) return;
    if (!this.data.editing) this.original = snapshot(this);
    else void dropDraft(this);
    const assets = job.input.assets || [];
    // Its pictures and videos come back too, in the order it sent them.
    const attached = assets.map((a) => this.data.materials.find((m) => m.id === a)).filter((m) => m !== undefined);
    const prompt = reopenPrompt(job.input.prompt, attached);
    const draft = draftFor(attached, this.data.materials, attached, prompt);
    this.setData({ prompt, ...draft, editing: id, undoQuick: false, mentionOpen: false });
    void this.refreshChatPrice?.(150);
    if (attached.length < assets.length) error(new Error(`有 ${assets.length - attached.length} 个附件已从项目移除，需要的话请重新上传`));
  },
  cancelEdit(this: Page) {
    if (this.data.busy) return;
    void dropDraft(this);
    finishEdit(this);
  },
};
