import { request, uid } from "../../utils/api";
import { RequestError } from "../../services/errors";
import type { Asset, Job, Row } from "../../services/types";
import type { MixPool } from "../../services/mix-board";
import type { HotVideo } from "../../services/hot-video-types";

// 素材库 (server core/mix_library.go): videos and pictures of one subject, cut
// into slices by number; AI混剪 draws from them (mix.pool).
export type LibraryFile = { asset: string; off?: number[]; open?: number[]; end?: number[]; agreedAt?: string };
export interface Library {
  id: string;
  version: number;
  data: { title: string; piece: number; files: LibraryFile[]; slices: number };
  cover: string;
  files?: { asset: Row<Asset>; frames: string[] }[]; // one opened: as data.files
}
export type Pool = MixPool;
export type Mark = "" | "off" | "open" | "end";

export const LIBRARY_KEY = "mix-library"; // the id of the one 去合成 was tapped in
const at = (id = "") => "/mix/libraries" + (id && "/" + encodeURIComponent(id));

export const listLibraries = () => request<Library[]>(at());
export const makeLibrary = (title: string) => request<Library>(at(), "POST", { title });
export const openLibrary = (id: string) => request<Library>(at(id));
type Change = { title?: string; piece?: number; files?: LibraryFile[]; agreed?: string[]; deleted?: boolean };
export const saveLibrary = (id: string, version: number, change: Change) => request<Library>(at(id), "PUT", { version, ...change });
export const isConflict = (e: unknown) => e instanceof RequestError && e.status === 409;

// A material joins the library as it is now; saved meanwhile: once more.
export async function joinLibrary(id: string, asset: string, agreed = false): Promise<Library> {
  for (let n = 0; ; n++) {
    const now = await openLibrary(id);
    if (now.data.files.some((f) => f.asset === asset)) return now;
    try {
      return await saveLibrary(id, now.version, { files: [...now.data.files, { asset }], ...(agreed ? { agreed: [asset] } : {}) });
    } catch (e) {
      if (n > 1 || !isConflict(e)) throw e;
    }
  }
}

// The Douyin links in what was pasted, each once.
export function linksIn(text: string) {
  const all: string[] = text.match(/(?:https?:\/\/)?(?:[a-z]+\.)?(?:iesdouyin|douyin)\.com\/[^\s，。！]+/gi) || [];
  return all.filter((link, i) => all.indexOf(link) === i);
}

const WAIT_MS = 2000, GIVE_UP_MS = 5 * 60 * 1000;

// The video of a link among the user's own files; its id.
export async function fetchLink(link: string): Promise<string> {
  const video = await request<HotVideo>("/hot/link", "POST", { text: link });
  if (video.imagePost) throw new Error("这是图文作品，没有视频");
  let job = await request<Job>("/hot/videos/" + video.id + "/import", "POST", {}, uid());
  const started = Date.now();
  while (job.status === "queued" || job.status === "running") {
    if (Date.now() - started > GIVE_UP_MS) throw new Error("读取太久，请稍后再试");
    await new Promise((resolve) => setTimeout(resolve, WAIT_MS));
    job = await request<Job>("/jobs/" + job.id);
  }
  if (job.status !== "succeeded" || !job.resultAssetId) throw new Error(job.error || "视频读取失败，请检查链接");
  return job.resultAssetId;
}

export const markOf = (f: LibraryFile, k: number): Mark =>
  f.off?.includes(k) ? "off" : f.open?.includes(k) ? "open" : f.end?.includes(k) ? "end" : "";

// The file with slice k marked so; marked so already: no longer.
export function marked(f: LibraryFile, k: number, mark: Mark): LibraryFile {
  const next: LibraryFile = { ...f };
  const was = markOf(f, k);
  for (const list of ["off", "open", "end"] as const) next[list] = (f[list] || []).filter((n) => n !== k);
  if (mark && mark !== was) next[mark]!.push(k);
  return next;
}

export function poolOf(data: Library["data"]): Pool {
  const all = (mark: "off" | "open" | "end") => {
    const out: [number, number][] = [];
    data.files.forEach((f, i) => (f[mark] || []).forEach((k) => out.push([i, k])));
    return out.length ? { [mark]: out } : {};
  };
  return { piece: data.piece, ...all("off"), ...all("open"), ...all("end") };
}
