import { matches } from "./compat";

// The video length a prompt asks for in words ("做一个15秒的宣传视频",
// "时长10秒", "8s 的短片"), else 0. A timeline (0-3秒), a moment (前3秒,
// 每3秒, 第3秒) says nothing, nor do two different lengths.
const length = /(\d{1,3})\s*(?:秒钟?|s(?![a-z]))/gi;
// Right before the number: what asks for a video of that length.
const lead = /(?:一个|一条|一段|做个|拍个|来个|做|拍|生成|制作|时长|长度|总长|全长)(?:为|是|约|大约|大概|在)?\s*$/;
// Or after it, within the same clause: the video it describes.
const follow = /^\s*(?:钟)?(?:左右)?(?:的)?[^，。！？；,.!?;\n]{0,12}?(?:视频|短片|片子|宣传片|广告片?|影片|vlog)/i;
const moment = /[-–—~～至到前后每第末]\s*$/;

export function promptSeconds(text: string): number {
  const found = new Set<number>();
  for (const m of matches(text, length)) {
    const n = Number(m[1]);
    const head = text.slice(0, m.index), tail = text.slice((m.index || 0) + m[0].length);
    if (n < 1 || moment.test(head)) continue;
    if (lead.test(head) || follow.test(tail)) found.add(n);
  }
  return found.size === 1 ? Array.from(found)[0] : 0;
}
