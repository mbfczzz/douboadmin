type Fields = Record<string, unknown>;

// On return, keep unchanged lists and their native scroll positions mounted.
export function patch(page: { data: Fields; setData(v: Fields): void }, next: Fields) {
  const delta: Fields = {};
  for (const key of Object.keys(next)) {
    const old = page.data[key], value = next[key];
    if (old !== value && JSON.stringify(old) !== JSON.stringify(value)) delta[key] = value;
  }
  if (Object.keys(delta).length) page.setData(delta);
  return delta;
}

// The end of the conversation, again: the same mark twice would not scroll.
export const toEnd = (page: { data: { bottom?: string } }) => ({ bottom: page.data.bottom === "end-a" ? "end-b" : "end-a" });
