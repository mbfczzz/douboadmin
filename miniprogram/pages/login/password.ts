import { signIn, error, AuthCancelledError } from "../../utils/api";
import { requireLegalConsent } from "../../services/legal-consent";

// 账号密码登录: the phone and the password its account set in 我的 › 设置
// after the first sign-in (手机号授权 or 验证码, which stay the default).
type Page = {
  data: { smsPhone: string; password: string; busy: boolean; legalAgreed: boolean };
  destroyed: boolean;
  smsTimer: number;
  setData(v: Record<string, unknown>): void;
  finish(): Promise<void>;
};

export const passwordState = { passwordOpen: false, password: "" };

export const passwordHandlers = {
  openPassword(this: Page) {
    this.setData({ passwordOpen: true, smsOpen: false });
  },
  passwordInput(this: Page, e: WechatMiniprogram.Input) {
    this.setData({ password: e.detail.value });
  },
  async passwordLogin(this: Page) {
    const { smsPhone: phone, password } = this.data;
    if (this.data.busy) return;
    if (!requireLegalConsent(this)) return;
    if (!/^1\d{10}$/.test(phone)) return error(new Error("请输入正确的手机号"));
    if (!password) return error(new Error("请输入密码"));
    this.setData({ busy: true });
    try {
      await signIn("password", undefined, { phone, password });
      clearInterval(this.smsTimer);
      if (!this.destroyed) {
        this.setData({ password: "" });
        await this.finish();
      }
    } catch (e) {
      if (!this.destroyed && !(e instanceof AuthCancelledError)) error(e);
    } finally {
      if (!this.destroyed) this.setData({ busy: false });
    }
  },
};
