import { sessionUserId } from "../../services/session";

// Which project the Agent tab opens (per account): an id, or "new" for the
// skill picker.
const KEY = "agent-session";
export const remembered = () => (wx.getStorageSync(KEY) as { user?: string; id?: string }) || {};
export function draftKey(id: string, user = sessionUserId()) {
  return user ? "agent-draft:" + user + ":" + id : "";
}

type Home = { account?: string; homeDraftKey?: string; data: { prompt?: string } };

export function remember(id: string, home?: Home) {
  const user = sessionUserId();
  // A guest's first request may finish before the page returns from login.
  if (home && !home.account && user) home.account = user;
  try {
    wx.setStorageSync(KEY, { user, id });
    if (!home || !user || home.account !== user) return;
    // Creation can finish after onHide. Save the idea before retiring its home copy.
    const prompt = home.data.prompt;
    if (prompt?.trim()) wx.setStorageSync(draftKey(id, user), { current: { prompt, files: [], editing: "" } });
    if (home.homeDraftKey === draftKey("new", user)) wx.removeStorageSync(home.homeDraftKey);
    home.homeDraftKey = undefined;
  } catch {
    wx.showToast({ title: "本地保存失败，请检查设备空间", icon: "none" });
  }
}
