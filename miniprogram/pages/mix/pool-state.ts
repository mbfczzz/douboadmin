import type { Input } from "../../services/types";
import type { MixPool } from "../../services/mix-board";
import type { mixState } from "./state";

// 从素材库合成: the mix page with a library's slices for its materials, always
// a 手动混剪; what a library does itself (their length, their order) or what
// follows speech is not offered with it.
export const poolState = {
  pool: null as MixPool | null,
  poolTitle: "",
  poolNote: "", // "12 个素材 · 100 段碎片"
};

export const poolInput = (d: typeof mixState): { pool?: MixPool } => (d.pool && d.config?.libraries ? { pool: d.pool } : {});

export const savedPool = (mix?: Input["mix"]) =>
  mix?.pool ? { pool: mix.pool, poolTitle: "素材库", poolNote: "每段 " + mix.pool.piece + " 秒" } : { ...poolState };
