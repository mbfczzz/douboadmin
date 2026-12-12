import { chooseReferenceFiles, chooseReferenceFile, upload, cancelled, error } from "../../utils/api";
import { pickAudio, listen } from "./audio";
import type { AudioLimit } from "./audio";
import { chooseSource, pickWorks } from "../../utils/work-picker";
import { createSession, updateSession, sessionDetail } from "../../services/agent";
import type { SessionDetail } from "../../services/agent";
import { editorAsset } from "../../utils/editor-assets";
import { MAX_MATERIALS, MAX_ATTACHED } from "./constants";
import { remember } from "./remember";
import { removeMention } from "../../utils/mention-text";
import { playVideo } from "../../utils/play-video";
import { saveVideo } from "../../utils/save-video";

// Pictures, videos and audio are attached to the message being written and
// go with that message only. Each upload is also kept on the project, numbered
// per type (图片3, 视频1, 音频1), so plans can still say @图片3 and generate with it.
type Material = ReturnType<typeof editorAsset>;
// fresh: uploaded for the message being written (not yet named by any plan);
// mentioned: brought along by an @ pick (mention.ts).
export type Labelled = Material & { label: string; fresh?: boolean; mentioned?: boolean };
type Page = {
  data: {
    session: SessionDetail | null; materials: Labelled[]; attached: Labelled[]; uploading: boolean;
    skills: unknown[]; prompt?: string; audio?: AudioLimit; starting?: boolean; choosing?: boolean; busy?: boolean;
  };
  destroyed: boolean;
  setData(data: Record<string, unknown>): void;
  priceLatest?(): Promise<void>;
  load?(force?: boolean): Promise<void>;
  inspectRemake?(): void;
};

export function materialLabels(materials: Material[]): Labelled[] {
  const counts = { 图片: 0, 视频: 0, 音频: 0 };
  const word = (m: Material) => (m.isImage ? "图片" : m.isAudio ? "音频" : "视频");
  return materials.map((m) => ({ ...m, label: word(m) + ++counts[word(m)] }));
}

// Labels, a label -> picture map the plan cards read (videos: cover), and an
// id -> file map the sent messages show their attachments from.
export function materialData(list: Material[]) {
  const materials = materialLabels(list);
  const thumbs: Record<string, string> = {};
  const files: Record<string, { label: string; thumb: string; video: boolean; audio: boolean }> = {};
  for (const m of materials) {
    const thumb = (m.isImage ? m.data.thumbnailUrl || m.data.url : m.data.thumbnailUrl) || ""; // small: a scaled picture, not the original; audio: none
    thumbs[m.label] = thumb;
    files[m.id] = { label: m.label, thumb, video: !m.isImage && !m.isAudio, audio: !!m.isAudio };
  }
  return { materials, thumbs, files };
}

// Saves the project's materials, one change after another: each change is
// applied to the list as the page has it when its turn comes (taps in quick
// succession), and the draft's attachments are relabelled as they are when
// the save returns (an 编辑 meanwhile is kept), edit applied to them.
type Saving = { saving?: Promise<unknown> };
function save(page: Page, s: SessionDetail, change: (m: Material[]) => Material[], edit: (a: Labelled[]) => Labelled[] = (a) => a) {
  const run = async () => {
    if (page.data.session?.id !== s.id) return; // switched before its turn: another project's list
    const base = page.data.materials, materials = change(base);
    const row = await updateSession(s.id, page.data.session?.version ?? s.version, { assets: materials.map((m) => m.id) }, base.map((m) => m.id));
    // Merged with another device's change: number from the project's list as saved.
    let list = materials;
    if (row.data.assets.join() !== materials.map((m) => m.id).join()) {
      const known = new Map(materials.map((m) => [m.id, m]));
      list = (await sessionDetail(s.id)).assets.map((a) => known.get(a.id) || editorAsset(a));
    }
    if (page.destroyed || page.data.session?.id !== s.id) return; // switched project meanwhile
    const data = materialData(list);
    const attached: Labelled[] = [];
    for (const a of edit(page.data.attached)) {
      const m = data.materials.find((x) => x.id === a.id);
      if (m) attached.push({ ...m, fresh: a.fresh, mentioned: a.mentioned });
    }
    page.setData({ session: { ...page.data.session!, version: row.version, data: row.data }, ...data, attached });
    void page.priceLatest?.(); // a material can change which model the plan uses
  };
  const self = page as unknown as Saving;
  const next = (self.saving || Promise.resolve()).catch(() => undefined).then(run);
  self.saving = next;
  return next;
}

