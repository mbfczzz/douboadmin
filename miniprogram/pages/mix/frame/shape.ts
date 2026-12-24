// How the picture lies on its screen, and how a subtitle comes out on it: the
// proportions the server burns it in with (mixrender captionSize, wrapCaption).
export type Shape = { screen: number; width: number; height: number; font: number };

const rest = 365; // what the 截帧 page needs beside the picture
const inside = (n: number, low: number, high: number) => Math.max(low, Math.min(high, n));

// ratio: width by height, 0 until it is known. tall: nothing else needs the page.
export function shapeOf(ratio: number, tall = false): Shape {
  const { windowWidth, windowHeight, screenHeight, safeArea } = wx.getWindowInfo();
  const most = tall ? Math.max(260, windowHeight - rest - (safeArea ? screenHeight - safeArea.bottom : 0)) : inside(windowHeight * 0.36, 200, 360);
  const wide = windowWidth - 32;
  if (!ratio) return { screen: Math.round(most), width: wide, height: Math.round(most), font: 0 };
  const width = Math.min(wide, most * ratio), height = width / ratio;
  return { screen: Math.round(Math.max(150, height)), width: Math.round(width), height: Math.round(height), font: ratio < 1 ? width * 0.057 : height * 0.0514 };
}

const scale = (look: string) => (/small/.test(look) ? 0.8 : /large/.test(look) ? 1.2 : 1) * (/bold/.test(look) ? 1.25 : 1);
// A character that only joins or alters the one before it (in an emoji put together of several, a skin tone, an accent) takes no room.
const joins = (c: string) => { const p = c.codePointAt(0) || 0; return p === 0x200d || p === 0xfe0f || (p >= 0x1f3fb && p <= 0x1f3ff) || (p >= 0x300 && p <= 0x36f); };
const size = (text: string) => Array.from(text).reduce((n, c) => n + (joins(c) ? 0 : c < "\u2014" && c !== "·" ? 0.55 : 1), 0);

// Where a line does not end, where the next does not begin, and where a phrase ends.
const opening = "（《“‘「『【〈([{\"'", closing = "，。、；：！？…—～·）》”’」』】〉,.;:!?)]}%~-/&\"'", pausing = "，。、；：！？…—）》”’」』】〉,;:!?)]} ";
const word = (c: string) => /[\w\u00c0-\u1fff０-９Ａ-Ｚａ-ｚ.%¥$℃]/.test(c);

// The two are one sign on the screen: no line ends between them.
const joined = (before: string, after: string) => before === "\u200d" || joins(after);

function breakNear(chars: string[], share: number, lines: number, fit: number) {
  let best = 0, least = Infinity, left = 0;
  for (let i = 1; i < chars.length; i++) {
    const before = chars[i - 1], after = chars[i];
    left += size(before);
    const above = inside(Math.round(left / share), 1, lines - 1);
    if (left > above * fit || share * lines - left > (lines - above) * fit) continue;
    if (opening.includes(before) || closing.includes(after) || (word(before) && word(after)) || joined(before, after)) continue;
    const cost = Math.abs(left - above * share) - (pausing.includes(before) ? fit / 4 : 0);
    if (cost < least) [best, least] = [i, cost];
  }
  return best;
}

// A line too long for the picture breaks into as few as fit, where a phrase ends near an
// even share of it, never inside a number or a word (unless that alone is too wide).
export function broken(line: string, fit: number): string {
  const text = line.trim(), all = size(text), chars = Array.from(text);
  if (fit < 1 || all <= fit) return text;
  let at = 0;
  for (let lines = Math.ceil(all / fit); !at && lines <= chars.length; lines++) at = breakNear(chars, all / lines, lines, fit);
  if (!at) {
    for (at = 1; size(chars.slice(0, at + 1).join("")) <= fit;) at++;
    while (at < chars.length && joined(chars[at - 1], chars[at])) at++; // a sign of several characters whole
    if (at >= chars.length) return text; // nothing but that sign: it stays as it is
  }
  return broken(chars.slice(0, at).join(""), fit) + "\n" + broken(chars.slice(at).join(""), fit);
}

export const wrap = (text: string, shape: Shape, look: string) => (shape.font ? broken(text, (0.9 * shape.width) / (shape.font * scale(look))) : text);
