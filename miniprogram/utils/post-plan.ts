import type { FilmPlan, Input, PostPlan } from "../services/types";

// What a reply's plan says beside a generation: 后期 of videos already made,
// and which part of a long drama it is. The server has checked both
// (core/agent_post_bind.go, core/agent_film_bind.go).

type Fields = Record<string, unknown>;
const text = (v: unknown, n: number) => (typeof v === "string" ? v.trim().slice(0, n) : "");
const count = (v: unknown) => (typeof v === "number" && v > 0 ? v : 0);

export const isPost = (v: Fields) => v.kind === "post" || v.kind === "后期";

// The whole job comes with the plan; without it there is nothing to submit.
export function readPost(v: Fields): PostPlan | undefined {
  const input = v.input as Input | undefined;
  const steps = (Array.isArray(v.steps) ? v.steps : []).map((s) => text(s, 20)).filter(Boolean);
  if (input?.kind !== "mix" || !input.mix?.post?.clips?.length || !input.assets?.length || !steps.length) return undefined;
  const seconds = count(v.duration);
  const said = text(input.mix.post.narration, 1000);
  return { title: text(v.title, 20) || "后期处理", steps, meta: seconds ? `成片约 ${Math.round(seconds)} 秒` : "", ...(said ? { said } : {}), input };
}

export function readFilm(v: Fields): FilmPlan {
  const part = Math.floor(count(v.part)), film = v.film as { title?: unknown; parts?: unknown[] } | undefined;
  if (!part) return {};
  const parts = Array.isArray(film?.parts) ? film!.parts.length : 0, from = text(v.from, 64);
  return { part, parts: Math.max(part, parts), film: text(film?.title, 30), ...(from ? { from, fromAt: count(v.fromAt) } : {}) };
}

// "第 2/6 段"; the count only when there is more than this one.
export const partName = (f: { part?: number; parts?: number }) => (f.part ? `第 ${f.part}${(f.parts || 0) > 1 ? "/" + f.parts : ""} 段` : "");

// Where a part's first picture was taken for it.
export function joinNote({ part = 0, from, fromAt }: FilmPlan) {
  if (!from) return "";
  const before = part > 1 ? `第 ${part - 1} 段` : "上一条视频";
  return `首帧已取好：${before}${fromAt ? `第 ${Math.round(fromAt * 10) / 10} 秒的画面` : "的最后一帧"}`;
}

// Unsaid, music is as loud as the server lays it (api/mix_post.go postMusic).
const score = (mix: Input["mix"]) => (mix?.aiMusic || mix?.music ? [!!mix.aiMusic, mix.music || "", mix.musicNote || "", mix.musicVolume || 0.3] : 0);
export const work = ({ assets, ratio, voice, mix }: Input) => JSON.stringify([assets, mix?.post, ratio || "", voice || "", score(mix), mix?.captionStyle || ""]);
// Both jobs do the same to the same videos.
export const sameWork = (a: Input, b: Input) => !!b.mix?.post && work(a) === work(b);
