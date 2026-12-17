import { initializeDebug } from "./services/trial-debug";
import { loadConfig } from "./utils/config-cache";
import { captureInvite, pendingInvite } from "./services/invitation";
import { enforceAccess } from "./services/access";
import { loginPending, sessionToken } from "./services/session";
import { pauseVisit, resumeVisit } from "./services/analytics";
import { remindInApp } from "./services/app-reminders";
App({
  onShow(options) {
    captureInvite(options.query);
    resumeVisit(options.scene);
    const path = options.path || "pages/templates/index";
    const staleAuth = (path === "pages/activate/index" || path === "pages/login/index" && !loginPending() && options.query?.sms !== "1") && !pendingInvite();
    if (staleAuth && !sessionToken() && !wx.getStorageSync("account-deleted"))
      wx.reLaunch({ url: "/pages/templates/index" });
    else void enforceAccess(path);
    void remindInApp(); // the Android app: new notifications since last look (no WeChat subscription there)
  },
  onHide: pauseVisit,
  onLaunch() {
    const update = wx.getUpdateManager?.();
    update?.onUpdateReady(() => wx.showModal({ title: "版本更新", content: "新版本已就绪，是否立即更新？", confirmText: "立即更新", success: (r) => r.confirm && update.applyUpdate() }));
    void initializeDebug().catch(() => undefined);
    void loadConfig().catch(() => undefined);
    wx.setBackgroundColor({
      backgroundColor: "#0f0f11",
      backgroundColorTop: "#0f0f11",
      backgroundColorBottom: "#0f0f11",
    });
  },
});
