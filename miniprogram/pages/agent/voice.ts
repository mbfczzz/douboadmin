// Tap-to-record in the Agent's input (components/voice-input): tapping the mic
// opens an inline recording bar in place of the composer row; the recognized
// words join what is written and return to the text input to read/send.
type Page = {
  data: { prompt: string; limit: number; voiceMode: boolean; voiceBusy: boolean; mentionOpen: boolean; busy: boolean };
  setData(data: Record<string, unknown>): void;
  selectComponent?(id: string): { close?(): void } | null;
};

// Text put in the input from elsewhere (编辑, a quick reply, a skill's
// opening) is shown: back to the text input, unless words are on their way.
export const keyboardBack = (data: { voiceBusy?: boolean }) => (data.voiceBusy ? {} : { voiceMode: false });

export const voiceHandlers = {
  openVoice(this: Page) {
    if (this.data.voiceBusy || this.data.busy || this.data.voiceMode) return;
    this.selectComponent?.("#composer")?.close?.();
    wx.hideKeyboard?.({ fail() {} });
    this.setData({ voiceMode: true, mentionOpen: false, typing: false });
  },
  closeVoice(this: Page) {
    this.setData({ voiceMode: false, voiceBusy: false });
  },
  voiceBusy(this: Page, e: WechatMiniprogram.CustomEvent<{ busy: boolean }>) {
    this.setData({ voiceBusy: e.detail.busy });
  },
  voiceText(this: Page, e: WechatMiniprogram.CustomEvent<{ text: string }>) {
    const before = this.data.prompt, gap = before && !/\s$/.test(before) ? " " : "";
    const whole = Array.from(before + gap + e.detail.text); // counted as the input counts (by character)
    const prompt = whole.slice(0, this.data.limit).join("");
    this.setData({ prompt, voiceMode: false, voiceBusy: false });
    if (prompt.length < whole.join("").length) wx.showToast({ title: `已超出 ${this.data.limit} 字，多出的没有加入`, icon: "none" });
  },
};
