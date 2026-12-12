// A few ways to go on, in the page's own <choice-sheet id="choice-sheet" />
// (dark, as the app's sheets); a page without one asks with WeChat's sheet.
export type Choice = { key: string; title: string; hint?: string; icon?: string; glyph?: string; thumb?: string; off?: boolean }; // off: shown dimmed (a tap still says why)
type Sheet = { open(options: { title: string; items: Choice[] }): Promise<string | null> };

export function choose(title: string, items: Choice[]): Promise<string | null> {
  const pages = typeof getCurrentPages === "function" ? getCurrentPages() : [];
  const page = pages[pages.length - 1] as { selectComponent?(id: string): unknown } | undefined;
  const sheet = page?.selectComponent?.("#choice-sheet") as Sheet | null | undefined;
  if (sheet && typeof sheet.open === "function") return sheet.open({ title, items });
  return new Promise((resolve) =>
    wx.showActionSheet({
      itemList: items.map((i) => i.title),
      success: (r) => resolve(items[r.tapIndex]?.key ?? null),
      fail: () => resolve(null),
    }),
  );
}