export const materialHandlers = {
  async addMaterial(this: Page, e: WechatMiniprogram.TouchEvent) {
    if (this.data.uploading || this.data.starting || this.data.choosing || this.data.busy) return;
    const room = Math.min(MAX_ATTACHED - this.data.attached.length, MAX_MATERIALS - this.data.materials.length);
    if (room <= 0) return error(new Error(this.data.attached.length >= MAX_ATTACHED ? `每条消息最多 ${MAX_ATTACHED} 个素材` : `每个项目最多 ${MAX_MATERIALS} 个素材`));
    this.setData({ uploading: true });
    try {
      const asked = e.currentTarget.dataset.kind;
      if (asked === "audio") {
        const files = await pickAudio(this); // 录音 comes back by its 使用 (recorded)
        if (files) await join(this, [], files);
        return;
      }
      const kind = asked === "video" ? "video" : "image";
      const source = await chooseSource(kind === "video" ? "视频" : "图片，可多选");
      if (!source) return;
      // 我的作品: made before, nothing to upload (none the project has already).
      const picked = source === "works" ? await pickWorks(this, [kind], room, {}, this.data.materials.map((m) => m.id)) : [];
      const works = picked.filter((r) => !this.data.materials.some((m) => m.id === r.id));
      if (picked.length && !works.length) return void wx.showToast({ title: "已在本项目素材中，可直接 @ 引用", icon: "none" });
      if (source === "works" && !works.length) return;
      const files = source === "album" ? await chooseReferenceFiles(kind, room) : []; // pictures several at a time
      await join(this, works.map(editorAsset), files);
      if (kind === "video" && !this.destroyed) this.inspectRemake?.();
    } catch (err) {
      if (!cancelled(err) && !this.destroyed) error(err);
    } finally {
      if (!this.destroyed) this.setData({ uploading: false });
    }
  },
  // × on an attachment: it leaves the message. One uploaded for this draft
  // also leaves the project; one an edited question brought back stays
  // (plans may name it, and removing it would renumber the rest).
  async detach(this: Page, e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id as string;
    const gone = this.data.attached.find((m) => m.id === id);
    const attached = this.data.attached.filter((m) => m.id !== id);
    this.setData({ attached, remakeSelection: null, remakeSummary: "" });
    const session = this.data.session;
    if (!gone?.fresh || !session) return;
    try {
      // Later ones of its kind move up a number: so do their @ in the draft.
      let label = "";
      await save(this, session, (m) => {
        label = materialLabels(m).find((x) => x.id === id)?.label || "";
        return m.filter((x) => x.id !== id);
      });
      if (label && !this.destroyed && this.data.session?.id === session.id) {
        const prompt = removeMention(this.data.prompt || "", label.slice(0, 2) as "图片" | "视频" | "音频", Number(label.slice(2)));
        if (prompt !== this.data.prompt) this.setData({ prompt, mentionOpen: false }); // an open @ list was for the old text
      }
    } catch (err) {
      error(err);
    }
  },
  // 录音's 使用: the recording joins as a chosen file would.
  async useRecording(this: Page, e: WechatMiniprogram.CustomEvent<{ path: string }>) {
    this.setData({ recordOpen: false, recordSrc: "" });
    if (this.data.uploading) return;
    // As the 音频 button checked (a message or the project may have filled meanwhile).
    if (this.data.attached.length >= MAX_ATTACHED) return error(new Error(`每条消息最多 ${MAX_ATTACHED} 个素材`));
    if (this.data.materials.length >= MAX_MATERIALS) return error(new Error(`每个项目最多 ${MAX_MATERIALS} 个素材`));
    this.setData({ uploading: true });
    try {
      await join(this, [], [e.detail]);
    } catch (err) {
      if (!this.destroyed) error(err);
    } finally {
      if (!this.destroyed) this.setData({ uploading: false });
    }
  },
  closeRecord(this: Page) {
    this.setData({ recordOpen: false, recordSrc: "" });
  },
  // Tap on a draft attachment: 查看 (试听) or 替换.
  attachAction(this: Page, e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id as string;
    const m = this.data.attached.find((x) => x.id === id);
    if (m?.isVideo) return videoAction(this, m, true);
    wx.showActionSheet({
      itemList: [m?.isAudio ? "试听" : "查看", "替换"],
      success: (r) => (r.tapIndex === 0 ? materialHandlers.previewMaterial.call(this, e) : void replaceAttachment(this, id)),
    });
  },
  // Tap shows a material full screen (an attachment, or one in a sent
  // message); a video can also be saved to the album.
  previewMaterial(this: Page, e: WechatMiniprogram.TouchEvent) {
    const m = this.data.materials.find((x) => x.id === e.currentTarget.dataset.id);
    if (!m) return;
    if (m.isImage) wx.previewImage({ urls: [m.data.url], current: m.data.url });
    else if (m.isAudio) listen(this, m);
    else videoAction(this, m, false);
  },
};

