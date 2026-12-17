import { request } from "./request";
import { sessionToken, sessionUserId } from "./session";
import { inApp } from "./platform";

// The Android app has no WeChat subscription message: back in the
// foreground it looks at the in-app notifications (作品生成完成 and the
// like, the same ones 「我的 › 消息通知」 lists) and says when there are new
// ones since it last looked, with a way to them. The mini-program never runs it.
// Kept per account: another account's count says nothing of this one's.
const seenKey = () => "app-unread-seen:" + sessionUserId();
let asking = false;

// The count just seen (the notifications page, after loading): only newer ones remind.
export function markSeen(unread: number) {
  if (inApp()) wx.setStorageSync(seenKey(), unread);
}

export async function remindInApp() {
  if (!inApp() || asking || !sessionToken()) return;
  asking = true;
  try {
    const r = await request<{ unread: number }>("/notifications?page=1&size=1");
    const key = seenKey();
    const seen = wx.getStorageSync(key);
    wx.setStorageSync(key, r.unread);
    // The first look only notes the count: what was there before is not new.
    if (seen !== "" && seen !== undefined && r.unread > Number(seen))
      wx.showModal({
        title: "有新消息",
        content: `你有 ${r.unread - Number(seen)} 条新消息（如作品生成完成），可以去「消息通知」查看。`,
        confirmText: "去看看",
        cancelText: "稍后",
        success: (m) => m.confirm && wx.navigateTo({ url: "/pages/notifications/index" }),
      });
  } catch {
    // A reminder never blocks the app.
  } finally {
    asking = false;
  }
}
