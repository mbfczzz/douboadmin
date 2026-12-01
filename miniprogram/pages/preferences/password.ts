import { request, error, RequestError } from "../../utils/api";
import { countdown } from "../../utils/sms-countdown";

// 登录密码: set after signing in with 手机号授权 or 验证码; then 账号密码登录
// takes the account's verified phone and this password. 修改 also needs a
// code texted to that phone. The rule is every 豆播 login password's
// (docs/password-policy.md), checked again by the server.
type Page = {
  data: {
    passwordSet: boolean; passwordOpen: boolean; newPassword: string; passwordAgain: string;
    passwordCode: string; passwordBusy: boolean; smsWait: number;
  };
  destroyed: boolean;
  smsTimer: number;
  revision: number;
  setData(v: Record<string, unknown>): void;
};

const blank = { newPassword: "", passwordAgain: "", passwordCode: "" };
export const passwordState = { passwordReady: false, passwordSet: false, passwordPhone: "", passwordOpen: false, passwordBusy: false, smsWait: 0, ...blank };
const passwordRule = "密码必须为8位，仅限英文字母和数字，且同时包含大写和小写字母";
const validPassword = (p: string) => /^(?=.*[a-z])(?=.*[A-Z])[A-Za-z0-9]{8}$/.test(p);

// Unreadable (say, a server not yet updated): the row stays hidden, the rest
// of 设置 still loads.
export const loadPasswordState = () =>
  request<{ set: boolean; phone: string }>("/me/password").then(
    (s) => ({ passwordReady: true, passwordSet: s.set, passwordPhone: s.phone || "" }),
    () => ({ passwordReady: false }),
  );

export const passwordHandlers = {
  togglePassword(this: Page) {
    this.setData({ passwordOpen: !this.data.passwordOpen, ...blank });
  },
  newPasswordInput(this: Page, e: WechatMiniprogram.Input) {
    this.setData({ newPassword: e.detail.value });
  },
  passwordAgainInput(this: Page, e: WechatMiniprogram.Input) {
    this.setData({ passwordAgain: e.detail.value });
  },
  passwordCodeInput(this: Page, e: WechatMiniprogram.Input) {
    this.setData({ passwordCode: e.detail.value.trim() });
  },
  async sendPasswordCode(this: Page) {
    if (this.data.smsWait > 0 || this.data.passwordBusy) return;
    this.setData({ passwordBusy: true });
    try {
      const r = await request<{ resendIn: number; debugCode?: string }>("/me/password/code", "POST", {});
      if (this.destroyed) return;
      countdown(this, r.resendIn || 60);
      if (r.debugCode) this.setData({ passwordCode: r.debugCode });
      wx.showToast({ title: "验证码已发送", icon: "none" });
    } catch (e) {
      if (!this.destroyed) error(e);
    } finally {
      if (!this.destroyed) this.setData({ passwordBusy: false });
    }
  },
  async savePassword(this: Page) {
    const { newPassword: password, passwordAgain, passwordCode: code, passwordSet, passwordBusy } = this.data;
    if (passwordBusy) return;
    if (!validPassword(password)) return error(new Error(passwordRule));
    if (password !== passwordAgain) return error(new Error("两次输入的密码不一致"));
    if (passwordSet && !/^\d{6}$/.test(code)) return error(new Error("请输入 6 位验证码"));
    this.setData({ passwordBusy: true });
    try {
      await request("/me/password", "PUT", passwordSet ? { password, code } : { password });
      if (this.destroyed) return;
      this.revision++; // a read started before this save must not show 未设置
      this.setData({ passwordSet: true, passwordOpen: false, ...blank });
      wx.showToast({ title: passwordSet ? "密码已修改" : "密码已设置", icon: "success" });
    } catch (e) {
      if (this.destroyed) return;
      // 428: set meanwhile (another phone, or a read older than a save): 修改.
      if (e instanceof RequestError && e.status === 428) this.setData({ passwordSet: true });
      error(e);
    } finally {
      if (!this.destroyed) this.setData({ passwordBusy: false });
    }
  },
};
