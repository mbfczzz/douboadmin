import type { ChatMessage } from "../../services/types";
import { mention, normalizeRefs, planPrompt } from "../../utils/agent-plan";
import { prior, recentUpload, ordinal, orderOf, kindOfTerm, spoken } from "./draft-labels";

type File = { id: string; label?: string };
export type SourceContext = {
  prompt: string;
  attached: File[];
  materials?: File[];
  messages?: ChatMessage[];
  editing?: string;
};

export function withoutPrior(text: string) {
  return text.replace(prior, "");
}

// Resolve previous turns by their saved IDs and current project labels.
function previous(d: SourceContext, kind: string, term: string) {
  const byPlan = term.startsWith("上一版");
  const lastTurn = /^(?:上一次|上一轮|上轮|上一条)/.test(term);
  const files = d.materials || [];
  const messages = d.messages || [];
  const end = d.editing ? messages.findIndex((m) => m.id === d.editing + "u") : messages.length;
  for (let i = end - 1; i >= 0; i--) {
    const m = messages[i];
    if (!lastTurn && m.role === "assistant" && m.plan) {
      const refs: string[] = [];
      normalizeRefs(planPrompt(m.plan)).replace(mention, (token, at, type, n, unit) => {
        if (at || !unit) refs.push(type + n);
        return token;
      });
      const names = Array.from(new Set(refs.filter((n) => n.startsWith(kind))));
      if (
        byPlan ||
        (names.length &&
          !messages[i - 1]?.files?.some((id) => files.some((f) => f.id === id && f.label?.startsWith(kind))))
      ) {
        return names.map((n) => files.find((f) => f.label === n)?.label);
      }
    }
    if (m.role !== "user" || byPlan) continue;
    if (!m.files?.length) {
      if (lastTurn) return [];
      continue;
    }
    const rows = m.files.map((id) => files.find((f) => f.id === id));
    if (rows.some((f) => !f)) return [];
    const labels = rows.map((f) => f?.label).filter((n) => n?.startsWith(kind));
    if (labels.length || lastTurn) return labels;
  }
  return [];
}

// The last picture or video of the talk was made here: no file of the user's,
// so the words stay as they are and the Agent finds it (server
// core/agent_made.go, core/agent_reel.go). How many came at once, 0 for none.
function madeLast({ messages = [], materials = [], editing }: SourceContext, kind: string) {
  const end = editing ? messages.findIndex((m) => m.id === editing + "u") : messages.length;
  for (let i = end - 1; i >= 0; i--) {
    const { gen, files } = messages[i];
    if (gen && gen.status !== "failed" && (gen.kind === "image" ? "图片" : "视频") === kind) return gen.count || 1;
    if (files?.some((id) => materials.some((f) => f.id === id && f.label?.startsWith(kind)))) return 0;
  }
  return 0;
}

export function resolvePrompt(d: SourceContext) {
  let issue = "";
  const mixed = withoutPrior(d.prompt) !== d.prompt;
  const local = (text: string) => {
    const mapped = d.attached.length ? normalizeRefs(text) : text;
    return mixed
      ? mapped.replace(
          /这(?:次|轮)?(?:上传的|的)?(?:张(?:图片|照片|图)|段(?:视频|音频)|图片|视频|音频)(?![0-9])/g,
          (term) =>
            d.attached.some((f) => f.label?.startsWith(kindOfTerm(term))) ? bind(term, false) : term,
        )
      : mapped;
  };
  const bind = (term: string, old: boolean) => {
    const kind = kindOfTerm(term);
    if (term.startsWith("项目")) {
      const label = term.slice(2);
      if (!d.materials?.some((f) => f.label === label)) issue = "项目中没有" + label + "，请重新选择素材";
      return "@" + label;
    }
    const digits = term
      .match(/[0-9０-９]+$/)?.[0]
      .replace(/[０-９]/g, (c) => String(c.charCodeAt(0) - 65296));
    const number = orderOf(term) || Number(digits);
    const current = d.attached.filter((f) => f.label?.startsWith(kind));
    // “刚才上传” can refer to files still in the composer, unlike “上一轮”.
    const back = !current.length || (old && !recentUpload.test(term));
    const made = back && !digits && !/上传|发/.test(term) ? madeLast(d, kind) : 0;
    const nth = kind === "视频" ? back && !digits && ((old && made) || d.messages?.some((m) => m.gen?.part)) : made > 1 && number <= made;
    if (number ? nth : made && !term.startsWith("上一版")) return term;
    const names = back ? previous(d, kind, term) : current.map((f) => f.label);
    if (!old && !names.length) return term;
    if (term.includes("两")) {
      if (names.length === 2 && names.every(Boolean)) return names.map((n) => "@" + n).join("和");
      if (made) return term;
      issue = "请指明要用的两份素材";
      return term;
    }
    // An explicit project number is never an attachment position.
    const name = digits
      ? names.find((label) => label === kind + number)
      : number ? names[number - 1] : names.length === 1 ? names[0] : undefined;
    if (!name && !made) issue = "无法确定“" + term + "”指的是哪个文件，请明确编号或重新添加素材";
    return name ? "@" + name : term;
  };
  const part = (s: string) =>
    s
      .split(ordinal)
      .map((t, i) => (i % 2 ? bind(t, false) : local(t)))
      .join("");
  const prompt = d.prompt
    .split(spoken)
    .map((phrase, j) => {
      if (j % 2) return phrase;
      const pieces = phrase.split(prior);
      return pieces
        .map((term, i) => {
          if (!(i % 2)) return part(term);
          const duration =
            !/[@＠]/.test(term) &&
            /^\s*(?:秒|分钟)/.test(pieces[i + 1] || "") &&
            term.match(/([0-9０-９]+)$/)?.[1];
          return duration ? bind(term.slice(0, -duration.length), true) + " " + duration : bind(term, true);
        })
        .join("");
    })
    .join("");
  return { prompt, issue };
}

// Project numbering can stay identical across a sync that replaced a file.
// Snapshot the referenced IDs, not the short-lived URLs or message objects.
export function sameSources(data: SourceContext, submitted: string) {
  const draft = data.prompt;
  const bindings = (state: SourceContext) => {
    const ids: string[] = [];
    normalizeRefs(submitted).replace(mention, (token, at, kind, n, unit) => {
      if (at || !unit) ids.push(state.materials?.find((f) => f.label === kind + n)?.id || "");
      return token;
    });
    return JSON.stringify(ids);
  };
  const expected = bindings(data);
  return (state: SourceContext) => {
    if (bindings(state) !== expected) return false;
    if (!draft.trim()) return true;
    const next = resolvePrompt({ ...state, prompt: draft });
    return !next.issue && next.prompt === submitted;
  };
}
