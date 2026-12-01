// The 「N 秒后重发」 countdown after a code is sent: data.smsWait counts
// down once a second on the page's smsTimer (cleared on unload).
type Page = {
  data: { smsWait: number };
  destroyed: boolean;
  smsTimer: number;
  setData(v: Record<string, unknown>): void;
};

export function countdown(page: Page, seconds: number) {
  clearInterval(page.smsTimer);
  page.setData({ smsWait: seconds });
  page.smsTimer = setInterval(() => {
    const left = page.data.smsWait - 1;
    if (page.destroyed || left <= 0) clearInterval(page.smsTimer);
    if (!page.destroyed) page.setData({ smsWait: Math.max(0, left) });
  }, 1000) as unknown as number;
}
