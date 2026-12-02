// A reference shown small beside its name, tapped to look at it whole.
export type DialogMedia = { name: string; url: string; thumb: string; video?: boolean; note?: string };
type Row = { label: string; value: string; media?: DialogMedia[] };

export type DialogOptions = {
  title: string;
  content?: string;
  confirmText?: string;
  cancelText?: string;
  showCancel?: boolean;
  tone?: "primary" | "danger";
  icon?: string;
  caption?: string; // a line under the title, e.g. "本次将使用"
  amount?: string; // a large figure under the title, e.g. "120"
  unit?: string; // its unit, e.g. "积分"
  rows?: { label: string; value: string }[]; // a small label/value panel
  groups?: { title: string; rows: Row[] }[]; // titled panels; a row's media shows as thumbnails
  notes?: string[]; // things to heed, highlighted
  footer?: string; // one short line kept above the buttons (never scrolled away)
};
type Dialog = { open(options: DialogOptions): Promise<boolean> };

// Opens the themed <ui-dialog id="ui-dialog" /> on the current page and
// resolves true on confirm. Pages without one fall back to wx.showModal.
export function ask(options: DialogOptions): Promise<boolean> {
  const pages = typeof getCurrentPages === "function" ? getCurrentPages() : [];
  const page = pages[pages.length - 1] as { selectComponent?(id: string): unknown } | undefined;
  const dialog = page?.selectComponent?.("#ui-dialog") as Dialog | null | undefined;
  if (dialog && typeof dialog.open === "function") return dialog.open(options);
  const rows = [...(options.rows || []), ...(options.groups || []).flatMap((g) => g.rows)];
  const text = [options.caption, options.amount && `${options.amount} ${options.unit || ""}`.trim(), ...rows.map((r) => `${r.label} ${r.value}`), ...(options.notes || []), options.content, options.footer]
    .filter(Boolean)
    .join("\n");
  return new Promise((resolve) => {
    const result = wx.showModal({
      title: options.title,
      content: text,
      confirmText: options.confirmText || "确定",
      cancelText: options.cancelText || "取消",
      showCancel: options.showCancel !== false,
      ...(options.tone === "danger" ? { confirmColor: "#b42338" } : {}),
      success: (r) => resolve(!!r.confirm),
      fail: () => resolve(false),
    }) as unknown;
    if (result && typeof (result as Promise<unknown>).then === "function")
      (result as Promise<{ confirm?: boolean }>).then((r) => resolve(!!r?.confirm), () => resolve(false));
  });
}
