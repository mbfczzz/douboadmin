import { sessionUserId } from "../services/session";

// Which project the Agent tab opens (per account): an id, or "new" for the
// skill picker (pages/agent/remember keeps it as the user moves about).
export const PROJECT_KEY = "agent-session";

// From another page (a task's 继续创作): the tab opens on the project the work was made in.
export function openProject(id: string) {
  try {
    wx.setStorageSync(PROJECT_KEY, { user: sessionUserId(), id });
  } catch { /* the tab opens where it was */ }
}
