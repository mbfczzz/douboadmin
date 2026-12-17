import { loadBrand } from "../../services/branding";
import {
  request,
  signIn,
  captureLoginFlow,
  hasSession,
  error,
  errorMessage,
  AuthCancelledError,
  enterPage,
  returnAfterTransition,
} from "../../utils/api";
import type { Config } from "../../services/types";
import { loginContext } from "../../services/login-context";
import { canEnter, activationRedirect } from "../../services/access";
import { supportsPhoneLogin, authorizedPhoneCode } from "../../services/phone-login";
import { showArt } from "../../utils/ui-art";
import { smsState, smsHandlers } from "./sms";
import { passwordState, passwordHandlers } from "./password";
import { inApp } from "../../services/platform";
import {
  legalConsent,
  legalConsentState,
  needConsent,
  openPrivacy,
  requireLegalConsent,
} from "../../services/legal-consent";
Page({
  data: {
    brandIcon: "",
    backdrop: "",
    ...loginContext(),
    loading: true,
    busy: false,
    ...legalConsentState,
    wechatReady: false,
    app: inApp(), // the Android app (services/platform): no WeChat login
    phoneReady: false,
    demoAllowed: false,
    loadError: "",
    returning: false,
    activationRequired: false,
    ...smsState,
    ...passwordState,
  },
  legalConsent,
  needConsent,
  privacy: openPrivacy,
  ...smsHandlers,
  ...passwordHandlers,
  smsTimer: 0,
  completed: false,
  destroyed: false,
  autoReturn: false,
  returnTimer: undefined as ReturnType<typeof setTimeout> | undefined,
  flow: undefined as ReturnType<typeof captureLoginFlow> | undefined,
  onShow() {
    enterPage(this);
  },
  onLoad(query: Record<string, string | undefined> = {}) {
    // Opened as "使用其他手机号" (e.g. from activation): start on the SMS form.
    this.setData({ ...loginContext(query.purpose), smsOpen: query.sms === "1" });
    showArt(this, (art) => ({ backdrop: art.loginBackdrop }));
    this.flow = captureLoginFlow();
    // Signed in already: go back, unless switching to another phone.
    if (hasSession() && query.sms !== "1") {
      this.autoReturn = true;
      this.setData({ returning: true, loading: false, wechatReady: true });
      return;
    }
    void this.load();
  },
  onReady() {
    if (this.autoReturn) {
      this.returnTimer = setTimeout(() => this.startAutoReturn(), 350);
    }
  },
  onRouteDone() {
    this.startAutoReturn();
  },
  startAutoReturn() {
    if (!this.autoReturn || this.destroyed) return;
    this.autoReturn = false;
    if (this.returnTimer !== undefined) clearTimeout(this.returnTimer);
    void this.finish();
  },
  onUnload() {
    clearInterval(this.smsTimer);
    this.destroyed = true;
    if (this.returnTimer !== undefined) clearTimeout(this.returnTimer);
    if (!this.completed) this.flow?.cancel();
  },
  async load() {
    void loadBrand(this, () => request<{ icon: string }>("/branding", "GET", undefined, undefined, false));
    this.setData({ loading: true, loadError: "" });
    try {
      const c = await request<Config>(
        "/config",
        "GET",
        undefined,
        undefined,
        false,
      );
      if (this.destroyed) return;
      const app = inApp(); // the Android app: phone code or password only
      this.setData({
        app,
        ...(app && !this.data.passwordOpen ? { smsOpen: true } : {}),
        wechatReady: !app && c.wechatLogin,
        phoneReady: !app && !!c.wechatPhoneLogin && supportsPhoneLogin(),
        demoAllowed: c.demoLogin,
        activationRequired: !!c.activationRequired,
      });
    } catch (e) {
      if (!this.destroyed) this.setData({ loadError: (e as Error).message });
    } finally {
      if (!this.destroyed) this.setData({ loading: false });
    }
  },
  async wechat() {
    await this.authenticate("wechat");
  },
  async phoneLogin(e: WechatMiniprogram.CustomEvent) {
    if (this.destroyed || this.data.busy) return;
    const code = authorizedPhoneCode(e);
    if (code) await this.authenticate("wechat", code);
  },
  async demo() {
    await this.authenticate("demo");
  },
  async authenticate(mode: "wechat" | "demo", phoneCode?: string) {
    if (this.data.busy) return;
    if (!requireLegalConsent(this)) return;
    this.setData({ busy: true, loadError: "" });
    try {
      if (!hasSession() || phoneCode) await signIn(mode, phoneCode);
      if (!this.destroyed) await this.finish();
    } catch (e) {
      if (!this.destroyed && !(e instanceof AuthCancelledError)) {
        const message = errorMessage(e, "微信登录未完成，请重试");
        this.setData({ loadError: message });
        error(e);
      }
    } finally {
      if (!this.destroyed) this.setData({ busy: false });
    }
  },
  async finish() {
    if (this.completed) return;
    const flow = this.flow || (this.flow = captureLoginFlow());
    this.completed = true;
    this.setData({ returning: true });
    try {
      if (wx.getStorageSync("activation-required") && !(await canEnter())) {
        flow.cancel();
        activationRedirect();
        return;
      }
      await returnAfterTransition("/pages/mine/index");
      flow.complete();
    } catch {
      this.completed = false;
      flow.cancel();
      if (!this.destroyed) {
        this.setData({ returning: false });
        void this.load();
        error(new Error("登录成功，返回页面失败，请重试"));
      }
    }
  },
  leaving: false,
  back() {
    if (this.leaving) return; // a double tap must not also close the page below
    if (wx.getStorageSync("activation-required")) {
      activationRedirect();
      return;
    }
    this.leaving = true;
    wx.navigateBack({
      fail: () => wx.switchTab({ url: "/pages/templates/index", complete: () => (this.leaving = false) }),
    });
  },
  brandError() {
    this.setData({ brandIcon: "" });
  },
});
