// A few ways to go on, in the page's own <choice-sheet id="choice-sheet" />
// (dark, as the app's sheets); a page without one asks with WeChat's sheet.
export type Choice = {
  key: string; title: string; hint?: string; icon?: string; glyph?: string; thumb?: string;
  value?: string; // at the right, e.g. its points
  off?: boolean; // shown dimmed (a tap still says why)
};
type Sheet = { shown?: string; open(options: { title: string; items: Choice[]; later?: Promise<Choice[]> }): Promise<string | null> };

// The row chosen, and what it showed at its right when it was tapped (its
// points may have come since: `later`); WeChat's own sheet shows none.
export async function chooseRow(title: string, items: Choice[], later?: Promise<Choice[]>): Promise<{ key: string; shown: string } | null> {
  const pages = typeof getCurrentPages === "function" ? getCurrentPages() : [];
  const page = pages[pages.length - 1] as { selectComponent?(id: string): unknown } | undefined;
  const sheet = page?.selectComponent?.("#choice-sheet") as Sheet | null | undefined;
  if (sheet && typeof sheet.open === "function") {
    const key = await sheet.open({ title, items, later });
    return key === null ? null : { key, shown: sheet.shown || "" };
  }
  return new Promise((resolve) =>
    wx.showActionSheet({
      itemList: items.map((i) => i.title),
      success: (r) => resolve(items[r.tapIndex] ? { key: items[r.tapIndex].key, shown: "" } : null),
      fail: () => resolve(null),
    }),
  );
}

// later: the same rows once more is known of them (their points).
export async function choose(title: string, items: Choice[], later?: Promise<Choice[]>): Promise<string | null> {
  return (await chooseRow(title, items, later))?.key ?? null;
}
