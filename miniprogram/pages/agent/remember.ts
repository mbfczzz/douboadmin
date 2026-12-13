import { sessionUserId } from "../../services/session";

// Which project the Agent tab opens (per account): an id, or "new" for the
// skill picker.
const KEY = "agent-session";
export const remembered = () => (wx.getStorageSync(KEY) as { user?: string; id?: string }) || {};
export function draftKey(id: string, user = sessionUserId()) {
  return user ? "agent-draft:" + user + ":" + id : "";
}

export function remember(id: string, adoptDraft = false) {
  const user = sessionUserId();
  wx.setStorageSync(KEY, { user, id });
  if (adoptDraft && user) wx.removeStorageSync(draftKey("new", user));
}
