import { mention, normalizeRefs } from "../../utils/agent-plan";
import { collect } from "../../utils/compat";
import type { Labelled } from "./materials";

export function materialLabels<T extends { isImage: boolean; isAudio?: boolean }>(materials: T[]) {
  const counts = { 图片: 0, 视频: 0, 音频: 0 };
  return materials.map((m) => {
    const kind = m.isImage ? "图片" : m.isAudio ? "音频" : "视频";
    return { ...m, label: kind + ++counts[kind] };
  });
}

const order = "第[一二三四五六七八九1-9](?:张(?:图片|照片|图)?|(?:段|个|条)(?:视频|音频))";
export const recentUpload = /^刚才(?:我)?上传/;
export const ordinal = new RegExp("(" + order + ")", "g");
export const prior = new RegExp(
  "(项目(?:图片|视频|音频)\\d+|(?:上一次|上一轮|上轮|上一条|上一版|上次|刚才|之前|上一?(?=[张段条个]))(?:我)?(?:上传|发来|发送|发|用过|用|选|分析|提到)?的?(?:那?[张个段条]|这?两[张段条个])?\\s*(?:" +
    order +
    "|[@＠]?\\s*(?:图片|照片|视频|音频|图)(?:\\s*[0-9０-９]+)?))",
  "g",
);
// Only interpret directions outside dialogue, both while editing and on send.
export const spoken = /((?:台词|旁白|口播|对白|说|喊)[：:]?\s*[“「"『][^”」"』\n]*[”」"』])/g;

export function kindOfTerm(term: string) {
  return term.includes("视频") ? "视频" : term.includes("音频") ? "音频" : "图片";
}

export function orderOf(term: string) {
  const n = /第([一二三四五六七八九1-9])/.exec(term)?.[1];
  return n ? Number(n) || "〇一二三四五六七八九".indexOf(n) : 0;
}

type Ref = Pick<Labelled, "id" | "label" | "fresh">;

// Translate in one pass so 图片1 -> 图片2 cannot be translated twice.
// Keep counts like 视频10秒 and 图片2张 intact.
function translate(text: string, names: Map<string, string>) {
  if (!names.size) return text;
  return normalizeRefs(text).replace(mention, (token, at, kind, n, unit = "") => {
    if (!at && unit) return token;
    const name = names.get(kind + n);
    if (name === undefined) return token;
    return name ? (at ? "@" : "") + name + unit : unit;
  });
}

// Keep the project label on each attachment. Rebind older drafts and
// concurrent project changes by file ID, never by attachment position.
export function draftFor(before: Ref[], after: Labelled[], files: Ref[], text = "", swap?: [string, string]) {
  const byID = new Map(after.map((m) => [m.id, m]));
  const attached = collect(files, (a) => {
    const file = byID.get(a.id);
    return file ? [{ ...file, fresh: a.fresh }] : [];
  });
  const names = new Map<string, string>();
  for (const old of before) {
    const id = swap && old.id === swap[0] ? swap[1] : old.id;
    const next = attached.find((m) => m.id === id);
    if (old.label) names.set(old.label, next?.label || "");
  }
  // Both “第二张图” and “刚才上传的第二张图” follow the same file.
  const rebind = (term: string, rest = "") => {
    const kind = kindOfTerm(term);
    const index = orderOf(term) - 1;
    if (index >= 0) {
      const nth = (items: Ref[]) => items.filter(m => m.label.startsWith(kind))[index]?.label;
      const label = nth(before);
      if (!label) return term;
      const next = names.get(label);
      if (!next) return "";
      return nth(attached) === next ? term : "@" + next;
    }
    const digits = term.match(/[0-9０-９]+$/)?.[0];
    if (!digits || (!/[@＠]/.test(term) && /^\s*(?:秒|分钟)/.test(rest))) return term;
    const label = normalizeRefs("@" + kind + digits).slice(1);
    const next = names.get(label);
    if (next === undefined || next === label) return term;
    return next ? "@" + next : "";
  };
  const local = (part: string) => part.split(ordinal)
    .map((term, k) => k % 2 ? rebind(term) : translate(term, names))
    .join("");
  const prompt = text
    .split(spoken)
    .map((phrase, i) =>
      i % 2
        ? phrase
        : phrase
            .split(prior)
            .map((part, k, parts) => {
              if (!(k % 2)) return local(part);
              return recentUpload.test(part) ? rebind(part, parts[k + 1]) : part;
            })
            .join(""),
    )
    .join("");
  const same = files.every((f, i) => f.id === attached[i]?.id && f.label === attached[i].label);
  return same && prompt === text ? { attached } : { attached, prompt, mentionOpen: false, undoQuick: false };
}

// An old turn may also name a project file it never attached. Mark those
// references so the composer can distinguish historical files.
export function reopenPrompt(text: string, attached: Ref[]) {
  if (!attached.length) return text;
  return text
    .split(spoken)
    .map((part, i) =>
      i % 2
        ? part
        : normalizeRefs(part).replace(mention, (token, at, kind, n, unit = "") => {
            if ((!at && unit) || attached.some((f) => f.label === kind + n)) return token;
            return "项目" + kind + n + unit;
          }),
    )
    .join("");
}
