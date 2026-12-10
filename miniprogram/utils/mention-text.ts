// @图片N / @视频N / @音频N in a prompt, as text: shared by the editor and the Agent.

export function clearMentions(text: string) {
  return text.replace(/[@＠](图片|视频|音频)\d+/g, ""); // @音频N: an Agent plan's, brought to 创作
}

// Removes the mention of the given number; later ones of that kind move up one.
export function removeMention(text: string, kind: "图片" | "视频" | "音频", number: number) {
  return text.replace(new RegExp(`[@＠]${kind}(\\d+)(?!\\d)`, "g"), (token, raw) => {
    const index = Number(raw);
    return index === number ? "" : index > number ? `@${kind}${index - 1}` : token;
  });
}
