import type { VisibleEditor, ReferenceEditor } from "./editor-types";
import { pickMention, appendMention, cancelMention } from "./mentions";
import { openReferencePreview, closeViewer } from "./reference-preview";
import { positionMention } from "./mention-position";
import { replaceReference, removeOrReplace } from "./replace";
import { playVideo } from "../../utils/play-video";
import { addWorkReferences } from "../../services/creation/work-references";
import { addAudio, useRecording, reviewAudio } from "../../services/creation/record-reference";

type Editor = VisibleEditor & ReferenceEditor & { removeAsset(id: string): void };
type Tap = WechatMiniprogram.TouchEvent;
type Detail = WechatMiniprogram.CustomEvent<{ id: string }>;
const imageNumber = (page: Editor, id: string) =>
  page.data.assets.filter((a) => a.isImage).findIndex((a) => a.id === id) + 1;

// Handlers for the @ picker sheet and the reference viewer, spread into
// the create page so the page file keeps to layout and form logic.
export const referenceHandlers = {
  onPageScroll(this: Editor) { if (this.data.mentionOpen) positionMention(this); },
  holdMentionTap() {},
  // 从我的作品选择 in the 添加参考 sheet.
  pickWorks(this: Editor) { return addWorkReferences(this); },
  // The 音频 tile: 录音 or a file; the 录音 sheet's 使用 and close.
  addAudio(this: Editor) { return addAudio(this); },
  useRecording(this: Editor, e: WechatMiniprogram.CustomEvent<{ path: string; duration: number }>) { return useRecording(this, e.detail); },
  closeRecord(this: Editor) { this.setData({ recordOpen: false, recordSrc: "", recordReplace: "" }); },
  // Typing again closes an open @ picker.
  focusPrompt(this: Editor) { cancelMention(this); this.setData({ promptFocus: true }); },
  blurPrompt(this: Editor) { this.setData({ promptFocus: false }); },
  // The @ picker opens with the keyboard closed, so a closing keyboard keeps it.
  promptKeyboard(this: Editor, e: WechatMiniprogram.CustomEvent<{ height: number }>) {
    this.setData({ keyboardHeight: Math.max(0, e.detail.height) });
    if (this.data.mentionOpen) positionMention(this);
  },
  // Images open the in-page viewer (引用 / 替换 / 删除); videos play on the
  // plugin's page; audio plays in the 录音 sheet (试听, 重录).
  previewReference(this: Editor, e: Tap) {
    const asset = this.data.assets.find((a) => a.id === e.currentTarget.dataset.id);
    if (asset?.isVideo) playVideo(this, asset.data.url, "参考视频");
    else if (asset && !asset.isImage) reviewAudio(this, asset.id);
    else void openReferencePreview(this, e.currentTarget.dataset.id);
  },
  pickMention(this: Editor, e: Tap) {
    pickMention(this, Number(e.currentTarget.dataset.index));
  },
  closeMention(this: Editor) {
    cancelMention(this);
  },
  closeViewer(this: Editor) {
    closeViewer(this);
  },
  viewerMention(this: Editor, e: Detail) {
    const number = imageNumber(this, e.detail.id);
    if (number && appendMention(this, "图片" + number)) {
      closeViewer(this);
      wx.showToast({ title: `已引用图片${number}`, icon: "none" });
    }
  },
  viewerReplace(this: Editor, e: Detail) {
    closeViewer(this);
    return replaceReference(this, e.detail.id);
  },
  viewerRemove(this: Editor, e: Detail) {
    closeViewer(this);
    return removeOrReplace(this, e.detail.id);
  },
};