function videoAction(page: Page, m: Labelled, replaceable: boolean) {
  wx.showActionSheet({
    itemList: replaceable ? ["播放", "保存到相册", "替换"] : ["播放", "保存到相册"],
    success: (r) => {
      if (r.tapIndex === 0) playVideo(page, m.data.url, m.label);
      else if (r.tapIndex === 1) void saveVideo(m.id);
      else void replaceAttachment(page, m.id);
    },
  });
}

// New materials join the project and the message being written: works as
// they are, files uploaded each on its own (one failing keeps the others).
// As with videos, a length is not judged here: the Agent is told each one's
// length and the models' limits, and 确认生成 checks the model it uses.
// A first one starts a project.
export async function join(page: Page, works: Material[], files: { path: string }[]) {
  if (!page.data.session) {
    const row = await createSession("general"); // a first upload starts a free project
    remember(row.id); // and is the one shown next visit
    page.setData({ session: { ...row, assets: [] } });
    void page.load?.(true);
  }
  const session = page.data.session!; // the project the files are for, even if the user switches
  const added: Material[] = [...works];
  let failed = 0;
  for (const file of files) {
    try {
      added.push(editorAsset(await upload(file.path)));
    } catch {
      failed++;
    }
  }
  if (page.destroyed) return;
  if (page.data.session?.id !== session.id) return error(new Error("已切换项目，刚才的素材没有加入，请重新添加"));
  if (added.length) await save(page, session, (m) => [...m, ...added], (a) => [...a, ...added.map((m) => ({ ...m, label: "", fresh: true }))]);
  if (failed) error(new Error(`${failed} 个素材上传失败，请重新添加`));
}

// A draft given up for 编辑 or 取消: files uploaded only for it leave the
// project again (they would shift the numbering and fill the limit).
export async function dropDraft(page: Page) {
  const fresh = page.data.attached.filter((m) => m.fresh);
  if (!fresh.length || !page.data.session) return;
  try {
    await save(page, page.data.session, (m) => m.filter((x) => !fresh.some((f) => f.id === x.id)));
  } catch {
    // they stay in the project; nothing else is affected
  }
}

// 替换 a draft attachment. One uploaded for this draft keeps its place and
// number (图片3 stays 图片3); one an edited question brought back may be named
// by earlier plans and messages, so the new file joins as the next number.
async function replaceAttachment(page: Page, id: string) {
  const old = page.data.attached.find((m) => m.id === id);
  if (!old || page.data.uploading || !page.data.session) return;
  if (!old.fresh && page.data.materials.length >= MAX_MATERIALS) return error(new Error(`每个项目最多 ${MAX_MATERIALS} 个素材`));
  page.setData({ uploading: true });
  try {
    const session = page.data.session;
    const [file] = old.isAudio ? [await chooseReferenceFile("audio")] : await chooseReferenceFiles(old.isImage ? "image" : "video", 1);
    const row = editorAsset(await upload(file.path));
    if (page.destroyed || page.data.session?.id !== session.id || !page.data.attached.some((m) => m.id === id)) return;
    const was = page.data.attached.find((m) => m.id === id)?.label || "";
    await save(page, page.data.session, (m) => (old.fresh ? m.map((x) => (x.id === id ? row : x)) : [...m, row]), (a) => a.map((m) => (m.id === id ? { ...row, label: "", fresh: true } : m)));
    const label = page.data.attached.find((m) => m.id === row.id)?.label;
    // The new file joined as the next number: the draft's @ to the old one follows it.
    if (!old.fresh && was && label && page.data.session?.id === session.id) {
      const prompt = (page.data.prompt || "").replace(new RegExp(`[@＠]${was}(?!\\d)`, "g"), "@" + label);
      if (prompt !== page.data.prompt) page.setData({ prompt, mentionOpen: false });
    }
    if (page.destroyed || page.data.session?.id !== session.id) return;
    page.setData({ remakeSelection: null, remakeSummary: "" });
    wx.showToast({ title: old.fresh ? `已替换${label || ""}` : `已换成${label || "新素材"}`, icon: "none" });
    if (old.isVideo && !page.destroyed) page.inspectRemake?.();
  } catch (err) {
    if (!cancelled(err) && !page.destroyed) error(err);
  } finally {
    if (!page.destroyed) page.setData({ uploading: false });
  }
}

