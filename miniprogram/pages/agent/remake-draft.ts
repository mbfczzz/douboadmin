import type { BreakdownSubject } from "../../services/hot-breakdown";
import type { Labelled } from "./materials";
import { named } from "./mention";

export type SubjectRow = BreakdownSubject & { pick: string };
export type Selection = { project: string; source: string; rows: SubjectRow[]; manual: boolean };

// Keep unused candidates in the project. Only the selected original,
// assigned photos and other explicitly requested references go to chat.
export function selectedFiles(selection: Selection, files: Labelled[], draft: string) {
  const picks = new Set(selection.rows.map((row) => row.pick).filter(Boolean));
  return files.filter((m) => {
    if (m.isVideo) return m.id === selection.source;
    return selection.manual || m.isAudio || picks.has(m.id) || named(draft, m.label);
  });
}

// Only a sole person and a single photo have an unambiguous default.
// Never infer the order of people, products or pets from upload order.
export function initialSubjects(subjects: BreakdownSubject[], files: Labelled[]) {
  const photos = files.filter((m) => m.isImage);
  const people = subjects.filter((s) => s.kind === "person");
  const only = subjects.length === 1 && people.length === 1 && photos.length === 1;
  const rows = subjects.map((s) => ({ ...s, pick: only ? photos[0].id : "" }));
  return { rows, active: people.length === 1 ? subjects.indexOf(people[0]) : subjects.length === 1 ? 0 : -1 };
}

// Project numbering may change after a removal. Resolve the actual files
// again on send, never use the independent remake page's 1-based indices.
export function remakeText(selection: Selection, files: Labelled[]) {
  const original = files.find((m) => m.isVideo && m.id === selection.source);
  if (!original) return null;
  if (selection.manual) return files.filter((m) => m.isVideo).length > 1 ? `原片为 @${original.label}。` : "";
  const changes: string[] = [], keep: string[] = [];
  for (const row of selection.rows) {
    if (!row.pick) {
      keep.push(row.name);
      continue;
    }
    const photo = files.find((m) => m.isImage && m.id === row.pick);
    if (!photo) return null;
    const location = [row.look, row.when].filter(Boolean).join("，");
    const target = "【" + row.name + "】" + (location ? "（仅用于定位：" + location + "）" : "");
    const kind = row.kind === "person" ? "人物" : row.kind === "product" ? "商品" : "主体";
    const face = row.kind === "person" ? "，脸和发型只以该图为准" : "";
    changes.push(`替换${kind}${target}，换成 @${photo.label} 中的${kind}${face}。`);
  }
  if (!changes.length) return "";
  const untouched = keep.length ? keep.join("、") + "保持原样。" : "";
  return `编辑 @${original.label}。仅按以下对应关系替换，全片每次出镜都生效。\n${changes.join("\n")}\n${untouched}保留原片动作、机位、运镜和节奏，不带入替换图背景。`;
}
