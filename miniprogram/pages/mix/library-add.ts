import { cancelled, checkUploadSize, error, upload } from "../../utils/api";
import { pickWorks } from "../../utils/work-picker";
import { choose } from "../../services/choice";
import { ask } from "../../services/dialog";
import { fetchLink, joinLibrary, linksIn } from "./library-data";
import type { Library } from "./library-data";
import type { LibraryPage } from "./library";

// Files join a library one by one, each kept as soon as it is there: what
// fails or is left half way loses nothing before it.

export async function addFiles(page: LibraryPage) {
  const d = page.data, room = d.limits.files - d.rows.length;
  if (d.adding) return;
  if (room <= 0) return error(new Error(`一个素材库最多放 ${d.limits.files} 个素材`));
  const from = await choose("添加素材", [
    { key: "album", title: "从手机相册选择", hint: "图片和视频，一次最多 9 个", icon: "image" },
    { key: "works", title: "从我的作品选择", hint: "用生成过的作品，不用重新上传", icon: "folder-open" },
    ...(d.limits.links ? [{ key: "link", title: "粘贴抖音链接", hint: "可以一次粘贴多条", icon: "link" }] : []),
  ]);
  if (!from || page.destroyed || page.data.adding) return;
  if (from === "link") return page.setData({ linking: true });
  if (from === "works") {
    const rows = await pickWorks(page, ["image", "video"], room, {}, d.rows.map((r) => r.id));
    // One fetched by its link before is agreed to again for this library.
    const linked = rows.some((r) => r.data.sourceVideoId);
    if (linked && !(await ask({ title: "确认使用授权", content: "选中的作品里有从抖音链接导入的视频，请确认你已获得使用授权。", confirmText: "已获得授权" }))) return;
    return run(page, rows.map((r) => ({ name: r.data.name || "作品", get: async () => r.id })), "正在添加", linked);
  }
  try {
    const { tempFiles } = await wx.chooseMedia({ count: Math.min(9, room), mediaType: ["image", "video"], sourceType: ["album"] });
    const files = tempFiles.map((file, i) => ({
      name: `第 ${i + 1} 个`,
      get: async (say: (percent: number) => void) => {
        checkUploadSize(file.size, file.fileType === "video");
        return (await upload(file.tempFilePath, false, undefined, say)).id;
      },
    }));
    await run(page, files, "正在上传");
  } catch (e) {
    if (!page.destroyed && !cancelled(e)) error(e);
  }
}

// Every time links are added the user says they may use them: the server
// keeps when, and takes none without it.
export async function addLinks(page: LibraryPage) {
  const d = page.data, links = linksIn(d.linkText), room = d.limits.files - d.rows.length;
  if (d.adding) return;
  if (!links.length) return error(new Error("没有找到抖音链接，请粘贴抖音里「复制链接」的内容"));
  if (links.length > room) return error(new Error(`素材库还能放 ${Math.max(0, room)} 个素材，请少贴几条`));
  if (!d.agreed) return error(new Error("请先勾选已获得授权"));
  const failed = await run(page, links.map((link, i) => ({ name: `第 ${i + 1} 条`, get: () => fetchLink(link) })), "正在读取", true);
  // What failed stays, to be tried again; it is agreed to again too.
  if (!page.destroyed) page.setData({ agreed: false, linkText: failed.map((i) => links[i]).join("\n"), linking: failed.length > 0 });
}

type Item = { name: string; get: (say: (percent: number) => void) => Promise<string> };

async function run(page: LibraryPage, items: Item[], doing: string, agreed = false): Promise<number[]> {
  const failed: number[] = [], why: string[] = [];
  if (!items.length) return failed;
  let shown = "";
  const say = (text: string) => !page.destroyed && text !== shown && page.setData({ adding: (shown = text) });
  say(`${doing} 1/${items.length}`);
  try {
    for (let i = 0; i < items.length; i++) {
      const label = `${doing} ${i + 1}/${items.length}`;
      let live = true;
      say(label);
      try {
        const asset = await items[i].get((percent) => live && say(`${label} · ${percent}%`));
        live = false;
        await page.flush();
        const library: Library = await page.inTurn(() => joinLibrary(page.id, asset, agreed));
        if (!page.destroyed) page.show(library);
      } catch (e) {
        live = false;
        failed.push(i);
        const message = (e as Error).message || "添加失败";
        why.push(`${items[i].name}：${message}`);
        if (/素材库最多/.test(message) && i + 1 < items.length) { // full: nothing more is sent for nothing
          for (let k = i + 1; k < items.length; k++) failed.push(k);
          why.push(`后面 ${items.length - i - 1} 个没有再添加`);
          break;
        }
      }
    }
  } finally {
    if (!page.destroyed) page.setData({ adding: "" });
  }
  if (why.length && !page.destroyed)
    void ask({ title: failed.length === items.length ? "没有添加成功" : `有 ${failed.length} 个没有添加成功`, content: why.join("\n"), confirmText: "知道了", showCancel: false });
  return failed;
}
