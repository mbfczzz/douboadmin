// 按住说话 in the Agent's input (components/voice-input): the toggle beside
// it switches keyboard and voice; the words said join what is written, and
// the keyboard comes back with them to read and send (never sent by itself).
type Page = {
  data: { prompt: string; limit: number; voiceMode: boolean; voiceBusy: boolean; mentionOpen: boolean };
  setData(data: Record<string, unknown>): void;
  selectComponent?(id: string): { close?(): void } | null;
};

// Text put in the input from elsewhere (编辑, a quick reply, a skill's
// opening) is shown: back to the keyboard, unless words are on their way.
export const keyboardBack = (data: { voiceBusy?: boolean }) => (data.voiceBusy ? {} : { voiceMode: false });

export const voiceHandlers = {
  toggleVoice(this: Page) {
    if (this.data.voiceBusy) return; // the words on their way would be lost
    if (!this.data.voiceMode) {
      this.selectComponent?.("#composer")?.close?.(); // the keyboard goes down first
      wx.hideKeyboard?.({ fail() {} });
    }
    this.setData({ voiceMode: !this.data.voiceMode, mentionOpen: false, typing: false }); // the input's outline goes with its keyboard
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
