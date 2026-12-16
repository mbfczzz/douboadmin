import type { Job, ChatMessage } from "../services/types";
import { splitReply, planText, plainReply } from "./agent-plan";
import { keyContent } from "./snippets";
import { collect } from "./compat";
export type { ChatMessage } from "../services/types";

// "镜头 1（0–3 秒）：…" or "【开场】…" become a highlighted label and its text,
// so scripts read as shots rather than a wall of prose.
const labelled = [/^\s*((?:镜头|分镜|场景|画面|第)[^：:\n]{0,14})[：:]\s*(.*)$/, /^\s*【([^】]{1,12})】\s*(.*)$/];
export function scriptLines(text: string) {
  return text.split("\n").map((line) => {
    for (const rule of labelled) {
      const m = rule.exec(line);
      if (m) return { label: m[1].trim(), text: m[2] };
    }
    return { label: "", text: line };
  });
}

// How long a reply has been coming, so a slow one does not look stuck.
function waiting(job: Job) {
  const s = Math.round((Date.now() - new Date(job.createdAt || Date.now()).getTime()) / 1000);
  const doing = job.stage || "正在构思…"; // e.g. 正在观看视频1…
  return s >= 5 ? `${doing} 已 ${s} 秒` : doing;
}

// A generation started from a plan shows in the conversation as its own card.
function genMessage(job: Job): ChatMessage {
  const done = job.status === "succeeded";
  const thumb = done ? job.thumbnailUrl || (job.input.kind === "image" ? job.result || job.results?.[0] || "" : "") : "";
  const count = job.results?.length || (done ? 1 : 0); // pictures can come several at once
  const asset = done && job.input.kind === "video" ? job.resultAssetId : "";
  return { id: job.id + "g", role: "gen", text: job.id, gen: { status: job.status, progress: job.progress || 0, kind: job.input.kind, thumb, error: job.error || "", count, ...(asset ? { asset } : {}) } };
}

// A reply still being written: its prose so far; a plan block being written
// shows as "正在整理方案" until the whole reply arrives as a card.
export function streaming(job: Job, partial: string): ChatMessage {
  // Only a plan block (```plan / ```json) waits for the card; other code
  // (an English prompt) shows as it comes.
  const fence = partial.search(/```(plan|json)/);
  const shown = takeUsed(takeNext(fence >= 0 ? partial.slice(0, fence) : partial, true).text, true);
  const text = plainReply(shown.text);
  return { id: job.id + "a", role: "assistant", text, prompt: job.input.prompt, lines: scriptLines(text), pending: true, streaming: true, ...(fence >= 0 ? { planning: true } : {}) };
}

// A reply's first line 「已使用：提示词优化、发布文案」 (the skills it used,
// asked of the Agent with skills pinned): shown as tags, not as text. Being
// written, the line is held back until it ends.
// Markdown the model may put around it (**已使用：**, - 接下来：) is allowed.
const MARK = "[ \\t>#*\\-]*\\**";
const USED = new RegExp("^\\s*" + MARK + "已使用\\**\\s*[:：]\\**[ \\t]*([^\\n]*)(\\n|$)");
const NONE = /^(无|没有|暂无|未使用)[。.]?$/;
export function takeUsed(text: string, streaming = false): { used: string[]; text: string } {
  const m = USED.exec(text);
  if (!m) return { used: [], text: streaming && new RegExp("^\\s*" + MARK + "(已(使(用\\**\\s*[:：]?)?)?)?$").test(text) ? "" : text };
  if (streaming && !m[2]) return { used: [], text: "" };
  const used = m[1].replace(/\*/g, "").split(/[、,，]+/).map((name) => name.trim()).filter((name) => name && !NONE.test(name));
  return { used: used.slice(0, 3), text: text.slice(m[0].length) };
}

// A reply's last line 「接下来：按这个生成｜换成我的产品」 (asked of the Agent
// in a project that pins skills): the user's likely next words, shown as
// buttons that fill the composer. Being written, the line is held back.
const NEXT = new RegExp("\\n" + MARK + "接下来\\**\\s*[:：]\\**[ \\t]*([^\\n]*)\\s*$");
export function takeNext(text: string, streaming = false): { next: string[]; text: string } {
  const at = text.search(new RegExp("\\n" + MARK + "接(下(来\\**\\s*[:：]?)?)?[^\\n]*$"));
  const m = NEXT.exec(text);
  if (!m) return { next: [], text: streaming && at >= 0 && new RegExp("\\n" + MARK + "接(下(来\\**\\s*([:：].*)?)?)?$").test(text) ? text.slice(0, at) : text };
  const next = m[1].replace(/\*/g, "").split(/[｜|]/).map((t) => t.trim().replace(/^[「“"]|[」”"]$/g, "")).filter((t) => t && t.length <= 30);
  return { next: next.slice(0, 3), text: text.slice(0, m.index).replace(/\s+$/, "") };
}

export function chatMessages(jobs: Job[], partials: Record<string, string> = {}): ChatMessage[] {
  const turns = jobs
    .filter((job) => job.input.kind === "chat" || (job.input.sessionId && (job.input.kind === "image" || job.input.kind === "video")))
    .reverse();
  const messages = collect(turns, (job): ChatMessage[] => {
      if (job.input.kind !== "chat") return [genMessage(job)];
      const partial = job.status === "running" || job.status === "queued" ? partials[job.id] : "";
      const asked: ChatMessage = { id: job.id + "u", role: "user", text: job.input.prompt, ...(job.input.assets?.length ? { files: job.input.assets } : {}) };
      if (partial) return [asked, streaming(job, partial)];
      const failed = job.status === "failed";
      const said = takeUsed(job.status === "succeeded" ? job.result || "" : "");
      const after = takeNext(said.text);
      said.text = after.text;
      const split = job.status === "succeeded" ? splitReply(said.text) : { text: failed ? job.error || "回复失败" : waiting(job) };
      const reply = { ...split, text: job.status === "succeeded" ? plainReply(split.text) : split.text };
      const snippets = job.status === "succeeded" ? keyContent(split.text) : [];
      return [
        asked,
        {
          id: job.id + "a",
          role: "assistant",
          text: reply.text,
          prompt: job.input.prompt,
          failed,
          lines: job.status === "succeeded" ? scriptLines(reply.text) : [],
          pending: job.status === "queued" || job.status === "running",
          copy: [reply.text, reply.plan && planText(reply.plan)].filter(Boolean).join("\n\n"),
          ...(snippets.length ? { snippets } : {}),
          ...(said.used.length ? { used: said.used } : {}),
          ...(after.next.length && !reply.plan ? { next: after.next } : {}),
          ...(reply.plan ? { plan: reply.plan, version: job.projectNo } : {}),
          ...("broken" in reply && reply.broken ? { broken: true } : {}),
        },
      ];
    });
  // Paged projects carry an absolute number. Legacy arrays use local order.
  let version = 0;
  for (const message of messages) if (message.plan) {
    version++;
    message.version = message.version || version;
  }
  for (let i = messages.length - 1; i >= 0; i--)
    if (messages[i].plan) {
      messages[i] = { ...messages[i], latest: true };
      break;
    }
  return messages;
}
