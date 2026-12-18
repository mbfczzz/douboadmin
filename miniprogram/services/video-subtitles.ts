// The user owns the rest of the draft. Only undo the generated instruction,
// never strip quoted speech or descriptions mentioning subtitles.
const removeLine = "移除原片叠加字幕，画面中不出现字幕。保留实景及包装文字。";
const legacy = "画面中不要出现字幕、水印和平台标识。";
const prefix = /^【画面文字限制】(?:全程保持纯净的实拍画面。[^\n]*|(?:不要|去掉)字幕。)\n/;
const quoted = /(“[^”]*”|「[^」]*」|『[^』]*』|"[^"]*")/g;
const generated = new RegExp("(^|\\n)" + removeLine, "g");
const directive = /^(?:画面中)?(?:不要字幕|不出现字幕|无字幕|不显示字幕|(?:移除|去掉|去除|删除)(?:原片|原视频)?(?:叠加|已有)?的?字幕)[。，；]?$/;

export function removing(text: string) {
  return prefix.test(text) || text.replace(quoted, "").split("\n").some(line => line.startsWith(removeLine));
}

export function subtitleText(text: string, remove: boolean) {
  const header = prefix.test(text);
  const base = text.replace(prefix, "").split(quoted).map((part, i) => {
    if (i % 2) return part;
    const clean = part.replace(generated, "")
      .replace("移除原片叠加字幕，保留实景及包装文字。" + legacy, "保留实景及包装文字。不要新增水印和平台标识。")
      .replace(legacy, "不要新增水印和平台标识。");
    return header ? clean.replace(/[^，。；\n]+[，。；]?/g, s => directive.test(s.trim()) ? "" : s) : clean;
  }).join("");
  return remove ? base + (base ? "\n" : "") + removeLine : base;
}

export type SubtitlePick = { id: string; remove: boolean };
export function reviewedText(text: string, id: string, pick?: SubtitlePick) {
  return pick && pick.id === id ? subtitleText(text, pick.remove) : text;
}
