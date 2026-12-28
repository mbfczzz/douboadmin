// 分镜 of AI混剪, and the slices of a 素材库 (server mixplan/board.go, pool.go).
export interface MixScene {
  role?: number;
  asset: number;
  start: number;
  seconds: number;
  text: string;
  score?: number;
  locked?: boolean;
}
export interface MixBoard {
  scenes: MixScene[];
  mood?: string;
  logo?: string;
  look?: string; // 混剪风格: its transitions and colour
}
export interface MixPool {
  piece: number; // seconds of a slice
  // Each a slice: [the asset's place in the job, its number].
  off?: [number, number][];
  open?: [number, number][];
  end?: [number, number][];
}
