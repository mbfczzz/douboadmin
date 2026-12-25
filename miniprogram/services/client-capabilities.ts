// Optional API features supported by this mini-program build. Older released
// clients omit the header, so the server can keep their responses conservative.
export const clientCapabilityHeaders = {
  "X-Doubo-Capabilities": [
    "visitor-browse-v1",
    "video-token-pricing-v1",
    "image-usage-pricing-v1",
    "agent-audio-v1", // Agent projects with 音频N (an older client is asked to update)
    "agent-skills-v2", // Agent skills switched in a project: one selection at a time
    "agent-subtitles-v1", // opens the local subtitle editor without pinning a chat skill
    "agent-remove-subtitles-v1",
    "agent-sound-v1",
    "agent-edit-v1", // 编辑模式: the Agent may plan a native edit of a project video
    "agent-film-v1", // 长剧 in parts, each going on from the video before it
    "agent-post-v1", // 后期 plans of videos already made
    "recast-mode-v1", // 复刻模式 as a way of its own: 原片复刻 models are listed there
    "agent-card-v1", // a plan's card opens on the way it recommends; a tapped next step is sent, 上传… picks the file
    "white-model-v1", // 「视频转白模」 is on the 创作 page: the Agent leads there
  ].join(","),
};
