import {
  legalConsent,
  needConsent,
  openPrivacy,
  requireLegalConsent,
} from "../../services/legal-consent";
import { openPage } from "../../utils/navigation";
import type { ConsentPage } from "../../services/legal-consent";
import { clearGuestConfig } from "../../utils/config-cache";

export const entryHandlers = {
  enter() {
    if (this.entering || this.destroyed) return;
    this.entering = true;
    // Registration can open the model catalog without replacing the session.
    clearGuestConfig();
    wx.reLaunch({
      url: "/pages/templates/index",
      fail: () => {
        this.entering = false;
        if (!this.destroyed)
          this.setData({ loadError: "进入失败，请点击重试" });
      },
    });
  },
  // The app's way in (its 「微信登录」): the phone-code login page, as
  // 「使用其他手机号」 opens it; back here, the status is read again (onShow).
  phoneEntry(this: ConsentPage & { data: { busy: boolean } }) {
    if (this.data.busy || !requireLegalConsent(this)) return;
    openPage(this, { url: "/pages/login/index?sms=1" });
  },
  legalConsent,
  needConsent,
  privacy: openPrivacy,
  brandError(this: ConsentPage) {
    this.setData({ brandIcon: "" });
  },
};
