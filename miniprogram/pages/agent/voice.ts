type Page = {
  data: { prompt: string; limit: number };
  refreshChatPrice?(delay: number): Promise<void>;
  setData(data: Record<string, unknown>): void;
  selectComponent?(id: string): { close?(): void; fit?(): void } | null;
};

export const voiceHandlers = {
  voiceMode(this: Page, e: WechatMiniprogram.CustomEvent<{ active: boolean }>) {
    if (e.detail.active) closeKeyboard(this);
    this.setData({ voiceMode: e.detail.active });
  },
  voiceBusy(this: Page, e: WechatMiniprogram.CustomEvent<{ busy: boolean }>) {
    if (e.detail.busy) closeKeyboard(this);
    this.setData({ voiceBusy: e.detail.busy });
  },
  voiceText(this: Page, e: WechatMiniprogram.CustomEvent<{ text: string }>) {
    const before = this.data.prompt, gap = before && !/\s$/.test(before) ? " " : "";
    if (Array.from(before + gap).length >= this.data.limit) {
      wx.showToast({ title: "已达字数上限，请先精简内容", icon: "none" });
      return;
    }
    const whole = Array.from(before + gap + e.detail.text); // counted as the input counts (by character)
    const prompt = whole.slice(0, this.data.limit).join("");
    this.setData({ prompt, undoQuick: false });
    void this.refreshChatPrice?.(250);
    wx.nextTick?.(() => this.selectComponent?.("#composer")?.fit?.());
    if (whole.length > this.data.limit) wx.showToast({ title: `已超出 ${this.data.limit} 字，多出的没有加入`, icon: "none" });
  },
};

function closeKeyboard(page: Page) {
  page.selectComponent?.("#composer")?.close?.();
  wx.hideKeyboard?.({ fail() {} });
  page.setData({ mentionOpen: false, typing: false });
}
