// The subtitle timeline: lines in order, never over one another, inside the
// video. Every change returns new lines the server takes as they are.
export type Line = { text: string; start: number; end: number };

const least = 0.3; // seconds a line shows when placed by hand
const usual = 2.5; // and how long a new one does, when there is room

export const round = (n: number) => Math.round(n * 100) / 100;
const clamp = (n: number, low: number, high: number) => round(Math.max(low, Math.min(high, n)));

export const textLines = (script: string) => script.split("\n").map((s) => s.trim()).filter(Boolean);

// Pasted words share the whole video by their length, as a first draft.
export function spread(texts: string[], seconds: number): Line[] {
  const size = (s: string) => Array.from(s).length;
  const all = texts.reduce((n, s) => n + size(s), 0);
  let past = 0;
  return texts.map((text) => {
    const start = round((seconds * past) / all);
    past += size(text);
    return { text, start, end: Math.min(seconds, round((seconds * past) / all)) };
  });
}

export const lineAt = (lines: Line[], at: number) => lines.findIndex((l) => l.start <= at && at < l.end);

// A new line from `at`. One showing then ends there; right at its beginning
// it is that line which is meant.
export function insertLine(lines: Line[], at: number, seconds: number): { lines: Line[]; active: number } {
  const out = lines.map((l) => ({ ...l })), over = lineAt(out, at);
  if (over >= 0 && at - out[over].start < least) return { lines: out, active: over };
  const next = out.findIndex((l) => l.start > at), active = next < 0 ? out.length : next;
  const limit = next < 0 ? seconds : out[next].start;
  if (limit - at < least) throw new Error(next < 0 ? "已经到片尾，往前拖一点再加" : "离下一句太近，往前拖一点再加");
  if (over >= 0) out[over].end = round(at);
  out.splice(active, 0, { text: "", start: round(at), end: Math.min(limit, round(at + usual)) });
  return { lines: out, active };
}

// Moves one edge of a line. A neighbour in the way gives up time, but keeps enough to be read.
export function moveEdge(lines: Line[], i: number, edge: "start" | "end", to: number, seconds: number): Line[] {
  const out = lines.map((l) => ({ ...l })), line = out[i], before = out[i - 1], after = out[i + 1];
  if (!line) return out;
  if (edge === "start") {
    const low = before ? Math.min(before.end, before.start + least) : 0;
    line.start = clamp(to, low, Math.max(line.start, line.end - least));
    if (before) before.end = Math.min(before.end, line.start);
  } else {
    const high = after ? Math.max(after.start, after.end - least) : seconds;
    line.end = clamp(to, Math.min(line.end, line.start + least), high);
    if (after) after.start = Math.max(after.start, line.end);
  }
  return out;
}
