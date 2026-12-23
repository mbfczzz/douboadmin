import type { MixConfig } from "../../services/mix-config";

// 混剪风格 as the server names them (mixplan/looks.go), what each does to a
// film, and its example photos (media/ui-art; the first one is its card).
// "" is AI 来选: the AI picks one after reading the materials.
const looks = [
  { value: "", label: "AI 来选", note: "AI 看完素材再定节奏和转场",
    photos: ["case-shop-hotpot-cover", "case-ad-serum-cover", "mix-natural", "case-ad-sneaker-cover"] },
  { value: "beat", label: "踩点快剪", note: "快切、闪白、推镜，有音乐时卡点",
    photos: ["mix-fast", "case-ad-sneaker-cover", "case-shop-bbq-cover", "case-ad-earbuds-cover"] },
  { value: "sell", label: "种草带货", note: "节奏明快，字幕标出卖点",
    photos: ["case-ad-serum-cover", "case-ad-lipstick-cover", "case-ad-thermos-cover", "case-ad-nuts-cover"] },
  { value: "outfit", label: "穿搭展示", note: "一套接一套滑动切换，保留原色",
    photos: ["tryon-outfit", "case-ad-tote-cover", "case-ad-sneaker-cover", "bg-tryon"] },
  { value: "food", label: "美食探店", note: "上滑转场，颜色更诱人",
    photos: ["case-shop-hotpot-cover", "case-shop-noodle-cover", "case-shop-dessert-cover", "case-shop-bakery-cover"] },
  { value: "mood", label: "氛围大片", note: "慢节奏叠化，电影感调色",
    photos: ["mix-cinema", "mix-natural", "case-shop-cafe-cover", "case-shop-bbq-cover"] },
  { value: "story", label: "生活记录", note: "舒缓淡入，像讲一段日常",
    photos: ["mix-natural", "case-shop-flower-cover", "case-shop-milktea-cover", "case-shop-cafe-cover"] },
];
export const allLooks = looks.map(({ value, label, photos }) => ({ value, label, art: value ? photos[0] : "" }));
export const lookNames: Record<string, string> = Object.fromEntries(looks.filter((l) => l.value).map((l) => [l.value, l.label]));
// Every photo the looks show, by file name (signed through /config uiArt).
export const lookPhotos = Array.from(new Set(looks.reduce<string[]>((all, l) => all.concat(l.photos), [])));

// What the page shows for a look: its note and its photos playing.
export function lookView(look: string, art: Record<string, string>) {
  const l = looks.find((x) => x.value === look) || looks[0];
  return { look: l.value, lookNote: l.note, demo: l.photos.map((f) => art[f]).filter(Boolean) };
}

// The looks this server knows; one it no longer has falls back to AI 来选.
export function lookChoices(config: MixConfig, look: string, art: Record<string, string>) {
  const known = config.looks || [];
  const choices = known.length ? allLooks.filter((l) => !l.value || known.includes(l.value)) : [];
  return { looks: choices, ...lookView(known.includes(look) ? look : "", art) };
}
