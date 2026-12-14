import type { Asset, Row } from "../services/types";

type File = Row<Asset> & { label?: string; isImage: boolean; isVideo?: boolean; isAudio?: boolean };

// Creator numbers the submitted files; Agent keeps the original project numbers.
function mentionables({attached, assets}: MentionHost["data"]) {
  const files = attached || assets || [];
  // Older drafts can carry a project label without the newer type flags.
  const group = (kind: string, key: "isImage" | "isVideo" | "isAudio") => files
    .filter(a => attached ? a.label?.startsWith(kind) : a[key])
    .map((a, i) => ({
      id: a.id,
      label: (attached && a.label) || kind + (i + 1),
      url: key === "isAudio" ? "/assets/glyphs/voice-muted.png" : a.data?.thumbnailUrl || (key === "isImage" && a.data?.url) || "",
    }));
  return [
    ...group("图片", "isImage"),
    ...group("视频", "isVideo"),
    ...(attached ? group("音频", "isAudio") : []),
  ];
}

export type MentionHost = {
  visible: boolean;
  destroyed: boolean;
  data: { prompt: string; mentionOpen: boolean; keyboardHeight?: number; mentionItems?: unknown[]; attached?: File[]; assets?: File[] };
  selectComponent?(id: string): { close?(): void; render?(): void; fit?(): void } | null;
  setData(data: Record<string, unknown>): void;
};

// Bind the caret and file order to this exact draft, even across delayed taps.
const choosing = new WeakMap<object, { text: string; cursor: number; items: ReturnType<typeof mentionables> }>();

export function openMention(page: MentionHost, cursor: number) {
  const { prompt: text, attached, mentionOpen } = page.data;
  const last = choosing.get(page);
  if (mentionOpen && last?.text === text && last.cursor === cursor) return;
  const items = mentionables(page.data);
  if (!items.length) {
    if (mentionOpen) page.setData({mentionOpen:false});
    wx.showToast({ title: attached ? "请先添加素材" : "请先添加参考图片或视频", icon: "none" });
    return;
  }
  choosing.set(page, { text, cursor, items });
  page.selectComponent?.(attached ? "#composer" : "#prompt")?.close?.();
  if (attached) wx.hideKeyboard?.({ fail() {} });
  // Agent anchors to its input row. Only the creation editor needs caret coordinates.
  page.setData({
    mentionOpen: true, mentionReady: !!attached, mentionItems: items,
    mentionPrefix: attached ? "" : text.slice(0, cursor - 1),
  });
  if (!attached) positionMention(page);
}

export function picked(page: MentionHost, limit: number, id?: string, index?: number) {
  const snap = choosing.get(page);
  if (!page.data.mentionOpen || !snap || !page.visible || page.destroyed || page.data.prompt !== snap.text) return;
  const items = mentionables(page.data);
  const item = items[index ?? items.findIndex(a => a.id === id)];
  if (!item || (id && item.id !== id) || items.length !== snap.items.length ||
    items.some((a, i) => a.id !== snap.items[i].id || a.label !== snap.items[i].label)) return;
  return withMention(snap.text, snap.cursor, item.label, limit);
}

type Rect = { left: number; top: number; right: number; bottom: number };
const pending = new WeakMap<object, object>();

export function mentionPosition(anchor: Rect, input: Rect, width: number, bottom: number, count = 3) {
  // 40 px heading + 56 px rows (mention-picker.wxss).
  const panelWidth = Math.min(248, width - 24), panelHeight = Math.min(210, 42 + Math.max(1, count) * 56, Math.max(98, bottom - 80));
  const y = Math.max(input.top, Math.min(anchor.top, input.bottom - 22));
  const beside = anchor.right + 8 + panelWidth <= width - 12;
  const left = Math.max(12, Math.min(beside ? anchor.right + 8 : anchor.left, width - panelWidth - 12));
  let top = beside ? y : y + 26;
  if (top + panelHeight > bottom - 8) top = y - panelHeight - 4;
  const topInset = Math.min(80, Math.max(8, bottom - panelHeight - 8));
  top = Math.max(topInset, Math.min(top, bottom - panelHeight - 8));
  return `left:${left}px;top:${top}px;width:${panelWidth}px;max-height:${panelHeight}px`;
}

export function positionMention(page: MentionHost) {
  const ticket = {};
  pending.set(page, ticket);
  const active = () => pending.get(page) === ticket && page.data.mentionOpen && page.visible && !page.destroyed;
  const measure = () => {
    if (!active()) return;
    const info = wx.getWindowInfo();
    const bottom = info.windowHeight - (page.data.keyboardHeight || 0);
    const draw = (values: unknown[] = []) => {
      if (!active()) return;
      const [anchor, box] = values as Rect[];
      const input = box || { left: 12, right: info.windowWidth, top: bottom - 44, bottom };
      page.setData({ mentionStyle: mentionPosition(anchor || input, input, info.windowWidth, bottom, page.data.mentionItems?.length), mentionReady: true });
    };
    if (!wx.createSelectorQuery) return draw();
    wx.createSelectorQuery().select(".mention-caret").boundingClientRect()
      .select(".prompt-input").boundingClientRect().exec(draw);
  };
  if (typeof wx.nextTick === "function") wx.nextTick(measure); else measure();
}

// Replace the typed @ or ＠ at the cursor without changing the suffix.
export function withMention(text: string, cursor: number, label: string, limit: number) {
  const prompt = text.slice(0, cursor - 1) + "@" + label + " " + text.slice(cursor);
  if (Array.from(prompt).length <= limit) return prompt;
  wx.showToast({ title: "引用后超出字数限制", icon: "none" });
}

export function promptKeyboard(this: MentionHost, e: WechatMiniprogram.CustomEvent<{ height: number }>) {
  this.setData({ keyboardHeight: Math.max(0, e.detail.height) });
  if (this.data.mentionOpen) positionMention(this);
}
