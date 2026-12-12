import { request } from "./request";
import { RequestError } from "./errors";
import type { Row, Asset } from "./types";

// Agent 创作项目: a skill, its materials, and the jobs carrying its id.
// A skill the Agent can be given (all of one kind; category only groups
// them); a project pins up to MAX_SKILLS. usage: how to use it, shown once
// it is chosen; link: a pasted Douyin link is read into the project first.
export interface Skill { id: string; category?: string; usage?: string; name: string; hint: string; icon: string; kind: string; output?: string; starter: string; intro?: string; placeholder?: string; link?: boolean; examples?: string[]; followUps?: string[] }
// skills: those pinned (absent: a project from before pinning, its skill).
export interface Session { title: string; skill: string; skills?: string[] | null; assets: string[]; activeAt: string }
export const MAX_SKILLS = 3;
export type SessionRow = { id: string; version: number; data: Session };
export type SessionDetail = SessionRow & { assets: Row<Asset>[] };

let skillCache: Skill[] | undefined;
export async function skills(): Promise<Skill[]> {
  // Public: listing what can be made must not ask a signed-out user to log in.
  if (!skillCache) skillCache = await request<Skill[]>("/agent/skills", "GET", undefined, undefined, false);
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
export async function updateSession(id: string, version: number, patch: { assets?: string[]; title?: string; deleted?: boolean; skills?: string[] }, base?: string[]): Promise<SessionRow> {
  const put = (v: number, p = patch) => request<SessionRow>("/agent/sessions/" + id, "PUT", { version: v, ...p });
  try {
    return await put(version);
  } catch (e) {
    if (!(e instanceof RequestError) || e.status !== 409) throw e;
    const fresh = await sessionDetail(id), want = patch.assets;
    if (!want || !base) return put(fresh.version);
    const now = fresh.data.assets.filter((a) => want.includes(a) || !base.includes(a));
    return put(fresh.version, { ...patch, assets: [...now, ...want.filter((a) => !now.includes(a))] });
  }
}
