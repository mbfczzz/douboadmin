import { normalizeRefs } from "../../utils/agent-plan";
import { chooseReferenceFiles, chooseReferenceFile, upload, cancelled, error } from "../../utils/api";
import { pickAudio, listen } from "./audio";
import type { AudioLimit } from "./audio";
import { chooseSource, pickWorks } from "../../utils/work-picker";
import { createSession, updateSession, sessionDetail } from "../../services/agent";
import type { SessionDetail } from "../../services/agent";
import { editorAsset } from "../../utils/editor-assets";
import { MAX_MATERIALS, MAX_ATTACHED } from "./constants";
import { remember } from "./remember";
import { collect } from "../../utils/compat";
import { playVideo } from "../../utils/play-video";
import { saveVideo } from "../../utils/save-video";

// Pictures, videos and audio are attached to the message being written and
// go with that message only. Each upload is also kept on the project, numbered
// per type (图片3, 视频1, 音频1), so plans can still say @图片3 and generate with it.
type Material = ReturnType<typeof editorAsset>;
// fresh: uploaded for the message being written (not yet named by any plan);
export type Labelled = Material & { label: string; fresh?: boolean };
type Page = {
  data: {
    session: SessionDetail | null; materials: Labelled[]; attached: Labelled[]; uploading: boolean;
    skills: unknown[]; prompt?: string; audio?: AudioLimit; starting?: boolean; choosing?: boolean; busy?: boolean;
  };
  destroyed: boolean;
  saving?: Promise<void>;
  setData(data: Record<string, unknown>): void;
  syncedSkill?(session: SessionDetail): object;
  refreshChatPrice?(delay?: number): Promise<void>;
  priceLatest?(): Promise<void>;
  load?(force?: boolean): Promise<void>;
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

// Project numbers may shift on refresh or conflict. Resolve each old name
// exactly once by file ID, including swaps where both labels change.
type Ref = Pick<Labelled, "id" | "label" | "fresh">;
export function draftFor(before: Ref[], after: Labelled[], files: Ref[], text = "", swap?: [string, string]) {
  const byID = new Map(after.map((m) => [m.id, m]));
  const attached = collect(files, (a) => {
    const file = byID.get(a.id);
    return file ? [{ ...file, fresh: a.fresh }] : [];
  });
  const prompt = normalizeRefs(text).replace(/@((?:图片|视频|音频)\d+)/g, (token, label: string) => {
    const old = before.find((m) => m.label === label);
    if (!old) return token;
    const file = byID.get(swap && old.id === swap[0] ? swap[1] : old.id);
    return file ? "@" + file.label : "";
  });
  const same = files.every((f, i) => f.id === attached[i]?.id && f.label === attached[i].label);
  return same && prompt === text ? { attached } : { attached, prompt, mentionOpen: false, undoQuick: false };
}

// Serialize draft changes. While saving, the composer may switch to an edit.
async function save(page: Page, s: SessionDetail, change: (m: Material[]) => Material[], edit: (a: Labelled[]) => Labelled[] = (a) => a, swap?: [string, string]) {
  const run = async () => {
    if (page.data.session?.id !== s.id) return; // switched before its turn: another project's list
    const base = page.data.materials, materials = change(base);
    const ids = materials.map((m) => m.id);
    let row = await updateSession(s.id, page.data.session.version, { assets: ids }, base.map((m) => m.id));
    // Merged with another device's change: number from the project's list as saved.
    let list = materials;
    if (row.data.assets.join() !== ids.join()) {
      const known = new Map(materials.map((m) => [m.id, m]));
      const latest = await sessionDetail(s.id);
      row = latest;
      list = latest.assets.map((a) => known.get(a.id) || editorAsset(a));
    }
    if (page.destroyed || page.data.session?.id !== s.id) return; // switched project meanwhile
    const data = materialData(list);
    const draft = draftFor(page.data.materials, data.materials, edit(page.data.attached), page.data.prompt, swap);
    const session = { ...row, assets: list };
    page.setData({ session, ...page.syncedSkill?.(session), ...data, ...draft });
    void page.refreshChatPrice?.(150);
    void page.priceLatest?.(); // a material can change which model the plan uses
  };
  const pending = page.saving = (page.saving || Promise.resolve()).then(run, run);
  try {
    await pending;
  } finally {
    if (page.saving === pending) page.saving = undefined;
  }
}

export const materialHandlers = {
  saving: undefined as Promise<void> | undefined,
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
      // Previously used works may be explicitly attached again.
      const works = source === "works" ? await pickWorks(this, [kind], room, {}, this.data.attached.map((m) => m.id)) : [];
      if (source === "works" && !works.length) return;
      const files = source === "album" ? await chooseReferenceFiles(kind, room) : []; // pictures several at a time
      await join(this, works.map(editorAsset), files);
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
    if (this.data.busy) return;
    const id = e.currentTarget.dataset.id as string;
    const gone = this.data.attached.find((m) => m.id === id);
    const attached = this.data.attached.filter((m) => m.id !== id);
    if (!gone) return;
    const draft = draftFor([gone], attached, attached, this.data.prompt);
    this.setData({ ...draft, mentionOpen: false, undoQuick: false });
    const session = this.data.session;
    void this.refreshChatPrice?.(150);
    if (!gone.fresh || !session) return;
    try {
      await save(this, session, (m) => m.filter((x) => x.id !== id));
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
    if (page.destroyed || page.data.session) return;
    remember(row.id, page);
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
  if (added.length) {
    // Reuse the original ID and label. Removing a reused work must never
    // remove the project material or renumber earlier plans.
    const known = new Map(page.data.materials.map((m) => [m.id, m]));
    const unique = new Map(added.map((m) => [m.id, m]));
    for (const m of page.data.attached) unique.delete(m.id);
    const incoming = Array.from(unique.values());
    const fresh = incoming.filter((m) => !known.has(m.id));
    const attach = (a: Labelled[]) => [...a, ...incoming.map((m) => known.get(m.id) || { ...m, label: "", fresh: true })];
    if (fresh.length) await save(page, session, (m) => [...m, ...fresh], attach);
    else {
      page.setData({ attached: attach(page.data.attached) });
      void page.refreshChatPrice?.(150);
    }
  }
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
  if (!old || page.data.busy || page.data.uploading || !page.data.session) return;
  if (!old.fresh && page.data.materials.length >= MAX_MATERIALS) return error(new Error(`每个项目最多 ${MAX_MATERIALS} 个素材`));
  page.setData({ uploading: true });
  try {
    const session = page.data.session;
    const [file] = old.isAudio ? [await chooseReferenceFile("audio")] : await chooseReferenceFiles(old.isImage ? "image" : "video", 1);
    const row = editorAsset(await upload(file.path));
    if (page.destroyed || page.data.session?.id !== session.id || !page.data.attached.some((m) => m.id === id)) return;
    await save(page, page.data.session, (m) => (old.fresh ? m.map((x) => (x.id === id ? row : x)) : [...m, row]), (a) => a.map((m) => (m.id === id ? { ...row, label: "", fresh: true } : m)), [id, row.id]);
    const label = page.data.attached.find((m) => m.id === row.id)?.label;
    if (page.destroyed || page.data.session?.id !== session.id) return;
    wx.showToast({ title: old.fresh ? `已替换${label || ""}` : `已换成${label || "新素材"}`, icon: "none" });
  } catch (err) {
    if (!cancelled(err) && !page.destroyed) error(err);
  } finally {
    if (!page.destroyed) page.setData({ uploading: false });
  }
}

