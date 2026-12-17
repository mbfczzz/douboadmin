import {
  captureInvite,
  pendingInvite,
  clearInvite,
  scannedInvite,
} from "../../services/invitation";
import { signOutActivation } from "./sign-out";
import { entryHandlers } from "./entry-handlers";
import { loadBrand } from "../../services/branding";
import {
  request,
  signIn,
  hasSession,
  sessionUserId,
  error,
  errorMessage,
  AuthCancelledError,
  cancelled,
  RequestError,
} from "../../utils/api";
import {
  accessStatus,
  resetAccessNavigation,
  shareFrom,
} from "../../services/access";
import type { AccessStatus } from "../../services/access";
import { trackVisit } from "../../services/analytics";
import type { Config } from "../../services/types";
import {
  supportsPhoneLogin,
  authorizedPhoneCode,
} from "../../services/phone-login";
import {
  registerState,
  prefill,
  sendCode,
  register,
  directSignup,
  stopCountdown,
  registerRequest,
} from "./register";
import { codeState, enterCode, clearCode, pasteCode } from "./code-entry";
import { showArt } from "../../utils/ui-art";
import { legalConsentState, requireLegalConsent } from "../../services/legal-consent";
import { inApp } from "../../services/platform";

Page({
  data: {
    app: inApp(), // the Android app: phone code / password login (pages/login), no WeChat login
    brandIcon: "",
    invite: "",
    logged: false,
    loading: true,
    busy: false,
    ...legalConsentState,
    ...codeState,
    codeMode: inApp(), // the app starts on the invite code (its scanner may not read mini-program codes)
    loadError: "",
    accountDeleted: false,
    wechatReady: false,
    phoneReady: false,
    status: null as AccessStatus | null,
    ...registerState,
  },
  ...entryHandlers,
  inviteAttempt: "",
  owner: "",
  onLoad(options: Record<string, string>) {
    captureInvite(options);
    showArt(this, (art) => ({ backdrop: art.loginBackdrop }));
  },
  revision: 0,
  destroyed: false,
  entering: false,
  timer: undefined as number | undefined,
  onShow() {
    trackVisit(this);
    resetAccessNavigation();
    void this.load();
  },
  onUnload() {
    this.destroyed = true;
    this.revision++;
    stopCountdown(this);
  },
  refresh() {
    if (!this.data.loading && !this.data.busy) void this.load();
  },
  async load() {
    const owner = sessionUserId();
    if (this.owner !== owner) {
      this.owner = owner;
      this.inviteAttempt = "";
      stopCountdown(this);
      this.setData({ ...registerState, ...codeState, codeMode: this.data.app, status: null });
    }
    void loadBrand(this, () =>
      request<{ icon: string }>("/branding", "GET", undefined, undefined, false),
    );
    const revision = ++this.revision;
    this.setData({
      invite: pendingInvite(),
      logged: hasSession(),
      accountDeleted: wx.getStorageSync("account-deleted") === true,
      loading: true,
    });
    try {
      if (!hasSession()) {
        const c = await request<Config>(
          "/config",
          "GET",
          undefined,
          undefined,
          false,
        );
        if (revision === this.revision)
          this.setData({
            wechatReady: !this.data.app && c.wechatLogin,
            phoneReady: !this.data.app && !!c.wechatPhoneLogin && supportsPhoneLogin(),
            status: null,
            loadError: "",
            ...registerState,
            ...codeState,
            codeMode: this.data.app, // the app starts on the invite code
          });
        return;
      }
      const status = await accessStatus();
      if (revision !== this.revision) return;
      if (status.status === "login" && !hasSession()) {
        await this.load();
        return;
      }
      this.setData({ status, logged: hasSession(), loadError: "" });
      prefill(this, status);
      if (status.active || status.canBrowse) {
        if (status.active) clearInvite();
        this.enter();
      }
    } catch (e) {
      if (revision === this.revision && !(e instanceof AuthCancelledError))
        this.setData({ loadError: (e as Error).message });
    } finally {
      if (revision === this.revision) {
        this.setData({ loading: false });
        void this.joinInvite();
      }
    }
  },
  // The code formats as it is typed: "kmnp2345" shows as "KMNP-2345".
  // Reaching eight characters registers at once; no confirm button.
  input(e: WechatMiniprogram.Input) {
    const before = this.data.codeRaw.length;
    const raw = enterCode(this, e.detail.value);
    if (raw.length === 8 && before !== 8) this.confirm();
    return raw;
  },
  useCode() {
    if (!this.data.busy) this.setData({ codeMode: true, codeFocus: true });
  },
  useScan() {
    if (this.data.busy) return;
    clearCode(this);
    this.setData({ codeMode: false });
  },
  focusCode() {
    if (!this.data.busy) this.setData({ codeFocus: true });
  },
  blurCode() {
    this.setData({ codeFocus: false });
  },
  pasteCode() {
    if (!this.data.busy) pasteCode(this, () => this.confirm());
  },
  field(e: WechatMiniprogram.Input) {
    const key = e.currentTarget.dataset.field as string;
    if (["name", "phone", "smsCode"].includes(key))
      this.setData({ [key]: e.detail.value });
  },
  async sendCode() {
    if (!this.data.busy && this.data.logged) await sendCode(this);
  },
  async register() {
    if (this.data.busy || !this.data.logged) return;
    const status = await register(this);
    if (status?.active) this.enter();
    else if (status) await this.joinInvite();
  },
  direct() { return directSignup(this, () => this.enter()); },
  async login() {
    await this.authenticate();
  },
  async phoneLogin(e: WechatMiniprogram.CustomEvent) {
    if (this.destroyed || this.data.busy) return;
    const code = authorizedPhoneCode(e);
    if (code) await this.authenticate(code);
  },
  async authenticate(phoneCode?: string) {
    if (this.data.busy) return;
    if (!requireLegalConsent(this)) return;
    this.setData({ busy: true, loadError: "" });
    try {
      await signIn("wechat", phoneCode);
      if (!this.destroyed) await this.load();
    } catch (e) {
      if (!this.destroyed && !(e instanceof AuthCancelledError)) {
        const message = errorMessage(e, "微信登录未完成，请重试");
        this.setData(e instanceof RequestError && e.code === "ACCOUNT_DISABLED"
          ? { status: { active: false, status: "account_disabled", message }, loadError: "" }
          : { loadError: message });
        error(e);
      }
    } finally {
      if (!this.destroyed) {
        this.setData({ busy: false });
        await this.joinInvite();
      }
    }
  },
  async joinInvite() {
    const code = pendingInvite(),
      status = this.data.status;
    if (
      !code ||
      this.destroyed ||
      this.data.busy ||
      this.data.loading ||
      this.data.loadError ||
      !this.data.logged ||
      !status ||
      status.profileRequired ||
      !["pending", "unbound", "rejected"].includes(status.status) ||
      this.inviteAttempt === code
    )
      return;
    this.inviteAttempt = code;
    await this.join(code, "scan");
  },
  retryInvite() {
    this.inviteAttempt = "";
    void this.joinInvite();
  },
  async scan() {
    if (this.data.busy || this.data.loading || !this.data.logged) return;
    let read = false;
    try {
      const invite = scannedInvite(await wx.scanCode({}));
      read = true;
      if (this.destroyed) return;
      await this.join(invite, "scan");
    } catch (e) {
      if (this.destroyed || cancelled(e)) return;
      // The app's scanner may not read a mini-program code: the invite code instead.
      if (this.data.app && !read) {
        this.setData({ codeMode: true, codeFocus: true });
        wx.showToast({ title: "二维码未识别，请输入邀请码登记", icon: "none", duration: 3000 });
      } else error(e);
    }
  },
  confirm() {
    try {
      void this.join(shareFrom(this.data.code), "code");
    } catch (e) {
      error(e);
    }
  },
  async join(code: string, method: "scan" | "code") {
    if (this.data.busy || !this.data.logged) return;
    this.setData({ busy: true, code });
    try {
      const status = await registerRequest<AccessStatus>(this, "/access/join", {
        code,
        method,
      });
      if (!status || this.destroyed) return;
      // Scanning registers; approval opens the account later.
      if (code === pendingInvite()) {
        clearInvite();
        this.setData({ invite: "" });
      }
      this.revision++; // newer than any status load still in flight
      this.setData({ status, loading: false, codeMode: this.data.app });
      clearCode(this);
      if (status.active || status.canBrowse) this.enter();
      else wx.showToast({ title: "已登记，等待审核开通", icon: "none" });
    } catch (e) {
      if (!this.destroyed) {
        if (e instanceof RequestError && e.status === 403) await this.load();
        if (!this.destroyed) error(e);
      }
    } finally {
      if (!this.destroyed) this.setData({ busy: false });
    }
  },
  signOut() {
    return signOutActivation(this);
  },
});
