import { request } from "./request";
import { RequestError } from "./errors";
import type { Row, Asset } from "./types";

// Agent 创作项目: a skill, its materials, and the jobs carrying its id.
// A skill the Agent can be given (all of one kind; category only groups
// them); a project uses one skill at a time. usage: how to use it, shown once
// it is chosen; link: a pasted Douyin link is read into the project first.
export interface Skill { id: string; category?: string; usage?: string; name: string; hint: string; icon: string; kind: string; output?: string; starter: string; intro?: string; placeholder?: string; link?: boolean; examples?: string[]; followUps?: string[] }
// skills: those pinned (absent: a project from before pinning, its skill).
export interface Session { title: string; skill: string; skills?: string[] | null; assets: string[]; activeAt: string }
export type SessionRow = { id: string; version: number; data: Session };
export type SessionDetail = SessionRow & { assets: Row<Asset>[] };

// Older servers still publish these skills, sometimes without categories.
export const retiredSkills = new Set(["douyin", "optimize", "review", "copy", "thrifty", "hook", "variants"]);
export const visibleSkill = (s: Skill) => !retiredSkills.has(s.id) &&
  !["文案提示词", "辅助加工", "文案与辅助"].includes(s.category || "");

let skillCache: Skill[] | undefined;
export async function skills(): Promise<Skill[]> {
  // Public: listing what can be made must not ask a signed-out user to log in.
  if (!skillCache) skillCache = (await request<Skill[]>("/agent/skills", "GET", undefined, undefined, false)).filter(visibleSkill);
  return skillCache;
}
export const sessions = () => request<SessionRow[]>("/agent/sessions");
export const createSession = (skill: string) => request<SessionRow>("/agent/sessions", "POST", { skill });
export const sessionDetail = (id: string) => request<SessionDetail>("/agent/sessions/" + id);
// Each message moves the project's version on the server (its activeAt), so
// the page's copy is often one behind: on a version conflict, read the
// project and apply the same change once more. Materials changed from base
// are applied as that change (what was added or removed) to the project's
// current list, never as the page's whole list over another device's.
export async function updateSession(id: string, version: number, patch: { assets?: string[]; title?: string; deleted?: boolean; skills?: string[] }, base?: string[] | string): Promise<SessionRow> {
  const put = (v: number, p = patch) => request<SessionRow>("/agent/sessions/" + id, "PUT", { version: v, ...p });
  try {
    return await put(version);
  } catch (e) {
    if (!(e instanceof RequestError) || e.status !== 409) throw e;
    const fresh = await sessionDetail(id), want = patch.assets;
    if (typeof base === "string") return fresh.data.title === base ? put(fresh.version) : fresh;
    if (!want || !base) return put(fresh.version);
    const now = (fresh.data.assets || []).filter((a) => want.includes(a) || !base.includes(a));
    return put(fresh.version, { ...patch, assets: [...now, ...want.filter((a) => !base.includes(a) && !now.includes(a))] });
  }
}

// Only advance the version for a title/skill change if the same material
// list is on screen. Otherwise the next asset edit must merge on conflict.
export function metadataVersion(s: SessionRow, row: SessionRow) {
  const ids = row.data?.assets;
  return ids && ids.join() !== s.data.assets?.join() ? s.version : row.version;
}
