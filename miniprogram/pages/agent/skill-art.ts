// The first four shortcuts keep their photographic covers. Crops are bound
// to IDs, since the catalog can be reordered or partially disabled.
const frameRows = [
  ["general", "product", "store", "unboxing", "dramasale"],
  ["talk", "vlog", "drama", "comic", "adfilm"],
  ["showcase", "knowledge", "remake", "remix", "image"],
  ["poster", "portrait", "teardown", "douyin", "optimize"],
  ["review", "copy", "thrifty", "hook", "variants"],
];
export const skillFrames: Record<string, string> = {};
frameRows.forEach((row, y) => row.forEach((id, x) => {
  skillFrames[id] = `left:-${x * 104 + 2}%;top:-${y * 104 + 2}%`;
}));

// Reflected light for each miniature in the 6 × 6 studio sheet.
const aqua = "#20444b", blue = "#253c5a", gold = "#4d3b27";
const coral = "#513039", violet = "#41325a", mint = "#204741", slate = "#373c49";
const studio: [string, string][][] = [
  [["general", aqua], ["talk", coral], ["vlog", blue], ["drama", slate], ["comic", violet], ["knowledge", gold]],
  [["product", gold], ["store", coral], ["unboxing", mint], ["dramasale", coral], ["adfilm", gold], ["showcase", gold]],
  [["image", mint], ["poster", coral], ["portrait", violet], ["remake", aqua], ["remix", violet], ["teardown", mint]],
  [["douyin", blue], ["subtitles", blue], ["remove-subtitles", coral], ["sound-redub", mint], ["sound-cast", violet], ["sound-translate", blue]],
  [["sound-effects", gold], ["sound-music", violet], ["sound-separate", aqua], ["optimize", gold], ["review", mint], ["copy", aqua]],
  [["thrifty", gold], ["hook", coral], ["variants", violet], ["series", slate]],
];
export const skillIcons: Record<string, { crop: string; light: string }> = {};
studio.forEach((row, y) => row.forEach(([id, light], x) => {
  skillIcons[id] = { crop: `left:-${x * 100}%;top:-${y * 100}%`, light };
}));
