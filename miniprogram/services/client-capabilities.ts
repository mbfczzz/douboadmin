import { inApp } from "./platform";
// Optional API features supported by this mini-program build. Older released
// clients omit the header, so the server can keep their responses conservative.
export const clientCapabilityHeaders = {
  // Read each time a request is made (spread at every call site).
  get "X-Doubo-Capabilities"() {
    return [
      "visitor-browse-v1",
      "video-token-pricing-v1",
      "image-usage-pricing-v1",
      "agent-audio-v1", // Agent projects with 音频N (an older client is asked to update)
      "agent-skills-v2", // Agent skills switched in a project: one selection at a time
      "agent-subtitles-v1", // opens the local subtitle editor without pinning a chat skill
      "agent-remove-subtitles-v1",
      "agent-sound-v1",
      // The Android app (微信多端应用) pays with APP 支付; the mini-program never sends it.
      ...(inApp() ? ["app-pay-v1"] : []),
    ].join(",");
  },
};
