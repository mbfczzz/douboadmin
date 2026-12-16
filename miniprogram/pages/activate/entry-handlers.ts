import {
  legalConsent,
  needConsent,
  openPrivacy,
} from "../../services/legal-consent";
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
  legalConsent,
  needConsent,
  privacy: openPrivacy,
  brandError(this: ConsentPage) {
    this.setData({ brandIcon: "" });
  },
};
