import { chooseReferenceFiles, upload, cancelled, error } from "../../utils/api";
import { chooseSource, pickWorks } from "../../utils/work-picker";
import { createSession, updateSession, sessionDetail } from "../../services/agent";
import type { SessionDetail } from "../../services/agent";
import { editorAsset } from "../../utils/editor-assets";
import { MAX_MATERIALS, MAX_ATTACHED } from "./constants";
import { remember } from "./remember";
import { removeMention } from "../../utils/mention-text";
import { playVideo } from "../../utils/play-video";

// Pictures and videos are attached to the message being written and go
// with that message only. Each upload is also kept on the project, numbered
// per type (图片3, 视频1), so plans can still say @图片3 and generate with it.
type Material = ReturnType<typeof editorAsset>;
// fresh: uploaded for the message being written (not yet named by any plan);
// mentioned: brought along by an @ pick (mention.ts).
export type Labelled = Material & { label: string; fresh?: boolean; mentioned?: boolean };
type Page = {
  data: { session: SessionDetail | null; materials: Labelled[]; attached: Labelled[]; uploading: boolean; skills: unknown[]; prompt?: string };
  destroyed: boolean;
  setData(data: Record<string, unknown>): void;
  priceLatest?(): Promise<void>;
  load?(force?: boolean): Promise<void>;
};

export function materialLabels(materials: Material[]): Labelled[] {
  let images = 0, videos = 0;
  return materials.map((m) => ({ ...m, label: m.isImage ? "图片" + ++images : "视频" + ++videos }));
}

// Labels, a label -> picture map the plan cards read (videos: cover), and an
// id -> file map the sent messages show their attachments from.
export function materialData(list: Material[]) {
  const materials = materialLabels(list);
  const thumbs: Record<string, string> = {};
  const files: Record<string, { label: string; thumb: string; video: boolean }> = {};
  for (const m of materials) {
    const thumb = (m.isImage ? m.data.thumbnailUrl || m.data.url : m.data.thumbnailUrl) || ""; // small: a scaled picture, not the original
    thumbs[m.label] = thumb;
    files[m.id] = { label: m.label, thumb, video: !m.isImage };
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
    if (this.data.uploading) return;
    const room = Math.min(MAX_ATTACHED - this.data.attached.length, MAX_MATERIALS - this.data.materials.length);
    if (room <= 0) return error(new Error(this.data.attached.length >= MAX_ATTACHED ? `每条消息最多 ${MAX_ATTACHED} 个素材` : `每个项目最多 ${MAX_MATERIALS} 个素材`));
    this.setData({ uploading: true });
    try {
      const kind = e.currentTarget.dataset.kind === "video" ? "video" : "image";
      const source = await chooseSource(kind === "video" ? "视频" : "图片，可多选");
      if (!source) return;
      // 我的作品: made before, nothing to upload (none the project has already).
      const picked = source === "works" ? await pickWorks(this, [kind], room, {}, this.data.materials.map((m) => m.id)) : [];
      const works = picked.filter((r) => !this.data.materials.some((m) => m.id === r.id));
      if (picked.length && !works.length) return void wx.showToast({ title: "已在本项目素材中，可直接 @ 引用", icon: "none" });
      if (source === "works" && !works.length) return;
      const files = source === "album" ? await chooseReferenceFiles(kind, room) : []; // pictures several at a time
      if (!this.data.session) {
        const row = await createSession("general"); // a first upload starts a free project
        remember(row.id); // and is the one shown next visit
        this.setData({ session: { ...row, assets: [] } });
        void this.load?.(true);
      }
      const session = this.data.session!; // the project the files are for, even if the user switches
      // Each file on its own: one failing keeps the ones already uploaded.
      const added: Material[] = works.map(editorAsset);
      let failed = 0;
      for (const file of files) {
        try {
          added.push(editorAsset(await upload(file.path)));
        } catch {
          failed++;
        }
      }
      if (this.destroyed) return;
      if (this.data.session?.id !== session.id) return error(new Error("已切换项目，刚才的素材没有加入，请重新添加"));
      if (added.length) await save(this, session, (m) => [...m, ...added], (a) => [...a, ...added.map((m) => ({ ...m, label: "", fresh: true }))]);
      if (failed) error(new Error(`${failed} 个素材上传失败，请重新添加`));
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
    this.setData({ attached });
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
        const prompt = removeMention(this.data.prompt || "", label.slice(0, 2) as "图片" | "视频", Number(label.slice(2)));
        if (prompt !== this.data.prompt) this.setData({ prompt, mentionOpen: false }); // an open @ list was for the old text
      }
    } catch (err) {
      error(err);
    }
  },
  // Tap on a draft attachment: 查看 or 替换.
  attachAction(this: Page, e: WechatMiniprogram.TouchEvent) {
    const id = e.currentTarget.dataset.id as string;
    wx.showActionSheet({
      itemList: ["查看", "替换"],
      success: (r) => (r.tapIndex === 0 ? materialHandlers.previewMaterial.call(this, e) : void replaceAttachment(this, id)),
    });
  },
  // Tap shows a material full screen (an attachment, or one in a sent message).
  previewMaterial(this: Page, e: WechatMiniprogram.TouchEvent) {
    const m = this.data.materials.find((x) => x.id === e.currentTarget.dataset.id);
    if (!m) return;
    if (m.isImage) wx.previewImage({ urls: [m.data.url], current: m.data.url });
    else playVideo(this, m.data.url, m.label);
  },
};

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
    const [file] = await chooseReferenceFiles(old.isImage ? "image" : "video", 1);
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
    wx.showToast({ title: old.fresh ? `已替换${label || ""}` : `已换成${label || "新素材"}`, icon: "none" });
  } catch (err) {
    if (!cancelled(err) && !page.destroyed) error(err);
  } finally {
    if (!page.destroyed) page.setData({ uploading: false });
  }
}

