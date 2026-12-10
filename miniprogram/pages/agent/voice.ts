type Page = {
  data: { prompt: string; limit: number };
  setData(data: Record<string, unknown>): void;
  selectComponent?(id: string): { close?(): void } | null;
};

export const voiceHandlers = {
  voiceBusy(this: Page, e: WechatMiniprogram.CustomEvent<{ busy: boolean }>) {
    if (e.detail.busy) {
      this.selectComponent?.("#composer")?.close?.();
      wx.hideKeyboard?.({ fail() {} });
      this.setData({ mentionOpen: false, typing: false });
    }
    this.setData({ voiceBusy: e.detail.busy });
  },
  voiceText(this: Page, e: WechatMiniprogram.CustomEvent<{ text: string }>) {
    const before = this.data.prompt, gap = before && !/\s$/.test(before) ? " " : "";
    const whole = Array.from(before + gap + e.detail.text); // counted as the input counts (by character)
    const prompt = whole.slice(0, this.data.limit).join("");
    this.setData({ prompt });
    if (whole.length > this.data.limit) wx.showToast({ title: `已超出 ${this.data.limit} 字，多出的没有加入`, icon: "none" });
  },
};
