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
type Dialog = { open(options: DialogOptions): Promise<boolean>; data?: { visible?: boolean } };

function currentPage() {
  const pages = typeof getCurrentPages === "function" ? getCurrentPages() : [];
  return pages[pages.length - 1] as { selectComponent?(id: string): unknown } | undefined;
}
function pageDialog() {
  const dialog = currentPage()?.selectComponent?.("#ui-dialog") as Dialog | null | undefined;
  return dialog && typeof dialog.open === "function" ? dialog : undefined;
}

// Opens the themed <ui-dialog id="ui-dialog" /> on the current page and
// resolves true on confirm. Pages without one fall back to wx.showModal.
export function ask(options: DialogOptions): Promise<boolean> {
  return pageDialog()?.open(options) ?? systemModal(options);
}

// A message too long for a toast, read whole; false when one is being read
// already (the caller toasts this one, so messages never pile up): on this
// page, or the system's over every page. One left open on a page hidden by a
// tab switch does not hold back the next page's. A dialog already open on
// the page (a confirm waiting) is never closed for it: the system's shows on top.
const SYSTEM = {};
const reading = new Set<object>();
export function tell(content: string) {
  const page = currentPage() || SYSTEM, dialog = pageDialog();
  if (reading.has(page) || reading.has(SYSTEM)) return false;
  const key = dialog && !dialog.data?.visible ? page : SYSTEM;
  reading.add(key);
  const options = { title: "提示", content, confirmText: "知道了", showCancel: false, icon: "info-circle" };
  void (key === SYSTEM ? systemModal(options) : dialog!.open(options)).then(() => reading.delete(key));
  return true;
}

function systemModal(options: DialogOptions): Promise<boolean> {
  const rows = [...(options.rows || [])];
  for (const group of options.groups || []) rows.push(...group.rows);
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
