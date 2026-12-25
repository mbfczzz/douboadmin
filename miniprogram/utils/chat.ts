import type { Job, ChatMessage, Generation } from "../services/types";
import { splitReply, planText, plainReply } from "./agent-plan";
import { sameWork } from "./post-plan";
import { reworked } from "./reworked";
import { replyLines } from "./reply-lines";
import { collect } from "./compat";
export type { ChatMessage } from "../services/types";

// How long a reply has been coming, so a slow one does not look stuck.
function waiting(job: Job) {
  const s = Math.round((Date.now() - new Date(job.createdAt || Date.now()).getTime()) / 1000);
  const doing = job.stage || "正在构思…"; // e.g. 正在观看视频1…
  return s >= 5 ? `${doing} 已 ${s} 秒` : doing;
}

// Shown in the conversation: replies, and what the project had made.
const shown = (job: Job) => job.input.kind === "chat" || (!!job.input.sessionId && (job.input.kind === "image" || job.input.kind === "video" || !!reworked(job).steps));

// A generation started from a plan shows in the conversation as its own card,
// and so does the 后期 of a finished video.
function genMessage(job: Job): ChatMessage {
  const done = job.status === "succeeded", { steps, titled, redo } = reworked(job);
  const thumb = done ? job.thumbnailUrl || (job.input.kind === "image" ? job.result || job.results?.[0] || "" : "") : "";
  const count = job.results?.length || (done ? 1 : 0); // pictures can come several at once
  const asset = done && job.resultAssetId, picture = job.input.kind === "image";
  return { id: job.id + "g", role: "gen", text: job.id, gen: {
    status: job.status, progress: job.progress || 0, kind: steps ? "video" : job.input.kind, thumb, error: job.error || "", count,
    ...(asset ? { [picture ? "picture" : "asset"]: asset } : {}), ...(job.input.part ? { part: job.input.part } : {}),
    ...(steps ? { steps, stage: job.stage || "", titled, ...(redo ? { redo } : {}), ...(job.input.assets.length === 1 ? { of: job.input.assets[0] } : {}) } : {}),
  } };
}

// What the newest outline says of the drama goes on its videos' cards, a new
// version of one keeps its place and subtitles; a 后期 plan carried out says so.
function relate(messages: ChatMessage[], jobs: Job[]) {
  const made: Record<string, Generation> = {};
  let parts = 0;
  for (const m of messages) parts = m.plan?.parts || parts;
  for (const m of messages) {
    const gen = m.gen, before = gen?.of ? made[gen.of] : undefined;
    if (gen?.of && gen.steps && !before && !gen.titled) gen.unsure = true; // what it was made from is on an older page: it may have subtitles
    if (gen && before?.part) gen.part = before.part;
    if (gen && before?.unsure && !gen.titled) gen.unsure = true;
    if (gen && before?.titled && !gen.steps?.includes("去字幕")) gen.titled = true;
    if (gen?.asset) made[gen.asset] = gen;
    if (gen?.part && parts) gen.parts = Math.max(parts, gen.part); // unknown while the outline is on an older page: then it is not the last
    if (m.post && jobs.some((j) => j.status !== "failed" && sameWork(m.post!.input, j.input))) m.post.made = true;
  }
}

// A reply still being written: its prose so far; a plan block being written
// shows as "正在整理方案" until the whole reply arrives as a card.
export function streaming(job: Job, partial: string): ChatMessage {
  // Only a plan block (```plan / ```json) waits for the card; other code
  // (an English prompt) shows as it comes.
  const fence = partial.search(/```(plan|json)/);
  // Nor is a fence shown while it is being typed.
  const text = withoutUsed(takeNext(fence >= 0 ? partial.slice(0, fence) : partial.replace(/`+[a-z]*$/i, ""), true).text, true);
  return { id: job.id + "a", role: "assistant", text: plainReply(text), prompt: job.input.prompt, lines: replyLines(text, job.input.prompt), pending: true, streaming: true, ...(fence >= 0 ? { planning: true } : {}) };
}

// A reply once named the skills it used, 「已使用：提示词优化」, on its first
// line or, against the rule, as a paragraph further down: not shown, nor
// while it is being written.
// Markdown the model may put around it (**已使用：**, - 接下来：) is allowed.
const MARK = "[ \\t>#*\\-]*\\**";
const USED = new RegExp("^\\s*" + MARK + "已使用\\**\\s*[:：][^\\n]*(\\n|$)");
const LATER = "\\n\\s*\\n" + MARK + "已使用\\**\\s*[:：][^\\n\\d@＠，。]{0,40}(?=\\n\\s*(\\n|```)|$)";
export function withoutUsed(text: string, streaming = false) {
  if (streaming && new RegExp("^\\s*" + MARK + "(已(使(用\\**\\s*([:：][^\\n]*)?)?)?)?$").test(text)) return "";
  return text.replace(USED, "").replace(new RegExp(LATER + (streaming ? "|\\n\\s*\\n" + MARK + "已(使用?\\**)?$" : "")), "");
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
  const turns = jobs.filter(shown).reverse();
  const messages = collect(turns, (job): ChatMessage[] => {
      if (job.input.kind !== "chat") return [genMessage(job)];
      const partial = job.status === "running" || job.status === "queued" ? partials[job.id] : "";
      const asked: ChatMessage = { id: job.id + "u", role: "user", text: job.input.prompt, ...(job.input.assets?.length ? { files: job.input.assets } : {}) };
      if (partial) return [asked, streaming(job, partial)];
      const failed = job.status === "failed";
      const after = takeNext(withoutUsed(job.status === "succeeded" ? job.result || "" : ""));
      const split = job.status === "succeeded" ? splitReply(after.text) : { text: failed ? job.error || "回复失败" : waiting(job) };
      const reply = { ...split, text: job.status === "succeeded" ? plainReply(split.text) : split.text };
      const lines = job.status === "succeeded" ? replyLines(split.text, job.input.prompt) : [];
      return [
        asked,
        {
          id: job.id + "a",
          role: "assistant",
          text: reply.text,
          prompt: job.input.prompt,
          failed,
          lines,
          pending: job.status === "queued" || job.status === "running",
          copy: lines.length === 1 && lines[0].take && !reply.plan ? "" : [reply.text, reply.plan && planText(reply.plan)].filter(Boolean).join("\n\n"), // a lone card has its own
          ...(after.next.length && !reply.plan ? { next: after.next } : {}),
          ...(reply.plan ? { plan: reply.plan, version: job.projectNo } : {}),
          ...(reply.post ? { post: reply.post } : {}),
          ...("broken" in reply && reply.broken ? { broken: true } : {}),
        },
      ];
    });
  relate(messages, turns);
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
